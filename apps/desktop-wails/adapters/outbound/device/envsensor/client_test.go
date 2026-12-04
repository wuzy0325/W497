// Package envsensor 的 client_test.go 对串口客户端进行单元测试。
//
// 测试策略（对齐 cdp/client_test.go）：
//   - 自定义 fakeSerialPort 实现 serialPort 接口
//   - 预置响应字节序列，Write 后一次性装载，Read 分块返回
//   - 通过缩短 frameGap / ReadTimeout 加速测试
//
// 不依赖真实串口硬件，全部通过注入 fake 完成。
package envsensor

import (
	"bytes"
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSerialPort 模拟 Modbus RTU 串口行为。
type fakeSerialPort struct {
	sendMu  sync.Mutex
	sendBuf []byte

	pendingMu sync.Mutex
	pending   [][]byte

	respMu  sync.Mutex
	respBuf *bytes.Buffer

	closed bool
}

func newFakePort(responses ...[]byte) *fakeSerialPort {
	return &fakeSerialPort{
		respBuf: bytes.NewBuffer(nil),
		pending: append([][]byte(nil), responses...),
	}
}

func (p *fakeSerialPort) Write(b []byte) (int, error) {
	if p.closed {
		return 0, errors.New("port closed")
	}
	p.sendMu.Lock()
	p.sendBuf = append(p.sendBuf, b...)
	p.sendMu.Unlock()

	p.pendingMu.Lock()
	if len(p.pending) > 0 {
		next := p.pending[0]
		p.pending = p.pending[1:]
		p.respMu.Lock()
		p.respBuf.Reset()
		p.respBuf.Write(next)
		p.respMu.Unlock()
	}
	p.pendingMu.Unlock()
	return len(b), nil
}

// Read 一次性返回当前 respBuf 全部内容；为空时短暂 sleep 后返回 0（模拟静默）。
func (p *fakeSerialPort) Read(b []byte) (int, error) {
	if p.closed {
		return 0, errors.New("port closed")
	}
	p.respMu.Lock()
	defer p.respMu.Unlock()
	if p.respBuf.Len() == 0 {
		time.Sleep(2 * time.Millisecond)
		return 0, nil
	}
	return p.respBuf.Read(b)
}

func (p *fakeSerialPort) ResetInputBuffer() error {
	p.respMu.Lock()
	defer p.respMu.Unlock()
	p.respBuf.Reset()
	return nil
}

func (p *fakeSerialPort) Close() error {
	p.closed = true
	return nil
}

func (p *fakeSerialPort) SetReadTimeout(_ time.Duration) error { return nil }

func (p *fakeSerialPort) sentBytes() []byte {
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	return append([]byte(nil), p.sendBuf...)
}

// encodeFloatWords 将 float32 编码为 Modbus「低字在前」的两个寄存器值。
func encodeFloatWords(f float64) (low, high uint16) {
	bits := math.Float32bits(float32(f))
	return uint16(bits & 0xFFFF), uint16(bits >> 16)
}

// makeReadResp 构造合法「读保持寄存器」响应帧（含正确 CRC）。
func makeReadResp(slave byte, values []uint16) []byte {
	byteCount := byte(len(values) * 2)
	body := []byte{slave, FuncReadHolding, byteCount}
	for _, v := range values {
		body = append(body, byte(v>>8), byte(v&0xFF))
	}
	return appendCRC(body)
}

// speedUp 缩短超时窗口，测试结束后恢复。
func speedUp(t *testing.T) {
	t.Helper()
	origGap, origTO := frameGap, ReadTimeout
	frameGap = 10 * time.Millisecond
	ReadTimeout = 300 * time.Millisecond
	t.Cleanup(func() { frameGap = origGap; ReadTimeout = origTO })
}

// TestReadMeasurement 验证一次读取湿度/温度/露点。
func TestReadMeasurement(t *testing.T) {
	speedUp(t)
	// 构造 10 个寄存器：0x0000..0x0009
	regs := make([]uint16, 10)
	rhLo, rhHi := encodeFloatWords(45.6)
	tLo, tHi := encodeFloatWords(23.4)
	tdLo, tdHi := encodeFloatWords(11.2)
	regs[0], regs[1] = rhLo, rhHi   // 0x0000 RH
	regs[2], regs[3] = tLo, tHi     // 0x0002 Temp
	regs[8], regs[9] = tdLo, tdHi   // 0x0008 Dewpoint

	port := newFakePort(makeReadResp(0xf0, regs))
	c := NewClientWithPort(port, 0xf0)

	m, err := c.ReadMeasurement()
	require.NoError(t, err)
	assert.InDelta(t, 45.6, m.Humidity, 0.01)
	assert.InDelta(t, 23.4, m.Temperature, 0.01)
	assert.InDelta(t, 11.2, m.Dewpoint, 0.01)

	// 验证下发的是「读 0x0000 起 10 个寄存器」请求
	sent := port.sentBytes()
	assert.Equal(t, []byte{0xf0, 0x03, 0x00, 0x00, 0x00, 0x0a}, sent[:6])
}

// TestReadMeasurementRealFrame 用真实 4 寄存器帧（RH+温度）验证解码。
//
// 真实抓取：f0 03 08 5f 91 41 43 5a fc 41 de 7f a3
// 注：ReadMeasurement 读 10 寄存器，这里直接测 client 对真实字节的解析，
// 通过让 fake 返回 4 寄存器帧、再单独校验 RH/温度（露点位缺省为 0 会触发越界，
// 故此用例改用底层 readFloats 路径断言）。
func TestReadMeasurementRealFrame(t *testing.T) {
	speedUp(t)
	resp := []byte{0xf0, 0x03, 0x08, 0x5f, 0x91, 0x41, 0x43, 0x5a, 0xfc, 0x41, 0xde, 0x7f, 0xa3}
	port := newFakePort(resp)
	c := NewClientWithPort(port, 0xf0)

	data, err := c.readFloats(0x0000, 4)
	require.NoError(t, err)
	rh, err := floatAt(data, 0x0000, AddrRH)
	require.NoError(t, err)
	assert.InDelta(t, 12.21, rh, 0.05)
	temp, err := floatAt(data, 0x0000, AddrTemperature)
	require.NoError(t, err)
	assert.InDelta(t, 27.79, temp, 0.05)
}

// TestReadErrorStatus 用真实错误状态帧验证。
func TestReadErrorStatus(t *testing.T) {
	speedUp(t)
	resp := []byte{0xf0, 0x03, 0x0a, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x6b, 0x56}
	port := newFakePort(resp)
	c := NewClientWithPort(port, 0xf0)

	ok, err := c.ReadErrorStatus()
	require.NoError(t, err)
	assert.True(t, ok) // 1 = 无错误
}

// TestSelfTest 用真实测试寄存器帧验证解码自检。
func TestSelfTest(t *testing.T) {
	speedUp(t)
	resp := []byte{0xf0, 0x03, 0x06, 0xcf, 0xc7, 0xe6, 0x66, 0xc2, 0xf6, 0x8a, 0xbe}
	port := newFakePort(resp)
	c := NewClientWithPort(port, 0xf0)

	ti, tf, err := c.SelfTest()
	require.NoError(t, err)
	assert.Equal(t, int16(-12345), ti)
	assert.InDelta(t, -123.45, tf, 0.01)
}

// TestSetBaudRate 验证设置波特率的写命令与响应。
func TestSetBaudRate(t *testing.T) {
	speedUp(t)
	resp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x01, 0x00, 0x01})
	port := newFakePort(resp)
	c := NewClientWithPort(port, 0xf0)

	require.NoError(t, c.SetBaudRate(19200))
	sent := port.sentBytes()
	// f0 10 06 01 00 01 02 00 06 (波特率码 6=19200)
	assert.Equal(t, []byte{0xf0, 0x10, 0x06, 0x01, 0x00, 0x01, 0x02, 0x00, 0x06}, sent[:9])
}

