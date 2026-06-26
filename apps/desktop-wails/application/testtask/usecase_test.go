package testtask

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"w497/desktop-wails/adapters/outbound/eventbus"
	"w497/desktop-wails/ports"
)

// fakeDeviceLookup 实现 DeviceLookup 接口。
type fakeDeviceLookup struct {
	devices map[string]ports.IDevice
}

func (f *fakeDeviceLookup) Get(id string) (ports.IDevice, bool) {
	d, ok := f.devices[id]
	return d, ok
}

func TestUseCase_Start_EmptyPoints_ReturnsError(t *testing.T) {
	bus := eventbus.New()
	defer bus.Close()

	uc := NewUseCase(Deps{Bus: bus})
	_, err := uc.Start(context.Background(), StartTaskRequest{
		Name:    "test",
		Points:  []float64{},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "点位列表不能为空")
}

func TestUseCase_StartStop(t *testing.T) {
	bus := eventbus.New()
	defer bus.Close()

	uc := NewUseCase(Deps{Bus: bus})

	// Start - 无设备注册，runner 会立即失败，但 Start 本身应成功
	resp, err := uc.Start(context.Background(), StartTaskRequest{
		Name:           "test",
		Operator:       "张三",
		DUTSN:          "DUT-001",
		TargetVelocity: 5.0,
		Points:         []float64{0, 15, 30},
		StableKeepS:    0.1,
		StableTimeoutS: 0.5,
		SampleWindowS:  0.2,
	})
	require.NoError(t, err)
	require.NotEmpty(t, resp.TaskID)

	// 等待 runner 退出（没有设备注册，会立即失败）
	time.Sleep(100 * time.Millisecond)

	// 此时 runner 已退出，Status 返回 lastProgress
	status := uc.Status()
	require.Equal(t, "failed", status.Status)
}

func TestUseCase_Start_DoubleStart_ReturnsError(t *testing.T) {
	bus := eventbus.New()
	defer bus.Close()

	uc := NewUseCase(Deps{Bus: bus})

	_, err := uc.Start(context.Background(), StartTaskRequest{
		Name:           "test",
		TargetVelocity: 5.0,
		Points:         []float64{0, 15},
		StableKeepS:    0.1,
		StableTimeoutS: 0.5,
		SampleWindowS:  0.2,
	})
	require.NoError(t, err)

	// 第二次启动应失败
	_, err = uc.Start(context.Background(), StartTaskRequest{
		Name:           "test2",
		TargetVelocity: 5.0,
		Points:         []float64{0, 15},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "已有测试任务在运行")
}

func TestSnapshot_ApplyAndCurrent(t *testing.T) {
	s := &Snapshot{}

	// 应用环境读数
	s.Apply(ports.Reading{
		Fields: map[string]float64{"pressure": 101325, "temperature": 25, "humidity": 50},
	})
	cur := s.Current()
	// 环境值
	require.True(t, cur.EnvP > 101300, "EnvP should be ~101325, got %f", cur.EnvP)
	require.True(t, cur.EnvT > 24 && cur.EnvT < 26, "EnvT should be ~25, got %f", cur.EnvT)

	// 应用差压
	s.Apply(ports.Reading{
		Fields: map[string]float64{"delta_p": 10},
	})
	cur = s.Current()
	require.True(t, cur.DeltaP > 9 && cur.DeltaP < 11, "DeltaP should be ~10, got %f", cur.DeltaP)
	require.True(t, cur.VCalc > 0, "VCalc should be > 0, got %f", cur.VCalc)

	// 应用变频器
	s.Apply(ports.Reading{
		Fields: map[string]float64{"freq": 25},
	})
	cur = s.Current()
	require.True(t, cur.Freq > 24 && cur.Freq < 26, "Freq should be ~25, got %f", cur.Freq)
}

func TestSnapshot_ToSample(t *testing.T) {
	s := &Snapshot{}

	s.Apply(ports.Reading{
		Fields: map[string]float64{"pressure": 101325, "temperature": 25, "humidity": 50},
	})
	s.Apply(ports.Reading{
		Fields: map[string]float64{"delta_p": 10},
	})

	sample := s.ToSample()
	require.True(t, sample.EnvP > 101300, "EnvP should be ~101325, got %f", sample.EnvP)
	require.True(t, sample.EnvT > 24 && sample.EnvT < 26, "EnvT should be ~25, got %f", sample.EnvT)
	require.True(t, sample.DeltaP > 9 && sample.DeltaP < 11, "DeltaP should be ~10, got %f", sample.DeltaP)
	require.True(t, sample.VCalc > 0, "VCalc should be > 0, got %f", sample.VCalc)
}
