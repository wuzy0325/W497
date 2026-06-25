// Package units 定义 W497 系统使用的强类型值对象。
//
// 设计目标：
//   - 避免不同物理量数值串用（如把温度当压力传入）
//   - 在构造时校验有效域，无效输入立即返回哨兵错误
//   - 所有类型均为基础数值类型的别名，零运行时开销
//
// 单位约定：
//   - Velocity    : m/s
//   - Pressure    : Pa
//   - Temperature : °C（计算时手动转 K）
//   - Humidity    : %RH，范围 [0, 100]
//   - Angle       : °，范围 [0, +∞)
//   - Hz          : Hz
//   - Density     : kg/m³
package units

import "errors"

// 哨兵错误：构造失败时返回，可用 errors.Is 判定。
var (
	// ErrInvalidVelocity 速度无效（必须 ≥ 0）。
	ErrInvalidVelocity = errors.New("无效速度: 必须 ≥ 0 m/s")
	// ErrInvalidPressure 压力无效（必须 ≥ 0）。
	ErrInvalidPressure = errors.New("无效压力: 必须 ≥ 0 Pa")
	// ErrInvalidTemperature 温度无效（必须 ≥ 绝对零度 -273.15°C）。
	ErrInvalidTemperature = errors.New("无效温度: 必须 ≥ -273.15 °C")
	// ErrInvalidHumidity 湿度无效（必须在 [0,100] %RH）。
	ErrInvalidHumidity = errors.New("无效湿度: 必须在 [0,100] %RH")
	// ErrInvalidAngle 角度无效（必须 ≥ 0，仅支持正向）。
	ErrInvalidAngle = errors.New("无效角度: 必须 ≥ 0 °")
)

// Velocity 速度，单位 m/s。
type Velocity float64

// NewVelocity 构造速度值对象，负值返回 ErrInvalidVelocity。
func NewVelocity(v float64) (Velocity, error) {
	if v < 0 {
		return 0, ErrInvalidVelocity
	}
	return Velocity(v), nil
}

// Pressure 压力，单位 Pa。
type Pressure float64

// NewPressure 构造压力值对象，负值返回 ErrInvalidPressure。
func NewPressure(p float64) (Pressure, error) {
	if p < 0 {
		return 0, ErrInvalidPressure
	}
	return Pressure(p), nil
}

// Temperature 温度，单位 °C。
type Temperature float64

// NewTemperature 构造温度值对象，低于绝对零度返回 ErrInvalidTemperature。
func NewTemperature(t float64) (Temperature, error) {
	if t < -273.15 {
		return 0, ErrInvalidTemperature
	}
	return Temperature(t), nil
}

// Humidity 相对湿度，单位 %RH。
type Humidity float64

// NewHumidity 构造湿度值对象，越界返回 ErrInvalidHumidity。
func NewHumidity(h float64) (Humidity, error) {
	if h < 0 || h > 100 {
		return 0, ErrInvalidHumidity
	}
	return Humidity(h), nil
}

// Angle 角度，单位 °，仅支持非负（W497 运动控制系统约束）。
type Angle float64

// NewAngle 构造角度值对象，负值返回 ErrInvalidAngle。
func NewAngle(a float64) (Angle, error) {
	if a < 0 {
		return 0, ErrInvalidAngle
	}
	return Angle(a), nil
}

// Hz 频率，单位 Hz。用于变频器输出频率。
type Hz float64

// Density 空气密度，单位 kg/m³。
type Density float64