// TestSetBaudRateInvalid 验证非法波特率被拒绝（不发帧）。
func TestSetBaudRateInvalid(t *testing.T) {
	speedUp(t)
	port := newFakePort()
	c := NewClientWithPort(port, 0xf0)
	err := c.SetBaudRate(115200)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不支持的波特率")
	assert.Empty(t, port.sentBytes())
}

// TestSetSlaveAddress 验证修改从站地址写命令。
func TestSetSlaveAddress(t *testing.T) {
	speedUp(t)
	resp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x00, 0x00, 0x01})
	port := newFakePort(resp)
	c := NewClientWithPort(port, 0xf0)

	require.NoError(t, c.SetSlaveAddress(10))
	sent := port.sentBytes()
	// f0 10 06 00 00 01 02 00 0a
	assert.Equal(t, []byte{0xf0, 0x10, 0x06, 0x00, 0x00, 0x01, 0x02, 0x00, 0x0a}, sent[:9])
}

// TestSetSlaveAddressInvalid 验证越界地址被拒绝。
func TestSetSlaveAddressInvalid(t *testing.T) {
	speedUp(t)
	port := newFakePort()
	c := NewClientWithPort(port, 0xf0)
	require.Error(t, c.SetSlaveAddress(0))
	require.Error(t, c.SetSlaveAddress(248))
}

