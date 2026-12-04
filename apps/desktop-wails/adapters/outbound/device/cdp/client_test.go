// Package cdp 的 client_test.go 对串口客户端进行单元测试。
//
// 测试策略（参考 b140/controller_test.go 的 fake 思路）：
//   - 自定义 fakeSerialPort 实现 serialPort 接口（基于 bytes.Buffer + 手写 ResetInputBuffer）
//   - 预置响应字节序列，逐字节返回，模拟真实串口行为
//   - 覆盖：成功响应 / 错误码 / 超时 / 地址不匹配 / 指令不匹配 / 格式非法
//
// 注意：本测试不依赖真实串口硬件，全部通过注入 fake 完成。
package cdp

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSerialPort 模拟 CDP 串口行为。
//
// 设计：
//   - sendBuf  ：记录客户端写入的指令字节序列（用于断言）
//   - pending  ：预置的响应队列，每次 Write 后装载下一个响应到 respBuf
//   - respBuf  ：当前响应字节序列，逐字节返回给客户端读取
//   - closed   ：标记是否已关闭
//
// 行为时序：
//  1. 客户端 Write 指令 → fake 装载 pending 队首响应到 respBuf
//  2. 客户端 Read 逐字节消费 respBuf
//  3. 客户端下次 Write 前 ResetInputBuffer 清空 respBuf（模拟清空旧响应）
//
// 真实设备时序一致：客户端清空 buffer → 发指令 → 设备产生响应 → 客户端读取。
type fakeSerialPort struct {
	sendMu sync.Mutex
	sendBuf []byte // 客户端写入的所有数据

	pendingMu sync.Mutex
	pending   [][]byte // 预置响应队列

	respMu sync.Mutex
	respBuf *bytes.Buffer // 当前响应

	closed bool
}

// newFakePort 构造一个 fake 串口，预置一个或多个响应。
//
// 单次调用场景：newFakePort([]byte("1:F:MRMD:...\x00"))
// 多次调用场景：newFakePort(resp1, resp2, ...)
func newFakePort(responses ...[]byte) *fakeSerialPort {
	return &fakeSerialPort{
		respBuf: bytes.NewBuffer(nil),
		pending: append([][]byte(nil), responses...),
	}
}

