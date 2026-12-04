// Package motion 中的 conversions_test.go 为 conversions.go 提供单元测试。
//
// 覆盖场景：
//   - LINEAR / ROTARY 轴的 PulsesPerUnit 默认值；
//   - EngineeringToPulse / PulseToEngineering 往返一致性；
//   - Inverted=true 时符号反转；
//   - nil 字段安全（返回 0）；
//   - IsHomed 边界值（±0.0099 true，±0.0101 false）；
//   - 编码器转换往返一致性。
package motion

import (
	"math"
	"testing"
)

// intPtr 构造 int 指针的辅助函数，便于测试构造 AxisConfig。
func intPtr(v int) *int { return &v }

// floatPtr 构造 float64 指针的辅助函数，便于测试构造 AxisConfig。
func floatPtr(v float64) *float64 { return &v }

// TestConversions_PulsesPerUnit_LINEAR轴_返回320 验证 LINEAR 轴默认配置下的 PulsesPerUnit。
//
// 配置：stepsPerRev=200, microSteps=8, lead=5
// 期望：(200 × 8) / 5 = 320 脉冲/mm
func TestConversions_PulsesPerUnit_LINEAR轴_返回320(t *testing.T) {
	cfg := AxisConfig{
		Kind:        AxisKindLinear,
		StepsPerRev: intPtr(200),
		MicroSteps:  intPtr(8),
		Lead:        floatPtr(5),
	}
	got := PulsesPerUnit(cfg)
	if got != 320 {
		t.Errorf("LINEAR PulsesPerUnit = %v, want 320", got)
	}
}

// TestConversions_PulsesPerUnit_ROTARY轴_返回约4_44 验证 ROTARY 轴默认配置下的 PulsesPerUnit。
//
// 配置：stepsPerRev=200, microSteps=8, gearRatio=1
// 期望：(200 × 8 × 1) / 360 ≈ 4.4444 脉冲/°
func TestConversions_PulsesPerUnit_ROTARY轴_返回约4_44(t *testing.T) {
	cfg := AxisConfig{
		Kind:        AxisKindRotary,
		StepsPerRev: intPtr(200),
		MicroSteps:  intPtr(8),
		GearRatio:   floatPtr(1),
	}
	got := PulsesPerUnit(cfg)
	want := (200.0 * 8.0 * 1.0) / 360.0
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("ROTARY PulsesPerUnit = %v, want %v", got, want)
	}
}

// TestConversions_EngineeringPulse_双向往返一致 验证工程值↔脉冲的往返一致性。
//
// 由于脉冲取整会引入误差，往返误差不超过 1 个脉冲对应的工程单位。
func TestConversions_EngineeringPulse_双向往返一致(t *testing.T) {
	cfg := AxisConfig{
		Kind:        AxisKindLinear,
		StepsPerRev: intPtr(200),
		MicroSteps:  intPtr(8),
		Lead:        floatPtr(5),
	}
	ppu := PulsesPerUnit(cfg) // 320 脉冲/mm
	tolerance := 1.0 / ppu    // 1 个脉冲对应的工程值

	for _, v := range []float64{0, 1, 10, -10, 0.1, -0.1, 1234.5678, -9999.999} {
		pulses := EngineeringToPulse(cfg, v)
		back := PulseToEngineering(cfg, pulses)
		if math.Abs(back-v) > tolerance {
			t.Errorf("round-trip value=%v: pulses=%v back=%v, tolerance=%v",
				v, pulses, back, tolerance)
		}
	}
}

// TestConversions_Inverted_符号反转正确 验证 Inverted=true 时脉冲符号反转。
//
// 反转轴：10mm 应映射到 -3200 脉冲；-3200 脉冲应还原为 10mm。
func TestConversions_Inverted_符号反转正确(t *testing.T) {
	cfg := AxisConfig{
		Kind:        AxisKindLinear,
		StepsPerRev: intPtr(200),
		MicroSteps:  intPtr(8),
		Lead:        floatPtr(5),
		Inverted:    true,
	}

	// 10mm → -3200 脉冲
	pulses := EngineeringToPulse(cfg, 10)
	if pulses != -3200 {
		t.Errorf("Inverted EngineeringToPulse(10) = %v, want -3200", pulses)
	}

	// -3200 脉冲 → 10mm
	back := PulseToEngineering(cfg, -3200)
	if math.Abs(back-10) > 1e-9 {
		t.Errorf("Inverted PulseToEngineering(-3200) = %v, want 10", back)
	}

	// 同时验证非反转轴的对照：10mm → +3200 脉冲
	nonInverted := cfg
	nonInverted.Inverted = false
	if got := EngineeringToPulse(nonInverted, 10); got != 3200 {
		t.Errorf("non-Inverted EngineeringToPulse(10) = %v, want 3200", got)
	}
}

