// Package cdp 的 driver_test.go 对 driver.go 进行单元测试。
//
// 测试策略：
//   - 通过 NewClientWithPort 注入 fake 串口，避免依赖真实硬件
//   - 构造已连接状态的 Driver：调用 Connect 后再测试 ReadOnce/WriteOnce
//   - 覆盖：Connect/Disconnect 幂等、ReadOnce 单位换算、WriteOnce 命令路由、未连接错误
package cdp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"w497/desktop-wails/ports"
)

// newConnectedDriver 构造一个已 Connect 的 Driver，预置 fake 响应。
//
// 用于跳过 Connect 流程，直接测试 ReadOnce/WriteOnce。
func newConnectedDriver(t *testing.T, responses ...[]byte) (*Driver, *fakeSerialPort) {
	t.Helper()
	port := newFakePort(responses...)
	c := NewClientWithPort(port, "001")
	d := &Driver{cfg: Config{Port: "COM_TEST", Address: "001"}, client: c}
	return d, port
}

// TestParseConfigDefaults 验证 ParseConfig 缺省值。
func TestParseConfigDefaults(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"port": "COM8"})
	require.NoError(t, err)
	assert.Equal(t, "COM8", cfg.Port)
	assert.Equal(t, DefaultBaudRate, cfg.BaudRate)
	assert.Equal(t, DefaultDataBits, cfg.DataBits)
	assert.Equal(t, DefaultStopBits, cfg.StopBits)
	assert.Equal(t, "N", cfg.Parity)
	assert.Equal(t, DefaultAddress, cfg.Address)
}

