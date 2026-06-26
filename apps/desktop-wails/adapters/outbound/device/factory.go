package device

import (
	"fmt"

	"w497/desktop-wails/adapters/outbound/device/dut"
	"w497/desktop-wails/adapters/outbound/device/envsensor"
	"w497/desktop-wails/adapters/outbound/device/mock"
	"w497/desktop-wails/adapters/outbound/device/motion"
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
//
// 多个 Mock 设备共享同一 mock.Plant 实例实现物理状态联动。
type Factory struct {
	logger    ports.ILogger
	mockPlant *mock.Plant // 共享物理状态
}

// NewFactory 构造工厂。
//
// 内部创建共享的 mock.Plant，所有 Mock 设备使用同一 Plant 实例。
func NewFactory(logger ports.ILogger) *Factory {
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
		return NewBase(cfg, motion.New(motionCfg), f.logger), nil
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
	default:
		return nil, fmt.Errorf("不支持的设备驱动: %q (id=%s)", cfg.Driver, cfg.ID)
	}
}
