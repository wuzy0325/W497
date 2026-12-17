package mock

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// 写入 50Hz 后多次读取，频率应一阶滞后逼近 50。
func TestMockInverter_FrequencyApproachesTarget(t *testing.T) {
	d := New(ports.DeviceTypeInverter, nil)
	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{
		Name: "set_freq", Params: map[string]float64{"value": 50},
	}))

	// 50 次迭代足以让一阶滞后（α=0.2）逼近 target
	for i := 0; i < 80; i++ {
		_, _ = d.ReadOnce(context.Background())
	}
	r, _ := d.ReadOnce(context.Background())
	require.InDelta(t, 50.0, r.Fields["freq"], 0.5, "频率应逼近 50Hz")
}

// 写入角度 90° 后应一阶滞后逼近。
func TestMockMotion_AngleApproachesTarget(t *testing.T) {
	d := New(ports.DeviceTypeMotion, nil)
	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{
		Name: "move_to", Params: map[string]float64{"angle": 90},
	}))
	for i := 0; i < 60; i++ {
		_, _ = d.ReadOnce(context.Background())
	}
	r, _ := d.ReadOnce(context.Background())
	require.InDelta(t, 90.0, r.Fields["angle"], 0.5)
}

// 环境传感器读数应在合理区间。
func TestMockEnvSensor_ReadingInRange(t *testing.T) {
	d := New(ports.DeviceTypeEnvSensor, nil)
	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	require.InDelta(t, 101375, r.Fields["pressure"], 100)
	require.InDelta(t, 25.5, r.Fields["temperature"], 1.5)
	require.InDelta(t, 51, r.Fields["humidity"], 2)
}

// 压力扫描阀 mock 读数应包含 18 通道字段（ch1..ch16 + atm_pressure + atm_temperature）
// 及主仪表盘大气压 env_pressure（CH1 换算为 Pa）。
func TestMockPressureScanner_ReadOnce_ReturnsAllChannels(t *testing.T) {
	d := New(ports.DeviceTypePressureScanner, nil)
	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	for i := 0; i < p1604.NumPressureChannels; i++ {
		_, ok := r.Fields[p1604.PressureFieldName(i)]
		require.True(t, ok, "缺少 ch%d 字段", i+1)
	}
	require.InDelta(t, 101325, r.Fields[p1604.FieldAtmPressure], 50)
	require.InDelta(t, 25.5, r.Fields[p1604.FieldAtmTemperature], 1)
	// 主仪表盘大气压取 CH1（psi 基准）换算为 Pa
	require.InDelta(t, 101325, r.Fields[p1604.FieldEnvPressure], 10)
	pa, ok := p1604.PressureToPa(
		r.Fields[p1604.PressureFieldName(p1604.ChannelEnvPressure)], p1604.DefaultUnit,
	)
	require.True(t, ok)
	require.InDelta(t, r.Fields[p1604.FieldEnvPressure], pa, 1e-6)

	// mock 模式下置零/切单位命令应 no-op 成功
	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{Name: "zero_calibrate"}))
	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{
		Name: "set_unit", Params: map[string]float64{"coefficient": 6.894757},
	}))
}

// 验证共享 Plant 联动：变频器频率上升后，差压读数增大。
func TestMockDevices_SharedPlantLinkage(t *testing.T) {
	plant := NewPlant()
	inv := New(ports.DeviceTypeInverter, plant)
	press := New(ports.DeviceTypePressure, plant)

	// 先读差压（初始频率为 0，差压应为 0）
	r0, _ := press.ReadOnce(context.Background())
	require.InDelta(t, 0, r0.Fields["delta_p"], 1e-6, "初始频率 0 时差压为 0")

	// 变频器写入 40Hz 并多次读取让频率逼近
	_ = inv.WriteOnce(context.Background(), ports.Command{
		Name: "set_freq", Params: map[string]float64{"value": 40},
	})
	for i := 0; i < 80; i++ {
		_, _ = inv.ReadOnce(context.Background())
	}

	// 此时差压传感器应读到 >0 的值
	r1, _ := press.ReadOnce(context.Background())
	t.Logf("频率 40Hz 时差压 = %.4f", r1.Fields["delta_p"])
	require.Greater(t, r1.Fields["delta_p"], 1.0, "频率 40Hz 时差压应为正值")
}
