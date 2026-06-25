package backend

import (
	"context"
	"database/sql"

	"w497/desktop-wails/adapters/device"
	"w497/desktop-wails/adapters/eventbus"
	"w497/desktop-wails/adapters/persistence"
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
}

// NewApp 构造 App 实例（不执行启动逻辑）。
// 真实启动在 Startup 内完成，便于在测试中注入假实现。
//
// dbPath 为 SQLite 数据库文件路径（绝对路径）。
func NewApp(dbPath string) *App {
	return &App{dbPath: dbPath}
}

// Startup 应用启动入口：按顺序初始化各基础设施与 Service。
// 任一步骤失败都会返回错误，由调用方决定是否中止进程。
func (a *App) Startup(ctx context.Context) error {
	// 1) 日志
	lg, err := logger.NewDevelopment()
	if err != nil {
		return err
	}
	a.logger = lg
	a.logger.Info("应用启动开始", ports.F("db_path", a.dbPath))

	// 2) 事件总线
	a.bus = eventbus.New()

	// 3) 数据库 + 迁移
	db, err := persistence.Open(a.dbPath)
	if err != nil {
		return err
	}
	if err := persistence.Migrate(db); err != nil {
		_ = db.Close()
		return err
	}
	a.db = db

	// 4) 设备工厂与管理器
	a.factory = device.NewFactory(a.logger)
	a.devices = device.NewManager(a.factory, a.bus, a.logger)

	// 5) 注册默认 mock 设备组（开发态默认开启）
	if err := a.registerDefaultMockDevices(ctx); err != nil {
		a.logger.Warn("默认 mock 设备注册失败", ports.F("err", err.Error()))
	}

	// 6) 构造 Services
	a.DeviceService = NewDeviceService(a.devices, a.logger)
	a.TestService = NewTestService(a.logger)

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

// registerDefaultMockDevices 注册默认 5 个 mock 设备。
// 真实部署时应改为根据系统配置注册具体驱动。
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