// Write 实现 io.Writer；记录发送数据并装载下一个预置响应。
func (p *fakeSerialPort) Write(b []byte) (int, error) {
	if p.closed {
		return 0, errors.New("port closed")
	}
	p.sendMu.Lock()
	p.sendBuf = append(p.sendBuf, b...)
	p.sendMu.Unlock()

	// 装载下一个预置响应到 respBuf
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

// Read 实现 io.Reader；从当前 respBuf 逐字节返回。
//
// 当 buffer 为空时返回 (0, nil)，让客户端循环重试直到 ReadTimeout 触发。
func (p *fakeSerialPort) Read(b []byte) (int, error) {
	if p.closed {
		return 0, errors.New("port closed")
	}
	p.respMu.Lock()
	defer p.respMu.Unlock()
	if p.respBuf.Len() == 0 {
		time.Sleep(10 * time.Millisecond)
		return 0, nil
	}
	n, err := p.respBuf.Read(b[:1])
	if err == io.EOF {
		return 0, nil
	}
	return n, err
}

// ResetInputBuffer 实现 serialPort；清空当前 respBuf。
func (p *fakeSerialPort) ResetInputBuffer() error {
	p.respMu.Lock()
	defer p.respMu.Unlock()
	p.respBuf.Reset()
	return nil
}

// Close 实现 io.Closer。
func (p *fakeSerialPort) Close() error {
	p.closed = true
	return nil
}

// SetReadTimeout 实现 serialPort 接口的读取超时设置。
// 测试中为 no-op，真实串口由 go.bug.st/serial.Port 实现。
func (p *fakeSerialPort) SetReadTimeout(_ time.Duration) error {
	return nil
}

// sentBytes 返回客户端写入的累计字节序列快照。
func (p *fakeSerialPort) sentBytes() []byte {
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	return append([]byte(nil), p.sendBuf...)
}

// ============================================================================
// 测试用例
// ============================================================================

// TestClientReadMeasurementSuccess 验证 MRMD 成功响应解析。
//
// 预置响应：1:F:MRMD: 0.000005:KPA + 0x00
// 期望返回：(0.000005, "KPA", nil)
func TestClientReadMeasurementSuccess(t *testing.T) {
	resp := []byte("1:F:MRMD: 0.000005:KPA\x00")
	port := newFakePort(resp)
	c := NewClientWithPort(port, "001")

	val, unit, err := c.ReadMeasurement()
	require.NoError(t, err)
	assert.InDelta(t, 0.000005, val, 1e-9)
	assert.Equal(t, "KPA", unit)

	// 验证客户端下发了正确指令
	sent := port.sentBytes()
	assert.Equal(t, []byte("001:R:MRMD\x00"), sent)
}

// TestClientReadSoftwareVersion 验证 OVER 响应。
func TestClientReadSoftwareVersion(t *testing.T) {
	port := newFakePort([]byte("1:F:OVER:DPS-EX V00.00.00.27\x00"))
	c := NewClientWithPort(port, "001")

	ver, err := c.ReadSoftwareVersion()
	require.NoError(t, err)
	assert.Equal(t, "DPS-EX V00.00.00.27", ver)
}

// TestClientReadSensorType 验证 OSENS 响应。
func TestClientReadSensorType(t *testing.T) {
	port := newFakePort([]byte("1:F:OSENS:D\x00"))
	c := NewClientWithPort(port, "001")

	st, err := c.ReadSensorType()
	require.NoError(t, err)
	assert.Equal(t, "D", st)
}

// TestClientReadRange 验证 ORAN 响应。
func TestClientReadRange(t *testing.T) {
	port := newFakePort([]byte("1:F:ORAN:  -2.5000KPA:   2.5000KPA:D: 4\x00"))
	c := NewClientWithPort(port, "001")

	minVal, maxVal, sensType, acc, err := c.ReadRange()
	require.NoError(t, err)
	assert.Equal(t, "-2.5000KPA", minVal)
	assert.Equal(t, "2.5000KPA", maxVal)
	assert.Equal(t, "D", sensType)
	assert.Equal(t, "4", acc)
}

// TestClientZeroClear 验证清零命令。
func TestClientZeroClear(t *testing.T) {
	port := newFakePort([]byte("1:F:OZERO\x00"))
	c := NewClientWithPort(port, "001")

	err := c.ZeroClear()
	require.NoError(t, err)

	sent := port.sentBytes()
	assert.Equal(t, []byte("001:W:OZERO\x00"), sent)
}

// TestClientCancelZero 验证取消清零命令。
func TestClientCancelZero(t *testing.T) {
	port := newFakePort([]byte("1:F:MZERO\x00"))
	c := NewClientWithPort(port, "001")

	err := c.CancelZero()
	require.NoError(t, err)

	sent := port.sentBytes()
	assert.Equal(t, []byte("001:W:MZERO\x00"), sent)
}

// TestClientSetBaudRate 验证设置波特率命令。
func TestClientSetBaudRate(t *testing.T) {
	port := newFakePort([]byte("1:F:OBAUD\x00"))
	c := NewClientWithPort(port, "001")

	err := c.SetBaudRate(9600)
	require.NoError(t, err)

	sent := port.sentBytes()
	assert.Equal(t, []byte("001:W:OBAUD:9600\x00"), sent)
}

// TestClientSetBaudRateInvalid 验证非法波特率被拒绝。
func TestClientSetBaudRateInvalid(t *testing.T) {
	port := newFakePort()
	c := NewClientWithPort(port, "001")

	err := c.SetBaudRate(12345)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "非法的波特率")
}

