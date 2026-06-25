package physics

import (
	"math"

	"w497/desktop-wails/core/units"
)

// VelocityFromDeltaP 由皮托管动压差计算流速。
//
// 公式参考 SRS-v2 §2.3 (2)：
//
//	v = sqrt( 2·ΔP / ρ )
//
// 入参单位：
//
//	dp  : 差压 (Pa)
//	rho : 空气密度 (kg/m³)
//
// 返回：流速 (m/s)。
//
// 当 rho ≤ 0 时返回 0 兜底，避免除零；调用方应保证传入密度合理。
func VelocityFromDeltaP(dp units.Pressure, rho units.Density) units.Velocity {
	if rho <= 0 {
		return 0
	}
	if dp <= 0 {
		return 0
	}
	return units.Velocity(math.Sqrt(2 * float64(dp) / float64(rho)))
}
