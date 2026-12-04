package plcinverter

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPipeClient 建立基于 net.Pipe 的客户端，server 在独立 goroutine 处理。
func newPipeClient(t *testing.T, timeout time.Duration, server func(conn net.Conn)) *modbusClient {
	clientConn, serverConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		server(serverConn)
		_ = serverConn.Close()
	}()
	t.Cleanup(func() { <-done })

	dial := func(ctx context.Context) (transport, error) { return clientConn, nil }
	c := newClient(Config{UnitID: 1, Timeout: timeout}, dial, nil)
	require.NoError(t, c.dial(context.Background()))
	return c
}

func TestReadHoldingRegs(t *testing.T) {
	c := newPipeClient(t, 2*time.Second, func(conn net.Conn) {
		tid, pdu, err := readRequest(conn)
		require.NoError(t, err)
		require.Len(t, pdu, 5)
		assert.Equal(t, byte(fcReadHolding), pdu[0])
		assert.Equal(t, uint16(100), binary.BigEndian.Uint16(pdu[1:3]))
		assert.Equal(t, uint16(8), binary.BigEndian.Uint16(pdu[3:5]))

		body := []byte{fcReadHolding, 16,
			0x09, 0xC4, 0x00, 0x7B, 0x01, 0xF4, 0x00, 0x64,
			0x00, 0x03, 0x00, 0x00, 0x00, 0x07, 0x00, 0x01}
		require.NoError(t, writeResponse(conn, tid, 1, body))
	})

	regs, err := c.readHoldingRegs(100, 8)
	require.NoError(t, err)
	assert.Equal(t, []uint16{0x09C4, 0x007B, 0x01F4, 0x0064, 0x0003, 0x0000, 0x0007, 0x0001}, regs)
}

func TestWriteSingleRegEcho(t *testing.T) {
	c := newPipeClient(t, 2*time.Second, func(conn net.Conn) {
		tid, pdu, err := readRequest(conn)
		require.NoError(t, err)
		require.Len(t, pdu, 5)
		assert.Equal(t, byte(fcWriteSingleReg), pdu[0])
		assert.Equal(t, uint16(1), binary.BigEndian.Uint16(pdu[1:3]))
		assert.Equal(t, uint16(2500), binary.BigEndian.Uint16(pdu[3:5]))
		require.NoError(t, writeResponse(conn, tid, 1, pdu))
	})

	require.NoError(t, c.writeSingleReg(1, 2500))
}

func TestWriteSingleRegEchoMismatch(t *testing.T) {
	c := newPipeClient(t, 2*time.Second, func(conn net.Conn) {
		tid, pdu, err := readRequest(conn)
		require.NoError(t, err)
		// 回显值故意不一致
		bad := append([]byte(nil), pdu...)
		binary.BigEndian.PutUint16(bad[3:5], 999)
		require.NoError(t, writeResponse(conn, tid, 1, bad))
	})

	err := c.writeSingleReg(1, 2500)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "回显不一致")
}

func TestErrorResponse(t *testing.T) {
	c := newPipeClient(t, 2*time.Second, func(conn net.Conn) {
		tid, _, err := readRequest(conn)
		require.NoError(t, err)
		require.NoError(t, writeResponse(conn, tid, 1, []byte{fcReadHolding | 0x80, 2}))
	})

	_, err := c.readHoldingRegs(100, 8)
	require.Error(t, err)
	var me *ModbusError
	require.ErrorAs(t, err, &me)
	assert.Equal(t, byte(2), me.ExceptionCode)
}

func TestTransactionIDMismatch(t *testing.T) {
	c := newPipeClient(t, 2*time.Second, func(conn net.Conn) {
		tid, _, err := readRequest(conn)
		require.NoError(t, err)
		// 只回 7 字节头且事务号错误：客户端从头部即能判出失配并关闭连接
		hdr := make([]byte, mbapHeaderLen)
		binary.BigEndian.PutUint16(hdr[0:2], tid+99)
		binary.BigEndian.PutUint16(hdr[2:4], 0)
		binary.BigEndian.PutUint16(hdr[4:6], 2)
		hdr[6] = 1
		_, err = conn.Write(hdr)
		require.NoError(t, err)
	})

	_, err := c.readHoldingRegs(100, 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "事务号不匹配")
}

func TestReadTimeout(t *testing.T) {
	// 服务端只读请求不响应，客户端应在超时后报错
	c := newPipeClient(t, 100*time.Millisecond, func(conn net.Conn) {
		_, _, err := readRequest(conn)
		require.NoError(t, err)
		// 不响应，直接返回
	})

	_, err := c.readHoldingRegs(100, 1)
	require.Error(t, err)
}

func TestNotConnected(t *testing.T) {
	dial := func(ctx context.Context) (transport, error) { return nil, context.Canceled }
	c := newClient(Config{UnitID: 1, Timeout: time.Second}, dial, nil)
	_, err := c.readHoldingRegs(100, 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未连接")
}