// TestTimeoutNoResponse 验证无响应时超时返回错误。
func TestTimeoutNoResponse(t *testing.T) {
	speedUp(t)
	port := newFakePort() // 无预置响应
	c := NewClientWithPort(port, 0xf0)

	start := time.Now()
	_, err := c.ReadMeasurement()
	elapsed := time.Since(start)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "超时")
	assert.Less(t, elapsed, 1*time.Second)
}

// TestClientNotConnected 验证 port=nil 时返回未连接错误。
func TestClientNotConnected(t *testing.T) {
	c := &Client{port: nil, slave: 0xf0}
	_, err := c.ReadMeasurement()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}

// TestClientCloseNilSafe 验证 Close 在 port=nil 时不 panic。
func TestClientCloseNilSafe(t *testing.T) {
	c := &Client{port: nil, slave: 0xf0}
	assert.NoError(t, c.Close())
}

// TestDeviceException 验证设备异常响应被解析为 ModbusError。
func TestDeviceException(t *testing.T) {
	speedUp(t)
	resp := appendCRC([]byte{0xf0, 0x83, 0x02}) // 非法地址异常
	port := newFakePort(resp)
	c := NewClientWithPort(port, 0xf0)

	_, err := c.ReadMeasurement()
	require.Error(t, err)
	var me *ModbusError
	require.ErrorAs(t, err, &me)
	assert.Equal(t, byte(2), me.Code)
}

// TestSetSlaveAddressAppliesAfterRestart 验证「改地址→重启」后 Client 切换到新地址。
//
// 设备重启前仍监听旧地址，故 SetSlaveAddress 与 Restart 命令均以旧地址(0xf0)为目标；
// Restart 成功后 Client 内部 slave 才切到新地址(10)。
func TestSetSlaveAddressAppliesAfterRestart(t *testing.T) {
	speedUp(t)
	setResp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x00, 0x00, 0x01})
	rstResp := appendCRC([]byte{0xf0, 0x10, 0x06, 0x05, 0x00, 0x01})
	port := newFakePort(setResp, rstResp)
	c := NewClientWithPort(port, 0xf0)

	require.NoError(t, c.SetSlaveAddress(10))
	assert.Equal(t, byte(0xf0), c.SlaveID(), "重启前仍应使用旧地址")
	require.NoError(t, c.Restart())
	assert.Equal(t, byte(10), c.SlaveID(), "重启成功后应切换到新地址")
}