// TestParseConfigMissingPort 验证缺少 port 报错。
func TestParseConfigMissingPort(t *testing.T) {
	_, err := ParseConfig(map[string]string{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少 port")
}

// TestParseConfigCustomValues 验证自定义参数解析。
func TestParseConfigCustomValues(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{
		"port":     "COM9",
		"baudRate": "9600",
		"address":  "042",
		"dataBits": "7",
		"stopBits": "1",
		"parity":   "e",
	})
	require.NoError(t, err)
	assert.Equal(t, "COM9", cfg.Port)
	assert.Equal(t, 9600, cfg.BaudRate)
	assert.Equal(t, "042", cfg.Address)
	assert.Equal(t, 7, cfg.DataBits)
	assert.Equal(t, 1, cfg.StopBits)
	assert.Equal(t, "E", cfg.Parity)
}

// TestParseConfigInvalidBaudRate 验证非法 baudRate 报错。
func TestParseConfigInvalidBaudRate(t *testing.T) {
	_, err := ParseConfig(map[string]string{
		"port":     "COM8",
		"baudRate": "abc",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "非法的 baudRate")
}

// TestDriverConnectIdempotent 验证 Connect 失败幂等。
//
// 注意：此用例会真实尝试打开不存在的串口，预期失败；
// 验证失败时不修改 client，后续调用按"未连接"路径返回错误。
func TestDriverConnectIdempotent(t *testing.T) {
	d := New(Config{Port: "COM_FAKE_NOT_EXIST", Address: "001"})

	// Connect 失败，client 应保持 nil
	err := d.Connect(context.Background())
	require.Error(t, err)
	assert.Nil(t, d.Client(), "Connect 失败后 client 应为 nil")

	// 再次 Connect 仍按未连接路径走，不会 panic
	err = d.Connect(context.Background())
	require.Error(t, err)

	// ReadOnce 应返回"未连接"错误
	_, err = d.ReadOnce(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}

// TestDriverReadOnceKpa 验证 KPA 单位换算为 Pa。
func TestDriverReadOnceKpa(t *testing.T) {
	d, _ := newConnectedDriver(t, []byte("1:F:MRMD: 0.000005:KPA\x00"))

	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	assert.InDelta(t, 0.000005, r.Fields["raw_value"], 1e-9)
	assert.InDelta(t, 0.005, r.Fields["pressure"], 1e-9, "KPA × 1000 → Pa")
	assert.Equal(t, float64(1), r.Fields["unit"])
}

// TestDriverReadOnceMpa 验证 MPA 单位换算为 Pa。
func TestDriverReadOnceMpa(t *testing.T) {
	d, _ := newConnectedDriver(t, []byte("1:F:MRMD: 0.0001:MPA\x00"))

	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	assert.InDelta(t, 0.0001, r.Fields["raw_value"], 1e-9)
	assert.InDelta(t, 100.0, r.Fields["pressure"], 1e-6, "MPA × 1000000 → Pa")
	assert.Equal(t, float64(2), r.Fields["unit"])
}

// TestDriverReadOnceUnknownUnit 验证未知单位保持原值。
func TestDriverReadOnceUnknownUnit(t *testing.T) {
	d, _ := newConnectedDriver(t, []byte("1:F:MRMD: 1.23:FOO\x00"))

	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	assert.InDelta(t, 1.23, r.Fields["raw_value"], 1e-9)
	assert.InDelta(t, 1.23, r.Fields["pressure"], 1e-9, "未知单位保持原值")
	assert.Equal(t, float64(0), r.Fields["unit"])
}

// TestDriverWriteOnceZeroClear 验证 zero_clear 命令路由。
func TestDriverWriteOnceZeroClear(t *testing.T) {
	d, port := newConnectedDriver(t, []byte("1:F:OZERO\x00"))

	err := d.WriteOnce(context.Background(), ports.Command{Name: "zero_clear"})
	require.NoError(t, err)

	sent := port.sentBytes()
	assert.Equal(t, []byte("001:W:OZERO\x00"), sent)
}

// TestDriverWriteOnceCancelZero 验证 cancel_zero 命令路由。
func TestDriverWriteOnceCancelZero(t *testing.T) {
	d, port := newConnectedDriver(t, []byte("1:F:MZERO\x00"))

	err := d.WriteOnce(context.Background(), ports.Command{Name: "cancel_zero"})
	require.NoError(t, err)

	sent := port.sentBytes()
	assert.Equal(t, []byte("001:W:MZERO\x00"), sent)
}

// TestDriverWriteOnceSetBaudRate 验证 set_baud_rate 命令路由。
func TestDriverWriteOnceSetBaudRate(t *testing.T) {
	d, port := newConnectedDriver(t, []byte("1:F:OBAUD\x00"))

	err := d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_baud_rate",
		Params: map[string]float64{"baud": 9600},
	})
	require.NoError(t, err)

	sent := port.sentBytes()
	assert.Equal(t, []byte("001:W:OBAUD:9600\x00"), sent)
}

// TestDriverWriteOnceSetBaudRateMissingParam 验证 set_baud_rate 缺参数报错。
func TestDriverWriteOnceSetBaudRateMissingParam(t *testing.T) {
	d, _ := newConnectedDriver(t)

	err := d.WriteOnce(context.Background(), ports.Command{Name: "set_baud_rate"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少 baud 参数")
}

// TestDriverWriteOnceUnsupportedCommand 验证未知命令报错。
func TestDriverWriteOnceUnsupportedCommand(t *testing.T) {
	d, _ := newConnectedDriver(t)

	err := d.WriteOnce(context.Background(), ports.Command{Name: "do_something_else"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不支持的命令")
}

// TestDriverReadOnceNotConnected 验证未连接时 ReadOnce 报错。
func TestDriverReadOnceNotConnected(t *testing.T) {
	d := New(Config{Port: "COM8", Address: "001"})

	_, err := d.ReadOnce(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}

// TestDriverWriteOnceNotConnected 验证未连接时 WriteOnce 报错。
func TestDriverWriteOnceNotConnected(t *testing.T) {
	d := New(Config{Port: "COM8", Address: "001"})

	err := d.WriteOnce(context.Background(), ports.Command{Name: "zero_clear"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}

// TestDriverDisconnectIdempotent 验证 Disconnect 幂等。
func TestDriverDisconnectIdempotent(t *testing.T) {
	d, _ := newConnectedDriver(t)

	require.NoError(t, d.Disconnect())
	// 再次调用不应 panic
	require.NoError(t, d.Disconnect())
	assert.Nil(t, d.Client())
}

// TestDriverDisconnectNilSafe 验证未 Connect 时 Disconnect 安全。
func TestDriverDisconnectNilSafe(t *testing.T) {
	d := New(Config{Port: "COM8", Address: "001"})
	err := d.Disconnect()
	assert.NoError(t, err)
}

// TestDriverClientAccessor 验证 Client() 返回底层客户端。
func TestDriverClientAccessor(t *testing.T) {
	d, _ := newConnectedDriver(t, []byte("1:F:OVER:DPS-EX V00.00.00.27\x00"))

	c := d.Client()
	require.NotNil(t, c)

	ver, err := c.ReadSoftwareVersion()
	require.NoError(t, err)
	assert.Equal(t, "DPS-EX V00.00.00.27", ver)
}
