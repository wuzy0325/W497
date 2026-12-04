package plcinverter

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Modbus TCP 功能码。
const (
	fcReadHolding    = 0x03 // 读保持寄存器
	fcWriteSingleReg = 0x06 // 写单个保持寄存器
)

// mbapHeaderLen Modbus TCP 报文头长度（事务号2+协议2+长度2+单元号1）。
const mbapHeaderLen = 7

// transport 网络连接的最小契约，便于注入 fake 实现做单测。
type transport interface {
	Read(b []byte) (n int, err error)
	Write(b []byte) (n int, err error)
	SetDeadline(t time.Time) error
	Close() error
}

// dialFunc 建立底层 TCP 连接。
type dialFunc func(ctx context.Context) (transport, error)

// ModbusError Modbus 异常响应错误。
type ModbusError struct {
	ExceptionCode byte // 异常码 1..11
}

// Error 返回异常码及中文说明。
func (e *ModbusError) Error() string {
	return fmt.Sprintf("modbus: 异常码 %d (%s)", e.ExceptionCode, exceptionName(e.ExceptionCode))
}

// exceptionName 返回异常码说明。
func exceptionName(code byte) string {
	switch code {
	case 1:
		return "非法功能码"
	case 2:
		return "非法数据地址"
	case 3:
		return "非法数据值"
	case 4:
		return "从站设备故障"
	case 5:
		return "确认"
	case 6:
		return "从站忙"
	case 7:
		return "否决"
	case 8:
		return "存储奇偶校验错"
	case 10:
		return "网关路径不可用"
	case 11:
		return "网关目标无响应"
	default:
		return "未知"
	}
}

// modbusClient 最小 Modbus TCP 客户端。
//
// 并发安全：所有方法共享同一连接，通过 mu 串行化请求。
// 事务号自增并在响应中校验，防止错帧。
type modbusClient struct {
	mu       sync.Mutex
	conn     transport
	unitID    byte
	timeout   time.Duration
	logFrames bool
	logger    ports.ILogger
	dialer    dialFunc
	tid       uint16
}

// newClient 构造客户端（未连接）。
func newClient(cfg Config, dial dialFunc, logger ports.ILogger) *modbusClient {
	return &modbusClient{
		unitID:    cfg.UnitID,
		timeout:   cfg.Timeout,
		logFrames: cfg.LogFrames,
		logger:    logger,
		dialer:    dial,
	}
}

// dial 建立连接；已连接时幂等返回。
func (c *modbusClient) dial(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		return nil
	}
	conn, err := c.dialer(ctx)
	if err != nil {
		return err
	}
	c.conn = conn
	return nil
}

// connected 是否持有可用连接。
func (c *modbusClient) connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

// close 关闭连接并置空，使下一次操作自动重连。
func (c *modbusClient) close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

// readHoldingRegs 读连续保持寄存器（功能码 0x03）。
func (c *modbusClient) readHoldingRegs(addr, count uint16) ([]uint16, error) {
	if count == 0 {
		return nil, errors.New("modbus: 读取寄存器数量不能为 0")
	}
	pdu := make([]byte, 5)
	pdu[0] = fcReadHolding
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	binary.BigEndian.PutUint16(pdu[3:5], count)

	resp, err := c.transact(pdu)
	if err != nil {
		return nil, err
	}
	if len(resp) < 2 {
		return nil, errors.New("modbus: 读响应过短")
	}
	byteCount := int(resp[1])
	if byteCount != int(count)*2 || len(resp) < 2+byteCount {
		return nil, errors.New("modbus: 读响应长度不符")
	}
	regs := make([]uint16, count)
	for i := range regs {
		regs[i] = binary.BigEndian.Uint16(resp[2+2*i:])
	}
	return regs, nil
}

// writeSingleReg 写单个保持寄存器（功能码 0x06），校验回显。
func (c *modbusClient) writeSingleReg(addr, value uint16) error {
	pdu := make([]byte, 5)
	pdu[0] = fcWriteSingleReg
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	binary.BigEndian.PutUint16(pdu[3:5], value)

	resp, err := c.transact(pdu)
	if err != nil {
		return err
	}
	if len(resp) != 5 || resp[0] != fcWriteSingleReg {
		return errors.New("modbus: 写寄存器响应不符")
	}
	if ra, rv := binary.BigEndian.Uint16(resp[1:3]), binary.BigEndian.Uint16(resp[3:5]); ra != addr || rv != value {
		return errors.New("modbus: 写寄存器回显不一致")
	}
	return nil
}

// transact 发送请求并等待响应，完成 MBAP 组帧、事务号校验与异常识别。
//
// 出错时通过 failConn 关闭连接并置空，保证下一次操作会重新建立连接
// （网络断开/超时后不能复用一个半死连接）。
func (c *modbusClient) transact(pdu []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil, errors.New("modbus: 未连接")
	}

	c.tid++
	tid := c.tid

	req := make([]byte, mbapHeaderLen+len(pdu))
	binary.BigEndian.PutUint16(req[0:2], tid)
	binary.BigEndian.PutUint16(req[2:4], 0) // 协议标识=0
	binary.BigEndian.PutUint16(req[4:6], uint16(1+len(pdu)))
	req[6] = c.unitID
	copy(req[7:], pdu)

	if err := c.conn.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		return nil, c.failConn(fmt.Errorf("modbus: 设置超时失败: %w", err))
	}
	if c.logFrames && c.logger != nil {
		c.logger.Info("modbus tx", ports.F("frame", hex.EncodeToString(req)))
	}
	if _, err := c.conn.Write(req); err != nil {
		return nil, c.failConn(fmt.Errorf("modbus: 发送失败: %w", err))
	}

	hdr := make([]byte, mbapHeaderLen)
	if _, err := io.ReadFull(c.conn, hdr); err != nil {
		return nil, c.failConn(fmt.Errorf("modbus: 读响应头失败: %w", err))
	}
	respTid := binary.BigEndian.Uint16(hdr[0:2])
	protoID := binary.BigEndian.Uint16(hdr[2:4])
	length := binary.BigEndian.Uint16(hdr[4:6])
	respUnit := hdr[6]

	if respTid != tid {
		return nil, c.failConn(fmt.Errorf("modbus: 事务号不匹配 (req=%d resp=%d)", tid, respTid))
	}
	if protoID != 0 {
		return nil, c.failConn(fmt.Errorf("modbus: 协议标识异常 %d", protoID))
	}
	if respUnit != c.unitID {
		return nil, c.failConn(fmt.Errorf("modbus: 单元号不匹配 (req=%d resp=%d)", c.unitID, respUnit))
	}
	if length < 2 || length > 254 {
		return nil, c.failConn(fmt.Errorf("modbus: 非法长度 %d", length))
	}

	resp := make([]byte, length-1)
	if _, err := io.ReadFull(c.conn, resp); err != nil {
		return nil, c.failConn(fmt.Errorf("modbus: 读响应体失败: %w", err))
	}
	if c.logFrames && c.logger != nil {
		c.logger.Info("modbus rx", ports.F("frame", hex.EncodeToString(append(hdr, resp...))))
	}
	if resp[0]&0x80 != 0 {
		if len(resp) < 2 {
			return nil, c.failConn(errors.New("modbus: 异常响应过短"))
		}
		return nil, &ModbusError{ExceptionCode: resp[1]}
	}
	return resp, nil
}

// failConn 关闭连接并置空（调用方需已持有 mu）。
func (c *modbusClient) failConn(err error) error {
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	return err
}