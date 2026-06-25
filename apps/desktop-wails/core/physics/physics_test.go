package physics

import (
	"testing"

	"github.com/stretchr/testify/require"

	"w497/desktop-wails/core/units"
)

// TestAirDensity_StandardCondition_Around1p18 验证 25°C/50%RH/101.325 kPa 下密度约 1.18 kg/m³。
func TestAirDensity_StandardCondition_Around1p18(t *testing.T) {
	p, err := units.NewPressure(101325)
	require.NoError(t, err)
	tp, err := units.NewTemperature(25)
	require.NoError(t, err)
	rh, err := units.NewHumidity(50)
	require.NoError(t, err)

	rho := AirDensity(p, tp, rh)
	require.InDelta(t, 1.18, float64(rho), 0.02, "标准条件下密度应约为 1.18 kg/m³")
}

// TestAirDensity_DryAirZeroDeg_Around1p29 验证 0°C/0%RH/101.325 kPa 下干空气密度约 1.29 kg/m³。
func TestAirDensity_DryAirZeroDeg_Around1p29(t *testing.T) {
	p, _ := units.NewPressure(101325)
	tp, _ := units.NewTemperature(0)
	rh, _ := units.NewHumidity(0)

	rho := AirDensity(p, tp, rh)
	require.InDelta(t, 1.29, float64(rho), 0.01, "干空气 0°C 时密度应约为 1.29 kg/m³")
}

// TestVelocityFromDeltaP_Typical 验证典型差压情境：ΔP=10Pa, ρ=1.2 → v ≈ 4.082 m/s。
func TestVelocityFromDeltaP_Typical(t *testing.T) {
	dp, _ := units.NewPressure(10)
	v := VelocityFromDeltaP(dp, 1.2)
	require.InDelta(t, 4.082, float64(v), 0.01)
}

// TestVelocityFromDeltaP_ZeroDeltaP 验证 ΔP=0 时 v=0。
func TestVelocityFromDeltaP_ZeroDeltaP(t *testing.T) {
	dp, _ := units.NewPressure(0)
	v := VelocityFromDeltaP(dp, 1.2)
	require.Equal(t, units.Velocity(0), v)
}

// TestVelocityFromDeltaP_ZeroDensity 验证密度异常时返回 0 兜底。
func TestVelocityFromDeltaP_ZeroDensity(t *testing.T) {
	dp, _ := units.NewPressure(10)
	v := VelocityFromDeltaP(dp, 0)
	require.Equal(t, units.Velocity(0), v)
}
