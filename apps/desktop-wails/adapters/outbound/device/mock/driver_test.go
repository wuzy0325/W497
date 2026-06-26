package mock

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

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
