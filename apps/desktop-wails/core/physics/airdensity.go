// Package physics 提供 W497 系统所需的物理计算纯函数。
//
// 本包内所有函数：
//   - 纯函数：相同输入恒得相同输出，无副作用
//   - 单位明确：通过 units 包的强类型限定，避免量纲错误
//   - 无 I/O：禁止引用 IO、log、time 等副作用包
//
// 主要内容：
//   - AirDensity         ：湿空气密度（CIPM 简化版）
//   - VelocityFromDeltaP ：差压求流速（伯努利方程）
package physics

import (
	"math"

	"w497/desktop-wails/core/units"
)

// 物理常量。
const (
	// rDryAir 干空气比气体常数，单位 J/(kg·K)。
	rDryAir = 287.05
	// rVapor 水蒸气比气体常数，单位 J/(kg·K)。
	rVapor = 461.495
	// zeroCelsiusInKelvin 0°C 对应的开氏度。
	zeroCelsiusInKelvin = 273.15
)

// AirDensity 计算湿空气密度（CIPM 简化版）。
//
// 公式参考 SRS-v2 §2.3 (1)：
//
//	P_sv = 611.2 · exp( 17.62·T / (243.12 + T) )    （Pa）
//	P_v  = RH/100 · P_sv                              （Pa）
//	P_d  = P - P_v                                    （Pa）
//	ρ    = P_d / (R_d · T_K) + P_v / (R_v · T_K)
//
// 入参单位：
//
//	p  : 环境绝对压力 (Pa)
//	t  : 环境温度 (°C)
//	rh : 环境相对湿度 (%RH)
//
// 返回：湿空气密度 (kg/m³)。
func AirDensity(p units.Pressure, t units.Temperature, rh units.Humidity) units.Density {
	tC := float64(t)
	tK := tC + zeroCelsiusInKelvin
	// 饱和水蒸气分压 (Pa)
	pSv := 611.2 * math.Exp(17.62*tC/(243.12+tC))
	// 实际水蒸气分压 (Pa)
	pV := float64(rh) / 100.0 * pSv
	// 干空气分压 (Pa)
	pD := float64(p) - pV
	// 湿空气密度 = 干空气贡献 + 水蒸气贡献
	rho := pD/(rDryAir*tK) + pV/(rVapor*tK)
	return units.Density(rho)
}