// TestConversions_空字段_安全返回0 验证必要字段缺失时所有函数均安全返回 0。
func TestConversions_空字段_安全返回0(t *testing.T) {
	// 完全空的配置：所有函数应返回 0，不触发 panic。
	empty := AxisConfig{}
	if got := PulsesPerUnit(empty); got != 0 {
		t.Errorf("empty PulsesPerUnit = %v, want 0", got)
	}
	if got := EngineeringToPulse(empty, 10); got != 0 {
		t.Errorf("empty EngineeringToPulse = %v, want 0", got)
	}
	if got := PulseToEngineering(empty, 1000); got != 0 {
		t.Errorf("empty PulseToEngineering = %v, want 0", got)
	}
	if got := EngineeringToEncoderCount(empty, 10); got != 0 {
		t.Errorf("empty EngineeringToEncoderCount = %v, want 0", got)
	}
	if got := EncoderCountToEngineering(empty, 1000); got != 0 {
		t.Errorf("empty EncoderCountToEngineering = %v, want 0", got)
	}

	// LINEAR 轴缺少 Lead：PulsesPerUnit 应返回 0。
	linearNoLead := AxisConfig{
		Kind:        AxisKindLinear,
		StepsPerRev: intPtr(200),
		MicroSteps:  intPtr(8),
	}
	if got := PulsesPerUnit(linearNoLead); got != 0 {
		t.Errorf("LINEAR without Lead: PulsesPerUnit = %v, want 0", got)
	}

	// ROTARY 轴缺少 GearRatio：PulsesPerUnit 应返回 0。
	rotaryNoGear := AxisConfig{
		Kind:        AxisKindRotary,
		StepsPerRev: intPtr(200),
		MicroSteps:  intPtr(8),
	}
	if got := PulsesPerUnit(rotaryNoGear); got != 0 {
		t.Errorf("ROTARY without GearRatio: PulsesPerUnit = %v, want 0", got)
	}

	// 缺少 StepsPerRev / MicroSteps：PulsesPerUnit 应返回 0。
	missingSteps := AxisConfig{
		Kind: AxisKindLinear,
		Lead: floatPtr(5),
	}
	if got := PulsesPerUnit(missingSteps); got != 0 {
		t.Errorf("missing StepsPerRev/MicroSteps: PulsesPerUnit = %v, want 0", got)
	}

	// EncoderScale 为 0：EngineeringToEncoderCount 应返回 0。
	zeroScale := AxisConfig{EncoderScale: floatPtr(0)}
	if got := EngineeringToEncoderCount(zeroScale, 10); got != 0 {
		t.Errorf("zero EncoderScale: EngineeringToEncoderCount = %v, want 0", got)
	}
}

// TestConversions_IsHomedBoundary_容差正确 验证 IsHomed 在 ±0.01 边界附近的行为。
//
// 期望：|position| < 0.01 时为 true，|position| >= 0.01 时为 false。
//   - ±0.0099 → true
//   - ±0.0101 → false
func TestConversions_IsHomedBoundary_容差正确(t *testing.T) {
	cfg := AxisConfig{}

	// ±0.0099 在容差内 → true
	if !IsHomed(0.0099, cfg) {
		t.Errorf("IsHomed(0.0099) = false, want true")
	}
	if !IsHomed(-0.0099, cfg) {
		t.Errorf("IsHomed(-0.0099) = false, want true")
	}

	// ±0.0101 超出容差 → false
	if IsHomed(0.0101, cfg) {
		t.Errorf("IsHomed(0.0101) = true, want false")
	}
	if IsHomed(-0.0101, cfg) {
		t.Errorf("IsHomed(-0.0101) = true, want false")
	}

	// 0 位置 → true
	if !IsHomed(0, cfg) {
		t.Errorf("IsHomed(0) = false, want true")
	}

	// 较大位置 → false
	if IsHomed(1.0, cfg) {
		t.Errorf("IsHomed(1.0) = true, want false")
	}
}

// TestConversions_EncoderCount_双向往返一致 验证工程值↔编码器计数的往返一致性。
//
// 由于计数取整会引入误差，往返误差不超过 1 个编码器刻度。
func TestConversions_EncoderCount_双向往返一致(t *testing.T) {
	cfg := AxisConfig{
		EncoderScale: floatPtr(0.005), // 0.005 mm/计数
	}
	tolerance := 0.005 // 1 个编码器刻度

	for _, v := range []float64{0, 1, 10, -10, 0.025, 1234.5678, -9999.999} {
		count := EngineeringToEncoderCount(cfg, v)
		back := EncoderCountToEngineering(cfg, count)
		if math.Abs(back-v) > tolerance {
			t.Errorf("encoder round-trip value=%v: count=%v back=%v, tolerance=%v",
				v, count, back, tolerance)
		}
	}

	// 显式验证一个已知值：10mm / 0.005 = 2000 计数
	if got := EngineeringToEncoderCount(cfg, 10); got != 2000 {
		t.Errorf("EngineeringToEncoderCount(10) = %v, want 2000", got)
	}
	if got := EncoderCountToEngineering(cfg, 2000); math.Abs(got-10) > 1e-9 {
		t.Errorf("EncoderCountToEngineering(2000) = %v, want 10", got)
	}
}
