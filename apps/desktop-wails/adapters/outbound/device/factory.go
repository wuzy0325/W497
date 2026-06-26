package device

import (
	"fmt"

	"w497/desktop-wails/adapters/outbound/device/mock"
	"w497/desktop-wails/ports"
)

// Factory 是 ports.IDeviceFactory 的实现。
//
// 根据 DeviceConfig.Driver 字段选择具体驱动：
//   - "mock"   : 物理仿真（已实现）
//   - "serial" : 串口驱动（待实现，后续计划）
//   - "modbus" : Modbus 驱动（待实现）
//   - "tcp"    : TCP 驱动（待实现）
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
	default:
		return nil, fmt.Errorf("不支持的设备驱动: %q (id=%s)", cfg.Driver, cfg.ID)
	}
}