// TestClientErrorKnownCode 验证设备返回错误码时回传 *CDPError。
func TestClientErrorKnownCode(t *testing.T) {
	port := newFakePort([]byte("1:E:OZERO:1030\x00"))
	c := NewClientWithPort(port, "001")

	err := c.ZeroClear()
	require.Error(t, err)

	var cdpErr *CDPError
	require.ErrorAs(t, err, &cdpErr)
	assert.Equal(t, "1030", cdpErr.Code)
	assert.Equal(t, "数据不在清零范围", cdpErr.Msg)
}

// TestClientAddressMismatch 验证地址不匹配返回错误。
func TestClientAddressMismatch(t *testing.T) {
	port := newFakePort([]byte("2:F:MRMD: 0.000005:KPA\x00"))
	c := NewClientWithPort(port, "001")

	_, _, err := c.ReadMeasurement()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "address mismatch")
}

// TestClientCommandMismatch 验证指令不匹配返回错误。
func TestClientCommandMismatch(t *testing.T) {
	// 期望 MRMD 但设备返回 OVER
	port := newFakePort([]byte("1:F:OVER:DPS-EX\x00"))
	c := NewClientWithPort(port, "001")

	_, _, err := c.ReadMeasurement()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "command mismatch")
}

// TestClientInvalidResponseFormat 验证响应少于 3 段时格式错误。
func TestClientInvalidResponseFormat(t *testing.T) {
	port := newFakePort([]byte("1:F\x00")) // 缺指令段
	c := NewClientWithPort(port, "001")

	_, _, err := c.ReadMeasurement()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid response format")
}

// TestClientTimeout 验证无 0x00 终止符时 ReadTimeout 超时返回错误。
//
// 通过缩短 ReadTimeout 加速测试（默认 2s 太慢）。
func TestClientTimeout(t *testing.T) {
	// 预置响应不含 0x00，fake.Read 会持续返回数据但客户端找不到终止符
	port := newFakePort([]byte("1:F:MRMD: 0.000005:KPA")) // 无 0x00
	c := NewClientWithPort(port, "001")

	// 临时缩短超时窗口
	original := ReadTimeout
	ReadTimeout = 200 * time.Millisecond
	defer func() { ReadTimeout = original }()

	start := time.Now()
	_, _, err := c.ReadMeasurement()
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "读取超时")
	assert.Less(t, elapsed, 1*time.Second, "应在缩短后的超时窗口内返回")
}

// TestClientNotConnected 验证未连接时调用方法返回错误。
func TestClientNotConnected(t *testing.T) {
	c := &Client{port: nil, address: "001"}

	_, _, err := c.ReadMeasurement()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}

// TestClientCloseNilSafe 验证 Close 在 port=nil 时不 panic。
func TestClientCloseNilSafe(t *testing.T) {
	c := &Client{port: nil, address: "001"}
	err := c.Close()
	assert.NoError(t, err)
}

// TestClientAddressDefault 验证空地址使用默认值。
func TestClientAddressDefault(t *testing.T) {
	port := newFakePort([]byte("1:F:MRMD: 0.000005:KPA\x00"))
	c := NewClientWithPort(port, "")

	assert.Equal(t, DefaultAddress, c.Address())

	_, _, err := c.ReadMeasurement()
	require.NoError(t, err)
}

// TestClientConcurrency 验证多 goroutine 并发调用 sendCommand 不会数据竞争。
//
// CDP 协议是请求-响应模式，并发调用通过 mu 锁串行化。
// 注意：fake 的 sendBuf 会被多次调用累积，无法精确断言单次内容；
// 本测试仅验证不 panic、不数据竞争。
func TestClientConcurrency(t *testing.T) {
	port := newFakePort(
		[]byte("1:F:MRMD: 0.000005:KPA\x00"),
		[]byte("1:F:MRMD: 0.000010:KPA\x00"),
	)
	c := NewClientWithPort(port, "001")

	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = c.ReadMeasurement()
		}()
	}
	wg.Wait()
}
