package ports

import (
	"context"
	"time"
)

// DeviceType 设备类型枚举。
//
// 与 W497 系统硬件需求 SRS §5 对应。
type DeviceType string

// 设备类型常量。
const (
	// DeviceTypeEnvSensor 环境传感器（大气压/温度/湿度）。
	DeviceTypeEnvSensor DeviceType = "env_sensor"
	// DeviceTypePressure 系统差压传感器（皮托管动压）。
	DeviceTypePressure DeviceType = "pressure"
	// DeviceTypeInverter 变频器。
	DeviceTypeInverter DeviceType = "inverter"
	// DeviceTypeMotion 运动控制器（角度轴）。
	DeviceTypeMotion DeviceType = "motion"
	// DeviceTypeDUT 被测设备（提供 v_dut）。
	DeviceTypeDUT DeviceType = "dut"
	// DeviceTypeCDP 压力校验仪（CDP 模块式，用于校准/核验）。
	//
	// 与 DeviceTypePressure 区分：
	//   - pressure 是系统差压传感器（皮托管动压，参与实时 PID 闭环，不可中断）
	//   - cdp_calibrator 是标准压力源（仅用于校准/核验，按需读取）
	DeviceTypeCDP DeviceType = "cdp_calibrator"
	// DeviceTypePressureScanner 压力扫描阀（DAQ-P-1604，16 路压力 + 大气压 + 大气温）。
	//
	// 与 DeviceTypePressure 区分：pressure 是单路系统差压传感器（参与 PID 闭环），
	// pressure_scanner 是多通道压力扫描阀（独立监测页面，不参与主测试闭环）。
	DeviceTypePressureScanner DeviceType = "pressure_scanner"
)

// DeviceStatus 设备实时状态。
type DeviceStatus string

// 设备状态常量。
const (
	StatusDisconnected DeviceStatus = "disconnected"
	StatusConnecting   DeviceStatus = "connecting"
	StatusOnline       DeviceStatus = "online"
	StatusError        DeviceStatus = "error"
	StatusReconnecting DeviceStatus = "reconnecting"
)

// Reading 设备一帧读数。
//
// 统一字段定义：Fields 中的 key 由具体设备实现约定，例如：
//   - 环境传感器：pressure / temperature / humidity
//   - 差压传感器：delta_p
//   - 变频器：freq / current / output_pct / running
//   - 运动控制器：angle / target
//   - DUT：v_dut
//   - 压力校验仪（cdp_calibrator）：pressure（Pa）/ unit（1=KPA/2=MPA）/ raw_value
//   - 压力扫描阀（pressure_scanner）：ch1..ch16 / atm_pressure（Pa）/ atm_temperature（°C）
//     / env_pressure（Pa，主仪表盘大气压，取 CH1 换算）
type Reading struct {
	DeviceID  string             // 设备 ID
	Timestamp time.Time          // 采样时间戳
	Fields    map[string]float64 // 字段表
}

// Command 设备写命令。
//
// Name 表示动作类型，Params 是参数。约定示例：
//   - set_freq: {"value": 50}
//   - move_to:  {"angle": 90}
//   - stop:     {}
type Command struct {
	Name   string
	Params map[string]float64
}

// DeviceConfig 设备配置（由系统配置或 UI 传入）。
type DeviceConfig struct {
	ID         string            // 设备唯一 ID
	Type       DeviceType        // 设备类型
	Driver     string            // 具体协议实现，如 "mock"/"serial"/"modbus"/"tcp"
	Options    map[string]string // 协议特定参数（串口号/IP/波特率等）
	SampleRate int               // 采样频率，单位 Hz；≤0 视为默认值
}

// IDevice 统一设备接口。
//
// 并发约束：
//   - Open / Close 串行调用，禁止多 goroutine 并发；
//   - Read / Write / Status / Subscribe 可并发；
//   - 实现方必须保证 Open 幂等、Close 释放所有内部 goroutine 与 channel。
type IDevice interface {
	// ID 设备唯一 ID。
	ID() string
	// Type 设备类型。
	Type() DeviceType
	// Open 连接设备并启动内部循环。幂等。
	Open(ctx context.Context) error
	// Close 关闭设备，释放资源。
	Close() error
	// Read 主动读取一帧最新数据。
	Read(ctx context.Context) (Reading, error)
	// Write 下发命令。
	Write(ctx context.Context, cmd Command) error
	// Status 返回当前状态（基于最近通信结果）。
	Status() DeviceStatus
	// Subscribe 订阅设备推送通道。
	// 该通道由设备实现内部填充，调用方仅消费。
	// 当设备 Close 时，实现方应关闭该通道。
	Subscribe() <-chan Reading
}

// IDeviceFactory 设备工厂。
type IDeviceFactory interface {
	Create(cfg DeviceConfig) (IDevice, error)
}
