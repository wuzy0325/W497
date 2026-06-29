// Package wails 提供 W497 桌面应用的 Wails v3 桥接层（入站适配器）。
//
// 职责：
//   - App 容器：初始化日志、事件总线、数据库、设备管理器、Services
//   - DeviceService / TestService：注册到 Wails v3 供前端调用的方法
//   - 生命周期管理（Startup / Shutdown）
//
// 本层是六边形架构中的"入站适配器"：前端通过 Wails 调用这里的 Service，
// Service 再通过 ports 接口调用 usecase 层（或直接调适配器/领域）。
package wails

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/adapters/outbound/eventbus"
	"w497/desktop-wails/adapters/outbound/persistence"
	"w497/desktop-wails/adapters/outbound/report"
	"w497/desktop-wails/application/testtask"
	"w497/desktop-wails/ports"
	"w497/desktop-wails/shared/logger"
)

// App 是 W497 桌面应用的运行时容器。
//
// 职责：
//   - 启动时初始化日志、事件总线、数据库、设备工厂、设备管理器
//   - 持有可被前端调用的 Services（DeviceService / TestService）
//   - 关闭时按依赖反序释放资源
//
// 设计原则：
//   - 本结构体不包含任何领域业务逻辑
//   - 所有 Service 通过构造函数注入依赖
type App struct {
	logger    ports.ILogger
	bus       ports.IEventBus
	db        *sql.DB
	devices   *device.Manager
	factory   ports.IDeviceFactory
	dbPath    string

	// 前端可访问的 Services
	DeviceService *DeviceService
	TestService   *TestService
	ReportService *ReportService
	EventService  *EventService
}

// NewApp 构造 App 实例（不执行启动逻辑）。
func NewApp(dbPath string) *App {
	return &App{dbPath: dbPath}
}

// Startup 应用启动入口：按顺序初始化各基础设施与 Service。
func (a *App) Startup(ctx context.Context) error {
	lg, err := logger.NewDevelopment()
	if err != nil {
		return err
	}
	a.logger = lg
	a.logger.Info("应用启动开始", ports.F("db_path", a.dbPath))

	a.bus = eventbus.New()

	db, err := persistence.Open(a.dbPath)
	if err != nil {
		return err
	}
	if err := persistence.Migrate(db); err != nil {
		_ = db.Close()
		return err
	}
	a.db = db

	a.factory = device.NewFactory(a.logger)
	a.devices = device.NewManager(a.factory, a.bus, a.logger)

	if os.Getenv("W497_REAL_DEVICES") == "1" {
		if err := a.registerRealDevices(ctx); err != nil {
			return fmt.Errorf("真实设备注册失败: %w", err)
		}
		a.logger.Info("已注册真实硬件设备配置")
	} else {
		if err := a.registerDefaultMockDevices(ctx); err != nil {
			a.logger.Warn("默认 mock 设备注册失败", ports.F("err", err.Error()))
		}
	}

	a.DeviceService = NewDeviceService(a.devices, a.bus, a.logger)

	// 初始化测试任务用例层
	taskRepo := persistence.NewTaskRepository(a.db)
	pointRepo := persistence.NewPointResultRepository(a.db)
	sampleRepo := persistence.NewSampleRepository(a.db)
	eventRepo := persistence.NewEventLogRepository(a.db)
	testUC := testtask.NewUseCase(testtask.Deps{
		Tasks:   taskRepo,
		Points:  pointRepo,
		Samples: sampleRepo,
		Events:  eventRepo,
		Devices: a.devices,
		Bus:     a.bus,
		Logger:  a.logger,
	})
	a.TestService = NewTestService(testUC, a.logger)

	// 初始化报表导出服务（默认目录为用户家目录下 W497-reports）
	a.ReportService = NewReportService(
		taskRepo,
		pointRepo,
		sampleRepo,
		report.NewExcelExporter(),
		a.logger,
		"",
	)

	// 初始化事件日志查询服务（持久化历史，与 WS event.log 实时流互补）
	a.EventService = NewEventService(eventRepo, a.logger)

	a.logger.Info("应用启动完成")
	return nil
}

// Shutdown 应用关闭：按依赖反序释放资源。
func (a *App) Shutdown() {
	if a.logger != nil {
		a.logger.Info("应用准备关闭")
	}
	if a.devices != nil {
		a.devices.CloseAll()
	}
	if a.bus != nil {
		_ = a.bus.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

// Logger 暴露 logger 供外层（main.go 等）使用。
func (a *App) Logger() ports.ILogger { return a.logger }

// EventBus 暴露事件总线，供 WebSocket Hub 订阅推送。
func (a *App) EventBus() ports.IEventBus { return a.bus }

func (a *App) registerDefaultMockDevices(ctx context.Context) error {
	cfgs := []ports.DeviceConfig{
		{ID: "env-1", Type: ports.DeviceTypeEnvSensor, Driver: "mock", SampleRate: 2},
		{ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "mock", SampleRate: 10},
		{ID: "inv-1", Type: ports.DeviceTypeInverter, Driver: "mock", SampleRate: 10},
		{ID: "motion-1", Type: ports.DeviceTypeMotion, Driver: "mock", SampleRate: 5},
		{ID: "dut-1", Type: ports.DeviceTypeDUT, Driver: "mock", SampleRate: 5},
	}
	for _, c := range cfgs {
		if err := a.devices.Register(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

// registerRealDevices 注册真实设备配置（通过环境变量 W497_REAL_DEVICES=1 启用）。
//
// 各设备的串口/IP 参数按实际硬件调整后，即可接入真实硬件：
//
//	{ID: "env-1", Type: ports.DeviceTypeEnvSensor, Driver: "env_sensor", SampleRate: 2,
//		Options: map[string]string{"port": "COM3", "baudRate": "9600", "slaveId": "1"}},
//	{ID: "motion-1", Type: ports.DeviceTypeMotion, Driver: "motion", SampleRate: 10,
//		Options: map[string]string{"host": "192.168.1.100", "port": "502"}},
//	{ID: "dut-1", Type: ports.DeviceTypeDUT, Driver: "dut", SampleRate: 5,
//		Options: map[string]string{"port": "COM5", "baudRate": "9600"}},
//	{ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "pressure", SampleRate: 10,
//		Options: map[string]string{"port": "COM4", "baudRate": "9600"}},
func (a *App) registerRealDevices(ctx context.Context) error {
	cfgs := []ports.DeviceConfig{
		{ID: "env-1", Type: ports.DeviceTypeEnvSensor, Driver: "env_sensor", SampleRate: 2,
			Options: map[string]string{"port": "COM3", "baudRate": "9600", "slaveId": "1"}},
		{ID: "motion-1", Type: ports.DeviceTypeMotion, Driver: "motion", SampleRate: 10,
			Options: map[string]string{"host": "192.168.1.100", "port": "502"}},
		{ID: "dut-1", Type: ports.DeviceTypeDUT, Driver: "dut", SampleRate: 5,
			Options: map[string]string{"port": "COM5", "baudRate": "9600"}},
		{ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "pressure", SampleRate: 10,
			Options: map[string]string{"port": "COM4", "baudRate": "9600"}},
		{ID: "inv-1", Type: ports.DeviceTypeInverter, Driver: "mock", SampleRate: 10},
	}
	for _, c := range cfgs {
		if err := a.devices.Register(ctx, c); err != nil {
			return err
		}
	}
	return nil
}
