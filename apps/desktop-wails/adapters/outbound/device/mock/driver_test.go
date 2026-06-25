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
