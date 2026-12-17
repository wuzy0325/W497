package device

import (
	"fmt"

	"w497/desktop-wails/adapters/outbound/device/cdp"
	"w497/desktop-wails/adapters/outbound/device/dut"
	"w497/desktop-wails/adapters/outbound/device/envsensor"
	"w497/desktop-wails/adapters/outbound/device/mock"
	"w497/desktop-wails/adapters/outbound/device/motion"
	"w497/desktop-wails/adapters/outbound/device/motion/b140"
	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/adapters/outbound/device/plcinverter"
	"w497/desktop-wails/adapters/outbound/device/pressure"
	"w497/desktop-wails/ports"
)

// Factory 是 ports.IDeviceFactory 的实现。
//
// 根据 DeviceConfig.Driver 字段选择具体驱动：
//   - "mock"        : 物理仿真（已实现）
//   - "motion"      : 4 轴运动控制器 TCP 驱动
//   - "env_sensor"  : 温湿度计 Modbus RTU 驱动
//   - "dut"         : 被测风速设备 RS232 驱动
//   - "pressure"    : 高精度压力传感器 RS232 驱动
//   - "cdp"         : CDP 模块式压力校验仪串口驱动（4800 8N2）
//   - "p1604"       : DAQ-P-1604 压力扫描阀 TCP 驱动（16 路压力 + 大气压 + 大气温）
//   - "plc_inverter": PLC 网关变频器驱动（Modbus TCP：上位机 → PLC → ACS510）
//
// 多个 Mock 设备共享同一 mock.Plant 实例实现物理状态联动。
type Factory struct {
	logger    ports.ILogger
	mockPlant *mock.Plant // 共享物理状态
}

// NewFactory 构造工厂。
//
// 内部创建共享的 mock.Plant，所有 Mock 设备使用同一 Plant 实例。
//
// 同时注入 motion.B140Factory：通过函数变量解耦 motion 包与 b140 子包的循环依赖，
// 使得后续 motion.Driver 在 controllerType=b140 时能创建真实的 B140Controller，
// 也使得 application/motion.MotionManager.Connect 在创建 B140 控制器时不报
// "B140Factory 未注册" 错误。
//
// 时序约束：本函数在 App.Startup 中先于 MotionManager 创建调用，
// 因此在 MotionManager.Connect 触发时 B140Factory 一定已就绪。
func NewFactory(logger ports.ILogger) *Factory {
	// 注入 B140 工厂：通过 ports.SetB140Factory 注册，motion 包内部通过 ports.B140Factory 读取。
	// motion 包不能直接 import b140 子包（会形成循环导入：
	// motion → b140 → motion），故通过函数变量在工厂构造阶段完成注入。
	// 透传 logger 给底层控制器，便于 B140 在协议交互失败时记录结构化日志。
	ports.SetB140Factory(func(profile ports.MotionControllerProfile) ports.MotionController {
		return b140.NewB140Controller(profile, logger)
	})
	// 注入 NewSimulated 工厂：application 层通过此工厂创建 SimulatedController，
	// 避免直接 import adapters 层的 NewSimulatedController 构造函数。
	ports.SetNewSimulated(func(profile ports.MotionControllerProfile) ports.MotionController {
		return motion.NewSimulatedController(profile)
	})
	return &Factory{logger: logger, mockPlant: mock.NewPlant()}
}

// Create 根据配置创建对应 IDevice 实例。
// 不支持的 driver 返回错误，遵守 OCP：新增驱动只需在 switch 增加分支。
func (f *Factory) Create(cfg ports.DeviceConfig) (ports.IDevice, error) {
	switch cfg.Driver {
	case "mock":
		return NewBase(cfg, mock.New(cfg.Type, f.mockPlant), f.logger), nil
	case "motion":
		motionCfg, err := motion.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		// 将完整 cfg.Options 与 logger 透传给 motion.New，
		// 由 driver 内部根据 opts["controllerType"] 选择底层控制器实现。
		return NewBase(cfg, motion.New(motionCfg, cfg.Options, f.logger), f.logger), nil
	case "env_sensor":
		envCfg, err := envsensor.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		return NewBase(cfg, envsensor.New(envCfg), f.logger), nil
	case "dut":
		dutCfg, err := dut.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		return NewBase(cfg, dut.New(dutCfg), f.logger), nil
	case "pressure":
		presCfg, err := pressure.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		return NewBase(cfg, pressure.New(presCfg), f.logger), nil
	case "cdp":
		// CDP 模块式压力校验仪（4800 8N2 串口）
		cdpCfg, err := cdp.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		return NewBase(cfg, cdp.New(cdpCfg), f.logger), nil
	case "p1604":
		// DAQ-P-1604 压力扫描阀（TCP 数据流 + UDP 发现）
		p1604Cfg, err := p1604.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		return NewBase(cfg, p1604.New(p1604Cfg), f.logger), nil
	case "plc_inverter":
		// PLC 网关变频器（Modbus TCP）：W497 上位机 → PLC → ACS510
		plcCfg, err := plcinverter.ParseConfig(cfg.Options)
		if err != nil {
			return nil, err
		}
		return NewBase(cfg, plcinverter.New(plcCfg, f.logger), f.logger), nil
	default:
		return nil, fmt.Errorf("不支持的设备驱动: %q (id=%s)", cfg.Driver, cfg.ID)
	}
}
