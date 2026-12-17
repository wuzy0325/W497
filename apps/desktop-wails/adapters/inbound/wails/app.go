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
	"path/filepath"
	"strconv"

	"w497/desktop-wails/adapters/outbound/device"
	devmotion "w497/desktop-wails/adapters/outbound/device/motion"
	"w497/desktop-wails/adapters/outbound/eventbus"
	"w497/desktop-wails/adapters/outbound/persistence"
	"w497/desktop-wails/adapters/outbound/report"
	appmotion "w497/desktop-wails/application/motion"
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
	logger  ports.ILogger
	bus     ports.IEventBus
	db      *sql.DB
	devices *device.Manager
	factory ports.IDeviceFactory
	dbPath  string

	// 前端可访问的 Services
	DeviceService *DeviceService
	TestService   *TestService
	ReportService *ReportService
	EventService  *EventService

	// 运动控制器管理（应用编排层 + 入站适配器 Service）
	MotionManager *appmotion.MotionManager
	MotionService *MotionService

	// CDP 压力校验仪（仅按需读取，不参与 100ms WS 轮询）
	CDPService *CDPService

	// DAQ-P-1604 压力扫描阀（前端轮询快照 + 置零/切单位/设备发现）
	P1604Service *P1604Service

	// 设置服务：前后端共享 CDP / 温湿度计 / 压力扫描阀配置（写文件 + 启动读取）
	SettingsService *SettingsService

	// 连接服务：运行时切换 CDP / 温湿度计真实/mock 驱动（无需重启应用）
	// 注：仅在 Startup 末尾构造，依赖 devices manager 已完成启动期设备注册
	ConnectionService *ConnectionService
}

// NewApp 构造 App 实例（不执行启动逻辑）。
func NewApp(dbPath string) *App {
	return &App{dbPath: dbPath}
}

