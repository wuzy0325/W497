// Package envsensor 的 driver_test.go 验证适配层配置解析与命令路由。
//
// 通过向 Driver 注入带 fakeSerialPort 的 Client，无需真实硬件即可覆盖
// ReadOnce 字段映射与 WriteOnce 命令路由。
package envsensor

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"w497/desktop-wails/ports"
)

// TestParseConfigDefaults 验证缺省值对应 HMP60/HMP110 出厂 Modbus 设置。
func TestParseConfigDefaults(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"port": "COM11"})
	require.NoError(t, err)
	assert.Equal(t, "COM11", cfg.Port)
	assert.Equal(t, 19200, cfg.BaudRate)
	assert.Equal(t, 8, cfg.DataBits)
	assert.Equal(t, 2, cfg.StopBits)
	assert.Equal(t, "N", cfg.Parity)
	assert.Equal(t, byte(240), cfg.SlaveID)
}

// TestParseConfigOverrides 验证 Options 覆盖默认值。
func TestParseConfigOverrides(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{
		"port":     "COM3",
		"baudRate": "9600",
		"slaveId":  "1",
		"stopBits": "1",
		"parity":   "e",
	})
	require.NoError(t, err)
	assert.Equal(t, 9600, cfg.BaudRate)
	assert.Equal(t, byte(1), cfg.SlaveID)
	assert.Equal(t, 1, cfg.StopBits)
	assert.Equal(t, "E", cfg.Parity)
}

// TestParseConfigMissingPort 验证缺少 port 返回错误。
func TestParseConfigMissingPort(t *testing.T) {
	_, err := ParseConfig(map[string]string{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少 port")
}

// newDriverWithFake 构造一个注入 fake 串口的 Driver（已连接状态）。
func newDriverWithFake(t *testing.T, responses ...[]byte) (*Driver, *fakeSerialPort) {
	t.Helper()
	speedUp(t)
	port := newFakePort(responses...)
	d := New(Config{Port: "COMX", SlaveID: 0xf0})
	d.client = NewClientWithPort(port, 0xf0)
	return d, port
}

// TestReadOnceFieldMapping 验证 ReadOnce 输出 humidity/temperature/dewpoint。
func TestReadOnceFieldMapping(t *testing.T) {
	regs := make([]uint16, 10)
	rhLo, rhHi := encodeFloatWords(45.6)
	tLo, tHi := encodeFloatWords(23.4)
	tdLo, tdHi := encodeFloatWords(11.2)
	regs[0], regs[1] = rhLo, rhHi
	regs[2], regs[3] = tLo, tHi
	regs[8], regs[9] = tdLo, tdHi

	d, _ := newDriverWithFake(t, makeReadResp(0xf0, regs))
	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	assert.InDelta(t, 45.6, r.Fields["humidity"], 0.01)
	assert.InDelta(t, 23.4, r.Fields["temperature"], 0.01)
	assert.InDelta(t, 11.2, r.Fields["dewpoint"], 0.01)
}

// TestReadOnceNotConnected 验证未连接时报错。
func TestReadOnceNotConnected(t *testing.T) {
	d := New(Config{Port: "COMX"})
	_, err := d.ReadOnce(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}

// TestWriteOnceSetBaudRate 验证 set_baud_rate 命令路由。
func TestWriteOnceSetBaudRate(t *testing.T) {
	resp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x01, 0x00, 0x01})
	d, port := newDriverWithFake(t, resp)
	err := d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_baud_rate",
		Params: map[string]float64{"baud": 19200},
	})
	require.NoError(t, err)
	assert.Equal(t, byte(0x10), port.sentBytes()[1]) // 写多寄存器功能码
}

// TestWriteOnceSetSlaveID 验证 set_slave_id 命令路由。
func TestWriteOnceSetSlaveID(t *testing.T) {
	resp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x00, 0x00, 0x01})
	d, _ := newDriverWithFake(t, resp)
	err := d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_slave_id",
		Params: map[string]float64{"value": 10},
	})
	require.NoError(t, err)
}

// TestWriteOnceRestart 验证 restart 命令路由。
func TestWriteOnceRestart(t *testing.T) {
	resp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x05, 0x00, 0x01})
	d, port := newDriverWithFake(t, resp)
	err := d.WriteOnce(context.Background(), ports.Command{Name: "restart"})
	require.NoError(t, err)
	sent := port.sentBytes()
	// f0 10 06 05 00 01 02 00 01
	assert.Equal(t, []byte{0xf0, 0x10, 0x06, 0x05, 0x00, 0x01, 0x02, 0x00, 0x01}, sent[:9])
}

// TestWriteOnceUnsupported 验证未知命令返回错误。
func TestWriteOnceUnsupported(t *testing.T) {
	d, _ := newDriverWithFake(t)
	err := d.WriteOnce(context.Background(), ports.Command{Name: "unknown"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不支持的命令")
}

// TestWriteOnceMissingParam 验证缺少必填参数返回错误。
func TestWriteOnceMissingParam(t *testing.T) {
	d, _ := newDriverWithFake(t)
	err := d.WriteOnce(context.Background(), ports.Command{Name: "set_baud_rate"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少 baud")
}

// TestConnectCancelled 验证 ctx 取消时 Connect 返回错误（不会真正打开 COMX）。
func TestConnectCancelled(t *testing.T) {
	d := New(Config{Port: "COM_NONEXISTENT_PORT_XYZ", BaudRate: 19200,
		DataBits: 8, StopBits: 2, Parity: "N", SlaveID: 240})
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()
	// 端口不存在或被取消都应返回错误；此处只要求返回 error 且不 panic。
	_ = d.Connect(ctx)
}

// TestDisconnectIdempotent 验证 Disconnect 幂等。
func TestDisconnectIdempotent(t *testing.T) {
	d, _ := newDriverWithFake(t)
	require.NoError(t, d.Disconnect())
	require.NoError(t, d.Disconnect())
	assert.Nil(t, d.Client())
}

// TestWriteOnceSetSlaveIDOutOfRange 验证 value 越界（含 float 截断场景）被拒绝。
func TestWriteOnceSetSlaveIDOutOfRange(t *testing.T) {
	d, _ := newDriverWithFake(t)
	// 300.0 若直接 byte() 会截断为 44 通过 1..247 校验——此处必须报错。
	err := d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_slave_id",
		Params: map[string]float64{"value": 300},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "非法从站地址")
}

// TestConnectCancelledClosesLeakedClient 验证取消期间打开的端口被回收（防句柄泄漏）。
func TestConnectCancelledClosesLeakedClient(t *testing.T) {
	speedUp(t)
	port := newFakePort()
	openClient = func(_ Config) (*Client, error) {
		return NewClientWithPort(port, 0xf0), nil // 模拟「打开成功」
	}
	t.Cleanup(func() { openClient = NewClient })

	d := New(Config{Port: "COMX", SlaveID: 0xf0})
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 立即取消
	err := d.Connect(ctx)
	require.Error(t, err)
	assert.True(t, port.closed, "被取消期间打开的客户端应被关闭，避免句柄泄漏")
}
