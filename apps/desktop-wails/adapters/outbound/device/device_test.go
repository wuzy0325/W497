package device

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"w497/desktop-wails/adapters/outbound/eventbus"
	"w497/desktop-wails/ports"
)

// 验证 Factory 能根据 driver=mock 创建设备。
func TestFactory_CreateMock(t *testing.T) {
	f := NewFactory(nil)
	dev, err := f.Create(ports.DeviceConfig{
		ID:     "inv-1",
		Type:   ports.DeviceTypeInverter,
		Driver: "mock",
	})
	require.NoError(t, err)
	require.Equal(t, "inv-1", dev.ID())
	require.Equal(t, ports.DeviceTypeInverter, dev.Type())
}

func TestFactoryMockDevicesSharePhysicalState(t *testing.T) {
	ctx := context.Background()
	f := NewFactory(nil)

	inverter, err := f.Create(ports.DeviceConfig{ID: "inv-1", Type: ports.DeviceTypeInverter, Driver: "mock"})
	require.NoError(t, err)
	pressure, err := f.Create(ports.DeviceConfig{ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "mock"})
	require.NoError(t, err)

	before, err := pressure.Read(ctx)
	require.NoError(t, err)

	require.NoError(t, inverter.Write(ctx, ports.Command{Name: "set_freq", Params: map[string]float64{"value": 40}}))
	for i := 0; i < 40; i++ {
		_, err = inverter.Read(ctx)
		require.NoError(t, err)
	}

	after, err := pressure.Read(ctx)
	require.NoError(t, err)
	require.Greater(t, after.Fields["delta_p"], before.Fields["delta_p"]+1)
}

// 验证未知 driver 返回错误。
func TestFactory_UnknownDriver_ReturnsError(t *testing.T) {
	f := NewFactory(nil)
	_, err := f.Create(ports.DeviceConfig{ID: "x", Type: ports.DeviceTypeDUT, Driver: "unknown"})
	require.Error(t, err)
}

// 验证 BaseDevice 完整生命周期：Open → readLoop 推送 → Close 关闭通道。
func TestBaseDevice_LifecycleAndSubscribe(t *testing.T) {
	f := NewFactory(nil)
	dev, err := f.Create(ports.DeviceConfig{
		ID:         "env-1",
		Type:       ports.DeviceTypeEnvSensor,
		Driver:     "mock",
		SampleRate: 20,
	})
	require.NoError(t, err)
	require.Equal(t, ports.StatusDisconnected, dev.Status())

	require.NoError(t, dev.Open(context.Background()))
	require.Equal(t, ports.StatusOnline, dev.Status())

	// 应能从 Subscribe 通道接收到至少一帧数据
	ch := dev.Subscribe()
	select {
	case r, ok := <-ch:
		require.True(t, ok)
		require.Equal(t, "env-1", r.DeviceID)
		require.Contains(t, r.Fields, "pressure")
	case <-time.After(2 * time.Second):
		t.Fatal("2s 内未收到推送数据")
	}

	require.NoError(t, dev.Close())
	require.Equal(t, ports.StatusDisconnected, dev.Status())
}

// 验证 Manager 注册-查询-关闭流程。
func TestManager_RegisterGetClose(t *testing.T) {
	bus := eventbus.New()
	defer func() { _ = bus.Close() }()
	mgr := NewManager(NewFactory(nil), bus, nil)

	cfg := ports.DeviceConfig{
		ID:         "inv-1",
		Type:       ports.DeviceTypeInverter,
		Driver:     "mock",
		SampleRate: 10,
	}
	require.NoError(t, mgr.Register(context.Background(), cfg))

	dev, ok := mgr.Get("inv-1")
	require.True(t, ok)
	require.NotNil(t, dev)

	// 重复注册应失败
	require.Error(t, mgr.Register(context.Background(), cfg))

	require.NoError(t, mgr.Close("inv-1"))
	_, ok = mgr.Get("inv-1")
	require.False(t, ok)
}
