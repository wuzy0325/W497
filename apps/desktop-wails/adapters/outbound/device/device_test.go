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

// 验证 Factory 能创建新硬件驱动（motion / env_sensor / dut / pressure）。
func TestFactory_CreateRealDrivers(t *testing.T) {
	tests := []struct {
		driver    string
		dtype     ports.DeviceType
		opts      map[string]string
		expectErr bool
	}{
		{"motion", ports.DeviceTypeMotion, map[string]string{"host": "192.168.1.10", "port": "502"}, false},
		{"env_sensor", ports.DeviceTypeEnvSensor, map[string]string{"port": "COM3", "slaveId": "1"}, false},
		{"dut", ports.DeviceTypeDUT, map[string]string{"port": "COM5"}, false},
		{"pressure", ports.DeviceTypePressure, map[string]string{"port": "COM4"}, false},
		{"p1604", ports.DeviceTypePressureScanner, map[string]string{"host": "192.168.3.101", "port": "9000"}, false},
		// ParseConfig 错误路径：缺失必需参数 / 非法参数
		{"motion", ports.DeviceTypeMotion, map[string]string{}, true},
		{"env_sensor", ports.DeviceTypeEnvSensor, map[string]string{}, true},
		{"dut", ports.DeviceTypeDUT, map[string]string{}, true},
		{"pressure", ports.DeviceTypePressure, map[string]string{}, true},
		{"p1604", ports.DeviceTypePressureScanner, map[string]string{"unit": "bar"}, true},
		{"p1604", ports.DeviceTypePressureScanner, map[string]string{"port": "70000"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.driver, func(t *testing.T) {
			f := NewFactory(nil)
			dev, err := f.Create(ports.DeviceConfig{
				ID:      "d-" + tt.driver,
				Type:    tt.dtype,
				Driver:  tt.driver,
				Options: tt.opts,
			})
			if tt.expectErr {
				require.Error(t, err, "缺失参数时应返回错误")
				return
			}
			require.NoError(t, err, "创建 %s 驱动应成功", tt.driver)
			require.Equal(t, tt.dtype, dev.Type())
		})
	}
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

// 验证 Factory 创建的 Mock 设备共享 Plant 状态。
//
// 先读差压（应 ≈0），再创建变频器写入 40Hz 并多次读取让频率逼近，
// 再读差压，断言增大。证明同一 Factory 创建的所有 mock 设备共享物理状态。
func TestFactory_MockDevicesSharePhysicalState(t *testing.T) {
	f := NewFactory(nil)

	press, err := f.Create(ports.DeviceConfig{
		ID: "dp-1", Type: ports.DeviceTypePressure, Driver: "mock",
	})
	require.NoError(t, err)

	inv, err := f.Create(ports.DeviceConfig{
		ID: "inv-1", Type: ports.DeviceTypeInverter, Driver: "mock",
	})
	require.NoError(t, err)

	// 初始差压应为 0
	r0, err := press.Read(context.Background())
	require.NoError(t, err)
	require.InDelta(t, 0, r0.Fields["delta_p"], 0.01, "初始差压应为 0")

	// 变频器写 40Hz
	require.NoError(t, inv.Write(context.Background(), ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": 40},
	}))

	// 多次读取让变频器频率逼近 40
	for i := 0; i < 80; i++ {
		_, _ = inv.Read(context.Background())
	}

	// 差压应增大
	r1, err := press.Read(context.Background())
	require.NoError(t, err)
	t.Logf("Factory 共享 Plant 联动：delta_p = %.4f", r1.Fields["delta_p"])
	require.Greater(t, r1.Fields["delta_p"], 1.0,
		"变频器 40Hz 后差压应 >1Pa")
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