// Startup 应用启动入口：按顺序初始化各基础设施与 Service。
//
// 失败语义：任一阶段返回错误前，已初始化的资源（logger/bus/db/devices 等）
// 由 defer 兜底调用 Shutdown 清理，避免资源泄漏（N12 修复）。
func (a *App) Startup(ctx context.Context) error {
	lg, err := logger.NewDevelopment()
	if err != nil {
		return err
	}
	a.logger = lg
	a.logger.Info("应用启动开始", ports.F("db_path", a.dbPath))

	// startupFailed 标志位：return 前若为 true 则触发 Shutdown 清理。
	// 任何 return err 之前置为 true，由 defer 检查后调用 Shutdown。
	startupFailed := true
	defer func() {
		if startupFailed && a.logger != nil {
			a.logger.Warn("应用启动失败，执行资源清理")
			a.Shutdown()
		}
	}()

	a.bus = eventbus.New()

	db, err := persistence.Open(a.dbPath)
	if err != nil {
		return err
	}
	if err := persistence.Migrate(db); err != nil {
		_ = db.Close()
		a.db = nil // 防止 Shutdown 重复 Close
		return err
	}
	a.db = db

	a.factory = device.NewFactory(a.logger)
	a.devices = device.NewManager(a.factory, a.bus, a.logger)

	// 构造 SettingsService 并读取 CDP / 温湿度计配置文件，用于按需注册真实/mock 设备
	// （spec add-cdp-pressure-calibrator Task 17，温湿度计对齐同一模式）
	a.SettingsService = NewSettingsService(a.logger)
	cdpCfg, err := a.SettingsService.LoadCDPConfig()
	if err != nil {
		// 配置文件读取失败不阻塞启动，使用默认值
		a.logger.Warn("CDP 配置文件读取失败，使用默认值", ports.F("err", err.Error()))
		cdpCfg = DefaultCDPSettingsConfig()
	}
	a.logger.Info("CDP 配置已加载",
		ports.F("autoConnect", cdpCfg.CDPAutoConnect),
		ports.F("port", cdpCfg.CDPPort),
		ports.F("address", cdpCfg.CDPAddress),
		ports.F("deviceId", cdpCfg.CDPDeviceId))

	// 读取温湿度计配置（与 CDP 同模式：失败回退默认值，不阻塞启动）
	envCfg, err := a.SettingsService.LoadEnvSensorConfig()
	if err != nil {
		a.logger.Warn("温湿度计配置文件读取失败，使用默认值", ports.F("err", err.Error()))
		envCfg = DefaultEnvSensorSettingsConfig()
	}
	a.logger.Info("温湿度计配置已加载",
		ports.F("autoConnect", envCfg.EnvAutoConnect),
		ports.F("port", envCfg.EnvPort),
		ports.F("slaveId", envCfg.EnvSlaveId),
		ports.F("deviceId", envCfg.EnvDeviceId))

	// 读取压力扫描阀（DAQ-P-1604）配置（与 CDP/温湿度计同模式：失败回退默认值，不阻塞启动）
	p1604Cfg, err := a.SettingsService.LoadP1604Config()
	if err != nil {
		a.logger.Warn("压力扫描阀配置文件读取失败，使用默认值", ports.F("err", err.Error()))
		p1604Cfg = DefaultP1604SettingsConfig()
	}
	a.logger.Info("压力扫描阀配置已加载",
		ports.F("autoConnect", p1604Cfg.P1604AutoConnect),
		ports.F("host", p1604Cfg.P1604Host),
		ports.F("port", p1604Cfg.P1604Port),
		ports.F("deviceId", p1604Cfg.P1604DeviceId))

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

	// CDP 设备独立注册：根据 cdpCfg.CDPAutoConnect 选择真实驱动或 mock 驱动。
	// 真实驱动注册失败时**不回退 mock**，保持未连接状态——与运行时 ConnectionService
	// 行为对齐（避免 mock 数据误导用户以为已连接，用户可到温湿度计页面点"立即连接"重试）。
	if err := a.registerCDPDevice(ctx, cdpCfg); err != nil {
		a.logger.Warn("CDP 设备注册失败", ports.F("err", err.Error()))
	}

	// 温湿度计独立注册：与 CDP 同模式，依据 envCfg.EnvAutoConnect 选真实/mock 驱动。
	// 真实驱动注册失败时**不回退 mock**，保持未连接状态——与运行时 ConnectionService
	// 行为对齐（避免 mock 数据误导用户以为已连接，用户可到温湿度计页面点"立即连接"重试）。
	if err := a.registerEnvSensorDevice(ctx, envCfg); err != nil {
		a.logger.Warn("温湿度计设备注册失败", ports.F("err", err.Error()))
	}

	// 压力扫描阀独立注册：与 CDP/温湿度计同模式，依据 p1604-settings.json 选真实/mock 驱动。
	if err := a.registerP1604Device(ctx, p1604Cfg); err != nil {
		a.logger.Warn("压力扫描阀设备注册失败", ports.F("err", err.Error()))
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
	// 急停联动：停 PID 与运行中的任务（UseCase.Stop 会取消 Runner/PID 的 context）
	a.DeviceService.SetTaskStopper(testUC.Stop)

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

	// 初始化运动控制器管理器：
	//   - Profile YAML 文件存放于 %APPDATA%/W497/motion-profiles.yaml；
	//   - 首次启动目录不存在时自动创建（0755 权限）；
	//   - LoadProfiles 失败不阻塞应用启动，仅记日志（用户规则 9：每个设备独立线程，互不阻塞）；
	//   - StartPolling 必须在 LoadProfiles 之后调用，避免对空 Profile 列表轮询。
	appDataDir := os.Getenv("APPDATA")
	if appDataDir == "" {
		appDataDir = "."
	}
	motionProfilesDir := filepath.Join(appDataDir, "W497")
	_ = os.MkdirAll(motionProfilesDir, 0o755)
	motionStore := devmotion.NewProfileStore(filepath.Join(motionProfilesDir, "motion-profiles.yaml"))
	a.MotionManager = appmotion.NewMotionManager(motionStore, a.bus, a.logger)
	if err := a.MotionManager.LoadProfiles(); err != nil {
		a.logger.Warn("运动控制器 Profile 加载失败", ports.F("err", err.Error()))
	}
	a.MotionManager.StartPolling(ctx)
	a.MotionService = NewMotionService(a.MotionManager, a.logger)

	// 初始化 CDP 压力校验仪 Service（仅按需读取，不参与周期轮询）
	// 复用 device.Manager，前端通过 CDPService.CDPReadMeasurement 等方法按需拉取
	a.CDPService = NewCDPService(a.devices, a.logger)

	// 初始化 DAQ-P-1604 压力扫描阀 Service（前端按需轮询 18 通道快照 + 置零/切单位/发现）
	a.P1604Service = NewP1604Service(a.devices, a.logger)

	// 初始化运行时连接切换 Service：暴露 EnvSensorConnect/Disconnect + CDPConnect/Disconnect
	// 给前端，让用户在修改串口/从站/波特率后无需重启应用即可切换真实/mock 驱动。
	// 必须放在所有设备启动期注册（registerCDPDevice/registerEnvSensorDevice 等）之后，
	// 否则 Connect 调用时找不到设备槽位。
	a.ConnectionService = NewConnectionService(a.devices, a.logger)

	a.logger.Info("应用启动完成")
	startupFailed = false // 启动成功，关闭清理 defer
	return nil
}

// Shutdown 应用关闭：按依赖反序释放资源。
func (a *App) Shutdown() {
	if a.logger != nil {
		a.logger.Info("应用准备关闭")
	}
	// 先关闭运动控制器管理器（停止轮询 goroutine + 断开所有 controller），
	// 再关闭设备管理器，避免轮询与设备关闭竞态。
	if a.MotionManager != nil {
		a.MotionManager.Shutdown()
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

// 注：MotionManager 已作为 App 的导出字段直接暴露（Task 9 起），
// 无需再提供同名 getter 方法（Go 不允许字段与方法同名）。

func (a *App) registerDefaultMockDevices(ctx context.Context) error {
	cfgs := []ports.DeviceConfig{
		{ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "mock", SampleRate: 10},
		{ID: "inv-1", Type: ports.DeviceTypeInverter, Driver: "mock", SampleRate: 10},
		{ID: "motion-1", Type: ports.DeviceTypeMotion, Driver: "mock", SampleRate: 5},
		{ID: "dut-1", Type: ports.DeviceTypeDUT, Driver: "mock", SampleRate: 5},
		// CDP 校验仪由 registerCDPDevice 独立注册（依据 cdp-settings.json 自动选择 mock/真实）
		// 温湿度计由 registerEnvSensorDevice 独立注册（依据 env-sensor-settings.json）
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
// 注：CDP 校验仪与温湿度计不在此注册，分别由 registerCDPDevice / registerEnvSensorDevice
// 依据配置文件独立处理（cdp-settings.json / env-sensor-settings.json）。
// 其他设备（motion/dut/dp）的串口/IP 参数仍在此硬编码，待后续按需迁移到配置文件。
func (a *App) registerRealDevices(ctx context.Context) error {
	// PLC 网关变频器：现场 IP 由 W497_PLC_HOST 覆盖，默认取 PLC 侧提供的地址。
	plcHost := os.Getenv("W497_PLC_HOST")
	if plcHost == "" {
		plcHost = "192.168.2.10"
	}
	cfgs := []ports.DeviceConfig{
		{ID: "motion-1", Type: ports.DeviceTypeMotion, Driver: "motion", SampleRate: 10,
			Options: map[string]string{"host": "192.168.1.100", "port": "502"}},
		{ID: "dut-1", Type: ports.DeviceTypeDUT, Driver: "dut", SampleRate: 5,
			Options: map[string]string{"port": "COM5", "baudRate": "9600"}},
		{ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "pressure", SampleRate: 10,
			Options: map[string]string{"port": "COM4", "baudRate": "9600"}},
		{ID: "inv-1", Type: ports.DeviceTypeInverter, Driver: "plc_inverter", SampleRate: 2,
			Options: map[string]string{"host": plcHost, "port": "502", "unitId": "255"}},
		// CDP / 温湿度计由独立注册函数依据配置文件处理
	}
	for _, c := range cfgs {
		if err := a.devices.Register(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

// registerCDPDevice 根据 CDP 配置文件决定注册真实驱动还是 mock 驱动。
//
// 行为：
//   - cdpCfg.CDPAutoConnect=true 时尝试注册真实 cdp 驱动；失败时**不回退 mock**，
//     保持未连接状态并返回错误（与运行时 ConnectionService.CDPConnect 对齐）；
//   - cdpCfg.CDPAutoConnect=false 时直接注册 mock 驱动（前端联调场景）；
//   - 任一注册失败返回错误（由调用方决定是否阻塞，本场景仅记日志）。
//
// 设计原则：
//   - 设备 ID 优先采用配置文件中的 cdpDeviceId（默认 "cdp-1"）；
//   - 真实驱动失败时不回退 mock：避免 mock 数据误导用户以为已连接，
//     用户可在 CDP 页面点"立即连接"修正参数后重试，或点"断开"主动切 mock。
func (a *App) registerCDPDevice(ctx context.Context, cdpCfg CDPSettingsConfig) error {
	// 若 ID 已被占用（极端情况：cdpDeviceId 与其他设备 ID 冲突），直接返回错误
	if _, exists := a.devices.Get(cdpCfg.CDPDeviceId); exists {
		return fmt.Errorf("CDP 设备 ID 已被占用: %s", cdpCfg.CDPDeviceId)
	}

	if cdpCfg.CDPAutoConnect {
		// 真实驱动：使用配置文件的串口/地址/波特率
		cfg := ports.DeviceConfig{
			ID:         cdpCfg.CDPDeviceId,
			Type:       ports.DeviceTypeCDP,
			Driver:     "cdp",
			SampleRate: 1,
			Options: map[string]string{
				"port":     cdpCfg.CDPPort,
				"baudRate": strconv.Itoa(cdpCfg.CDPBaudRate),
				"address":  cdpCfg.CDPAddress,
			},
		}
		if err := a.devices.Register(ctx, cfg); err != nil {
			// 真实驱动注册失败：不回退 mock，保持未连接状态让用户明确感知失败。
			// 与运行时 ConnectionService.CDPConnect 同策略——回退 mock 会导致前端
			// 先收 error 事件再收 online 事件，按钮显示"已连接"但实际是 mock，
			// 用户无法区分真实连接与 mock 模式。用户可到 CDP 页面点"立即连接"重试。
			a.logger.Warn("真实 CDP 驱动注册失败，保持未连接状态",
				ports.F("err", err.Error()),
				ports.F("port", cdpCfg.CDPPort))
			return fmt.Errorf("真实 CDP 驱动注册失败: %w", err)
		}
		a.logger.Info("已注册真实 CDP 驱动", ports.F("port", cdpCfg.CDPPort))
		return nil
	}

	// mock 模式：固定 101325 Pa + 小噪声
	cfg := ports.DeviceConfig{
		ID:         cdpCfg.CDPDeviceId,
		Type:       ports.DeviceTypeCDP,
		Driver:     "mock",
		SampleRate: 1,
	}
	return a.devices.Register(ctx, cfg)
}

// registerEnvSensorDevice 根据温湿度计配置文件决定注册真实驱动还是 mock 驱动。
//
// 行为对齐 registerCDPDevice：
//   - envCfg.EnvAutoConnect=true 时尝试注册真实 env_sensor 驱动；失败时**不回退 mock**，
//     保持未连接状态并返回错误（与运行时 ConnectionService.EnvSensorConnect 对齐）；
//   - envCfg.EnvAutoConnect=false 时直接注册 mock 驱动（无硬件联调场景）；
//   - ID 冲突或注册失败返回错误，由调用方决定是否阻塞（本场景仅记日志）。
//
// 设计原则：
//   - 设备 ID 优先采用配置文件中的 envDeviceId（默认 "env-1"）；
//   - 真实驱动使用 envsensor 包出厂参数 19200 8N2 + 配置的从站地址；
//   - 真实驱动失败时不回退 mock：避免 mock 数据误导用户以为已连接，
//     用户可在温湿度计页面点"立即连接"修正参数后重试，或点"断开"主动切 mock。
func (a *App) registerEnvSensorDevice(ctx context.Context, envCfg EnvSensorSettingsConfig) error {
	// 若 ID 已被占用，直接返回错误（与 CDP 同模式）
	if _, exists := a.devices.Get(envCfg.EnvDeviceId); exists {
		return fmt.Errorf("温湿度计设备 ID 已被占用: %s", envCfg.EnvDeviceId)
	}

	if envCfg.EnvAutoConnect {
		// 真实驱动：使用配置文件的串口/波特率/从站地址
		cfg := ports.DeviceConfig{
			ID:         envCfg.EnvDeviceId,
			Type:       ports.DeviceTypeEnvSensor,
			Driver:     "env_sensor",
			SampleRate: 2,
			Options: map[string]string{
				"port":     envCfg.EnvPort,
				"baudRate": strconv.Itoa(envCfg.EnvBaudRate),
				"slaveId":  strconv.Itoa(envCfg.EnvSlaveId),
			},
		}
		if err := a.devices.Register(ctx, cfg); err != nil {
			// 真实驱动注册失败：不回退 mock，保持未连接状态让用户明确感知失败。
			// 与运行时 ConnectionService.EnvSensorConnect 同策略——回退 mock 会导致
			// 前端先收 error 事件再收 online 事件，按钮显示"已连接"但实际是 mock，
			// 用户无法区分真实连接与 mock 模式。用户可到温湿度计页面点"立即连接"重试。
			a.logger.Warn("真实温湿度计驱动注册失败，保持未连接状态",
				ports.F("err", err.Error()),
				ports.F("port", envCfg.EnvPort))
			return fmt.Errorf("真实温湿度计驱动注册失败: %w", err)
		}
		a.logger.Info("已注册真实温湿度计驱动", ports.F("port", envCfg.EnvPort))
		return nil
	}

	// mock 模式：固定温湿度 + 小噪声（供前端联调）
	cfg := ports.DeviceConfig{
		ID:         envCfg.EnvDeviceId,
		Type:       ports.DeviceTypeEnvSensor,
		Driver:     "mock",
		SampleRate: 2,
	}
	return a.devices.Register(ctx, cfg)
}

// registerP1604Device 根据压力扫描阀配置文件决定注册真实驱动还是 mock 驱动。
//
// 行为对齐 registerCDPDevice / registerEnvSensorDevice：
//   - p1604Cfg.P1604AutoConnect=true 时尝试注册真实 p1604 驱动（TCP 握手 + 启动数据流）；
//     失败时**不回退 mock**，保持未连接状态并返回错误；
//   - p1604Cfg.P1604AutoConnect=false 时直接注册 mock 驱动（无硬件联调场景）；
//   - ID 冲突或注册失败返回错误，由调用方决定是否阻塞（本场景仅记日志）。
func (a *App) registerP1604Device(ctx context.Context, cfg P1604SettingsConfig) error {
	if _, exists := a.devices.Get(cfg.P1604DeviceId); exists {
		return fmt.Errorf("压力扫描阀设备 ID 已被占用: %s", cfg.P1604DeviceId)
	}

	if cfg.P1604AutoConnect {
		realCfg := buildP1604DeviceConfig(
			cfg.P1604DeviceId, "p1604", cfg.P1604Host,
			cfg.P1604Port, cfg.P1604SamplePeriodMs, cfg.P1604Unit)
		if err := a.devices.Register(ctx, realCfg); err != nil {
			a.logger.Warn("真实压力扫描阀驱动注册失败，保持未连接状态",
				ports.F("err", err.Error()),
				ports.F("host", cfg.P1604Host),
				ports.F("port", cfg.P1604Port))
			return fmt.Errorf("真实压力扫描阀驱动注册失败: %w", err)
		}
		a.logger.Info("已注册真实压力扫描阀驱动",
			ports.F("host", cfg.P1604Host),
			ports.F("port", cfg.P1604Port))
		return nil
	}

	return a.devices.Register(ctx, buildP1604DeviceConfig(cfg.P1604DeviceId, "mock", "", 0, 0, ""))
}
