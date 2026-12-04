// Package motion 中的 conversions.go 提供运动控制器工程单位与脉冲之间的转换函数。
//
// 这些函数用于：
//   - 将上层业务给定的工程单位（mm 或 °）转换为驱动器可识别的脉冲数；
//   - 将驱动器上报的脉冲数 / 编码器计数值还原为工程单位；
//   - 判断轴是否已回到原点。
//
// 计算公式（与 spec add-b140-motion-driver Task 2 对齐）：
//   - LINEAR 轴：PulsesPerUnit = (StepsPerRev × MicroSteps) / Lead
//   - ROTARY 轴：PulsesPerUnit = (StepsPerRev × MicroSteps × GearRatio) / 360
//
// 字段语义说明：
//   - StepsPerRev 为「每转脉冲数」（脉冲/转，例如 200），而非步距角；
//   - MicroSteps 为细分数；
//   - Lead 为丝杠螺距（mm），仅 LINEAR 轴使用；
//   - GearRatio 为减速比，仅 ROTARY 轴使用；
//   - EncoderScale 为编码器刻度（每计数对应的工程单位）。
//
// nil 安全：当必要字段为 nil 或除数为 0 时，相关函数返回 0，
// 以避免触发空指针 panic 或除零错误，调用方据此可判断配置缺失。
package motion

import "math"

// homedThreshold 已回零位置的容差（工程单位）。
//
// 直线轴为 0.01 mm，旋转轴为 0.01°；
// 机械回零通常可稳定收敛在该范围内。
const homedThreshold = 0.01

// PulsesPerUnit 返回每工程单位对应的脉冲数。
//
// 计算公式：
//   - LINEAR 轴：(StepsPerRev × MicroSteps) / Lead，单位：脉冲/mm
//   - ROTARY 轴：(StepsPerRev × MicroSteps × GearRatio) / 360，单位：脉冲/°
//
// 当以下任一情况发生时返回 0：
//   - StepsPerRev 或 MicroSteps 为 nil / <=0；
//   - LINEAR 轴的 Lead 为 nil / 0；
//   - ROTARY 轴的 GearRatio 为 nil / 0；
//   - 轴类型未识别时按 LINEAR 处理。
func PulsesPerUnit(cfg AxisConfig) float64 {
	// 必要字段缺失或非法时返回 0，避免空指针与除零错误。
	if cfg.StepsPerRev == nil || cfg.MicroSteps == nil {
		return 0
	}
	stepsPerRev := float64(*cfg.StepsPerRev)
	microSteps := float64(*cfg.MicroSteps)
	if stepsPerRev <= 0 || microSteps <= 0 {
		return 0
	}

	// ROTARY 轴：脉冲/° = (每转脉冲 × 细分 × 减速比) / 360
	if cfg.Kind == AxisKindRotary {
		if cfg.GearRatio == nil {
			return 0
		}
		gearRatio := *cfg.GearRatio
		if gearRatio == 0 {
			return 0
		}
		return (stepsPerRev * microSteps * gearRatio) / 360.0
	}

	// 默认按 LINEAR 处理：脉冲/mm = (每转脉冲 × 细分) / 螺距
	if cfg.Lead == nil {
		return 0
	}
	lead := *cfg.Lead
	if lead == 0 {
		return 0
	}
	return (stepsPerRev * microSteps) / lead
}

// EngineeringToPulse 将工程单位（mm 或 °）转换为脉冲数。
//
// 转换流程：
//  1. 调用 PulsesPerUnit 计算每工程单位对应的脉冲数；
//  2. 若轴方向反转（Inverted=true），对脉冲取负号；
//  3. 使用 math.Round 四舍五入到最近的整数脉冲。
//
// 当 PulsesPerUnit 为 0（必要字段缺失）时返回 0。
func EngineeringToPulse(cfg AxisConfig, value float64) int64 {
	ppu := PulsesPerUnit(cfg)
	if ppu == 0 {
		return 0
	}
	// 反转时取负号，保证电机方向与工程方向一致。
	sign := 1.0
	if cfg.Inverted {
		sign = -1.0
	}
	return int64(math.Round(sign * value * ppu))
}

// PulseToEngineering 将脉冲数转换回工程单位（mm 或 °）。
//
// 转换流程：
//  1. 调用 PulsesPerUnit 计算每工程单位对应的脉冲数；
//  2. 若轴方向反转（Inverted=true），对脉冲取负号以还原实际工程方向。
//
// 当 PulsesPerUnit 为 0（必要字段缺失）时返回 0。
// 与 EngineeringToPulse 互为逆运算，往返误差不超过 1 个脉冲对应的工程单位。
func PulseToEngineering(cfg AxisConfig, pulses int64) float64 {
	ppu := PulsesPerUnit(cfg)
	if ppu == 0 {
		return 0
	}
	// 反转轴读取脉冲时同样取负号，保持与 EngineeringToPulse 对称。
	sign := 1.0
	if cfg.Inverted {
		sign = -1.0
	}
	return sign * float64(pulses) / ppu
}

// EngineeringToEncoderCount 将工程单位转换为编码器计数值。
//
// 计算公式：编码器计数 = round(工程值 / EncoderScale)
//
// 当 EncoderScale 为 nil 或为 0 时返回 0。
func EngineeringToEncoderCount(cfg AxisConfig, value float64) int64 {
	if cfg.EncoderScale == nil {
		return 0
	}
	scale := *cfg.EncoderScale
	if scale == 0 {
		return 0
	}
	return int64(math.Round(value / scale))
}

// EncoderCountToEngineering 将编码器计数值转换回工程单位。
//
// 计算公式：工程值 = 编码器计数 × EncoderScale
//
// 当 EncoderScale 为 nil 时返回 0。
// 与 EngineeringToEncoderCount 互为逆运算，往返误差不超过 1 个编码器刻度。
func EncoderCountToEngineering(cfg AxisConfig, count int64) float64 {
	if cfg.EncoderScale == nil {
		return 0
	}
	return float64(count) * (*cfg.EncoderScale)
}

// IsHomed 判断轴是否已回到原点。
//
// 判定规则：位置在 ±0.01 工程单位内时视为已回零。
// 该容差对直线轴为 0.01 mm，对旋转轴为 0.01°，
// 能够覆盖机械回零的常规精度。
//
// 参数 cfg 保留用于未来扩展（如按轴自定义容差），当前未使用。
func IsHomed(position float64, cfg AxisConfig) bool {
	_ = cfg // 预留：后续可基于 cfg 提供按轴容差。
	return math.Abs(position) < homedThreshold
}
