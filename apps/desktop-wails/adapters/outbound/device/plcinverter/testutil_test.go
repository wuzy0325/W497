package plcinverter

import (
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// 本文件包含测试共用工具：
//   - 帧读写助手（net.Pipe 单测用）
//   - fakePLC：简易 Modbus TCP PLC 模拟器（driver 单测用）

// readRequest 从连接读取一帧 Modbus 请求（MBAP 头 + PDU）。
func readRequest(conn net.Conn) (tid uint16, pdu []byte, err error) {
	hdr := make([]byte, mbapHeaderLen)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return 0, nil, err
	}
	tid = binary.BigEndian.Uint16(hdr[0:2])
	length := binary.BigEndian.Uint16(hdr[4:6])
	pdu = make([]byte, length-1)
	if _, err := io.ReadFull(conn, pdu); err != nil {
		return 0, nil, err
	}
	return tid, pdu, nil
}

// writeResponse 向连接写一帧 Modbus 响应。
func writeResponse(conn net.Conn, tid uint16, unitID byte, pdu []byte) error {
	resp := make([]byte, mbapHeaderLen+len(pdu))
	binary.BigEndian.PutUint16(resp[0:2], tid)
	binary.BigEndian.PutUint16(resp[2:4], 0)
	binary.BigEndian.PutUint16(resp[4:6], uint16(1+len(pdu)))
	resp[6] = unitID
	copy(resp[7:], pdu)
	_, err := conn.Write(resp)
	return err
}

// fakePLC 简易 Modbus TCP PLC 模拟器。
//
// 布局与 DefaultRegisterMap 一致（PDU 偏移 0..9）：
//   - 0：启停（写 1 启动 / 0 停止）
//   - 2：目标频率（写 0..5000）
//   - 3：故障复位（写 1 脉冲）
//   - 7：实际频率（读）
//   - 9：故障状态（读）
type fakePLC struct {
	ln net.Listener

	mu    sync.Mutex
	regs  [10]uint16
	conns map[net.Conn]struct{}
}

// newFakePLC 启动监听在 127.0.0.1 随机端口的 PLC 模拟器。
func newFakePLC(t *testing.T) *fakePLC {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	p := &fakePLC{ln: ln, conns: make(map[net.Conn]struct{})}
	go p.acceptLoop()
	t.Cleanup(func() { _ = ln.Close() })
	return p
}

// addr 返回 "host:port"。
func (p *fakePLC) addr() string { return p.ln.Addr().String() }

func (p *fakePLC) acceptLoop() {
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.handle(conn)
	}
}

func (p *fakePLC) handle(conn net.Conn) {
	p.mu.Lock()
	p.conns[conn] = struct{}{}
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.conns, conn)
		p.mu.Unlock()
		_ = conn.Close()
	}()
	for {
		tid, pdu, err := readRequest(conn)
		if err != nil {
			return
		}
		if !p.serve(conn, tid, pdu) {
			return
		}
	}
}

// dropAll 关闭所有活动连接，模拟 PLC 通信中断。
func (p *fakePLC) dropAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.conns {
		_ = c.Close()
	}
}

// waitConn 等待 acceptLoop 已接受至少一个连接（保证 dropAll 前连接已登记）。
func (p *fakePLC) waitConn(t *testing.T) {
	t.Helper()
	waitFor(t, time.Second, "PLC 接受连接", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return len(p.conns) > 0
	})
}

// serve 处理单条请求，返回 false 表示无法继续（异常）。
func (p *fakePLC) serve(conn net.Conn, tid uint16, pdu []byte) bool {
	if len(pdu) < 1 {
		return false
	}
	fc := pdu[0]
	switch fc {
	case fcReadHolding:
		if len(pdu) < 5 {
			return false
		}
		addr := binary.BigEndian.Uint16(pdu[1:3])
		count := binary.BigEndian.Uint16(pdu[3:5])
		regs := p.readBlock(addr, count)
		body := make([]byte, 2+len(regs)*2)
		body[0] = fcReadHolding
		body[1] = byte(len(regs) * 2)
		for i, v := range regs {
			binary.BigEndian.PutUint16(body[2+2*i:], v)
		}
		_ = writeResponse(conn, tid, 1, body)
		return true
	case fcWriteSingleReg:
		if len(pdu) < 5 {
			return false
		}
		addr := binary.BigEndian.Uint16(pdu[1:3])
		val := binary.BigEndian.Uint16(pdu[3:5])
		p.writeReg(addr, val)
		_ = writeResponse(conn, tid, 1, pdu)
		return true
	default:
		return false
	}
}

func (p *fakePLC) readBlock(addr, count uint16) []uint16 {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]uint16, count)
	for i := range out {
		a := int(addr) + i
		if a >= 0 && a < len(p.regs) {
			out[i] = p.regs[a]
		}
	}
	return out
}

func (p *fakePLC) writeReg(addr, val uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := int(addr)
	if a >= 0 && a < len(p.regs) {
		p.regs[a] = val
	}
}

// setStatus 直接设置全部寄存器（用于布置读点与写点）。
func (p *fakePLC) setStatus(regs []uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	copy(p.regs[:], regs)
}

// startStop 读回启停寄存器（偏移 0）。
func (p *fakePLC) startStop() uint16 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.regs[0]
}

// freqSetpoint 读回目标频率原始值（偏移 2）。
func (p *fakePLC) freqSetpoint() uint16 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.regs[2]
}

// resetReq 读回故障复位寄存器（偏移 3）。
func (p *fakePLC) resetReq() uint16 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.regs[3]
}

// allRegs 返回当前寄存器快照（用于验证只读轮询零写入）。
func (p *fakePLC) allRegs() [10]uint16 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.regs
}

// newTestDriver 构造指向 fakePLC 的驱动，使用默认寄存器映射。
// 模拟器响应固定 Unit ID=1，这里显式指定以匹配；默认 255 由配置测试覆盖。
func newTestDriver(t *testing.T, plc *fakePLC) *Driver {
	host, portStr, err := net.SplitHostPort(plc.addr())
	require.NoError(t, err)
	cfg, err := ParseConfig(map[string]string{"host": host, "port": portStr, "unitId": "1"})
	require.NoError(t, err)
	return New(cfg, nil)
}

// waitFor 轮询等待条件成立（用于异步写回断言）。
func waitFor(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", desc)
}
