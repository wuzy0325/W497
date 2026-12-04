// Package envsensor 的 client.go 实现 HMP60/HMP110 温湿度探头的串口客户端。
//
// 与 protocol.go（纯函数）解耦：本文件负责串口 IO 与超时控制。
//
// 设计要点（对齐 cdp/client.go）：
//   - serialPort 抽象最小契约，便于注入 fake 实现做单测
//   - transceive 内部加 mu 锁，保证单设备串口访问串行
//   - ReadTimeout 控制单帧响应等待；按「静默间隔」(frame gap) 判定一帧结束
//   - 对外方法覆盖读测量值 / 读错误状态 / 改地址 / 改波特率 / 重启
package envsensor

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"go.bug.st/serial"
)

// ReadTimeout 等待一帧完整响应的最长时间。
//
// 用 var 而非 const 便于测试临时缩短窗口，加速超时路径测试。
// 生产代码不应在运行时修改。
var ReadTimeout = 1500 * time.Millisecond

// frameGap 帧结束判定：在收到首字节后，若持续该时长无新字节，视为一帧结束。
//
// Modbus RTU 规定帧间至少 3.5 字符静默；此处取略宽的固定值以兼容 USB 转串口抖动。
var frameGap = 30 * time.Millisecond

// serialPort 串口连接的最小契约。
//
// 抽象 go.bug.st/serial.Port 的子集，便于测试注入 fake 实现。
// 实际运行时由 go.bug.st/serial.Open 返回的 serial.Port 满足本接口。
type serialPort interface {
	io.ReadWriter
	// ResetInputBuffer 清空接收缓冲区，避免历史脏数据干扰当前响应
	ResetInputBuffer() error
	// Close 释放串口资源
	Close() error
	// SetReadTimeout 设置串口单次读取的最大等待时间
	SetReadTimeout(t time.Duration) error
}

// Client HMP60/HMP110 温湿度探头客户端。
//
// 每个实例管理一个串口连接，所有公开方法均为并发安全。
//
// 锁分工：
//   - mu      ：保护串口收发串行化（发送+读取整帧期间持有）。
//   - addrMu  ：保护 slave / pendingSlave 的并发读写（不持有 mu，避免死锁）。
type Client struct {
	port  serialPort
	slave byte
	mu    sync.Mutex  // 保护串口收发串行化
	addrMu sync.Mutex // 保护 slave / pendingSlave
	// pendingSlave 待生效的新从站地址。
	// 设备改地址后需 Restart 才生效，故先记下，待 Restart 成功再切换。
	pendingSlave byte
}

// currentSlave 在 addrMu 保护下返回当前从站地址。
func (c *Client) currentSlave() byte {
	c.addrMu.Lock()
	defer c.addrMu.Unlock()
	return c.slave
}

// toSerialParity 将字符校验位映射为 go.bug.st/serial 常量。
func toSerialParity(p string) serial.Parity {
	switch p {
	case "E", "e":
		return serial.EvenParity
	case "O", "o":
		return serial.OddParity
	default:
		return serial.NoParity
	}
}

// toSerialStopBits 将停止位数映射为 go.bug.st/serial 常量。
func toSerialStopBits(sb int) serial.StopBits {
	switch sb {
	case 2:
		return serial.TwoStopBits
	default:
		return serial.OneStopBit
	}
}

// NewClient 打开串口并创建客户端。
//
// 失败时返回错误，不返回部分初始化的 Client。
func NewClient(cfg Config) (*Client, error) {
	mode := &serial.Mode{
		BaudRate: cfg.BaudRate,
		DataBits: cfg.DataBits,
		Parity:   toSerialParity(cfg.Parity),
		StopBits: toSerialStopBits(cfg.StopBits),
	}
	port, err := serial.Open(cfg.Port, mode)
	if err != nil {
		return nil, fmt.Errorf("envsensor: 打开串口 %s 失败: %w", cfg.Port, err)
	}
	// 单次读取超时设小值，便于循环及时检查整帧超时与帧间静默。
	_ = port.SetReadTimeout(frameGap)
	return &Client{port: port, slave: cfg.SlaveID}, nil
}

// NewClientWithPort 通过注入 serialPort 构造 Client，主要用于测试。
func NewClientWithPort(port serialPort, slave byte) *Client {
	if slave == 0 {
		slave = DefaultSlaveID
	}
	return &Client{port: port, slave: slave}
}

// SlaveID 返回当前从站地址（用于上层显示与诊断）。
func (c *Client) SlaveID() byte { return c.currentSlave() }

// Close 关闭串口连接。重复 Close 安全。
func (c *Client) Close() error {
	if c.port != nil {
		return c.port.Close()
	}
	return nil
}

// transceive 发送一帧请求并读取一帧响应。
//
// 流程：加锁 → 清空接收缓冲 → 写入请求 → 逐字节读取直到帧间静默或整帧超时。
// 通过「首字节到达后 frameGap 内无新字节」判定一帧结束（Modbus RTU 无终止符）。
func (c *Client) transceive(req []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.port == nil {
		return nil, errors.New("envsensor: 未连接")
	}
	if err := c.port.ResetInputBuffer(); err != nil {
		return nil, fmt.Errorf("envsensor: 清空接收缓冲失败: %w", err)
	}
	if _, err := c.port.Write(req); err != nil {
		return nil, fmt.Errorf("envsensor: 串口写入失败: %w", err)
	}

	resp := make([]byte, 0, 256)
	tmp := make([]byte, 64)
	start := time.Now()
	lastByte := time.Time{}

	for {
		if time.Since(start) > ReadTimeout {
			if len(resp) == 0 {
				return nil, errors.New("envsensor: 读取超时，无响应")
			}
			// 已收到部分数据但迟迟不结束，返回现有内容交由上层校验。
			return resp, nil
		}
		n, err := c.port.Read(tmp)
		if err != nil {
			return nil, fmt.Errorf("envsensor: 串口读取失败: %w", err)
		}
		if n > 0 {
			resp = append(resp, tmp[:n]...)
			lastByte = time.Now()
			continue
		}
		// 本次未读到数据：若已收到过字节且静默超过 frameGap，判定整帧结束。
		if !lastByte.IsZero() && time.Since(lastByte) >= frameGap {
			return resp, nil
		}
	}
}

// readFloats 读取从 start 起 count 个寄存器，返回数据字节段供 floatAt 解析。
func (c *Client) readFloats(start, count uint16) ([]byte, error) {
	req := buildReadHolding(c.currentSlave(), start, count)
	resp, err := c.transceive(req)
	if err != nil {
		return nil, err
	}
	return parseReadHolding(resp, c.currentSlave())
}

// Measurement 一帧温湿度读数。
type Measurement struct {
	Humidity    float64 // 相对湿度 %RH
	Temperature float64 // 温度 °C
	Dewpoint    float64 // 露点温度 °C
}

// ReadMeasurement 一次性读取湿度/温度/露点。
//
// 读取寄存器地址 0x0000..0x0009（共 10 个寄存器）覆盖 RH(0-1)/温度(2-3)/露点(8-9)，
// 单次事务完成，减少总线往返。
func (c *Client) ReadMeasurement() (Measurement, error) {
	const count = 10 // 0x0000..0x0009
	data, err := c.readFloats(0x0000, count)
	if err != nil {
		return Measurement{}, err
	}
	rh, err := floatAt(data, 0x0000, AddrRH)
	if err != nil {
		return Measurement{}, err
	}
	t, err := floatAt(data, 0x0000, AddrTemperature)
	if err != nil {
		return Measurement{}, err
	}
	td, err := floatAt(data, 0x0000, AddrDewpoint)
	if err != nil {
		return Measurement{}, err
	}
	return Measurement{Humidity: rh, Temperature: t, Dewpoint: td}, nil
}

// ReadErrorStatus 读取错误状态寄存器（0x0200）。
//
// 返回值：true 表示无错误（寄存器值 1），false 表示存在错误（寄存器值 0）。
func (c *Client) ReadErrorStatus() (bool, error) {
	data, err := c.readFloats(AddrErrorStatus, 1)
	if err != nil {
		return false, err
	}
	v, err := int16At(data, AddrErrorStatus, AddrErrorStatus)
	if err != nil {
		return false, err
	}
	return v == 1, nil
}

// SelfTest 读取内置测试寄存器验证 Modbus 实现正确性。
//
// 期望：整型 = -12345，浮点 ≈ -123.45（附录 A.4.4）。
func (c *Client) SelfTest() (int16, float64, error) {
	data, err := c.readFloats(AddrTestInt, 3) // 0x1F00(int) + 0x1F01..0x1F02(float)
	if err != nil {
		return 0, 0, err
	}
	ti, err := int16At(data, AddrTestInt, AddrTestInt)
	if err != nil {
		return 0, 0, err
	}
	tf, err := floatAt(data, AddrTestInt, AddrTestFloat)
	if err != nil {
		return 0, 0, err
	}
	return ti, tf, nil
}

// SetSlaveAddress 修改探头 Modbus 从站地址（寄存器 0x0600，范围 1..247）。
//
// 变更在设备重启后生效（见 Restart）：写命令以「当前地址」为目标，
// 仅记录待生效地址，待 Restart 成功后再切换到新地址。
func (c *Client) SetSlaveAddress(addr byte) error {
	if addr < 1 || addr > 247 {
		return fmt.Errorf("envsensor: 非法从站地址 %d（应为 1..247）", addr)
	}
	// 写命令与解析均以「当前地址」为目标：设备重启前仍监听原地址。
	req := buildWriteMultiple(c.currentSlave(), AddrModbusAddress, []uint16{uint16(addr)})
	resp, err := c.transceive(req)
	if err != nil {
		return err
	}
	if err := parseWriteMultiple(resp, c.currentSlave()); err != nil {
		return err
	}
	// 记录新地址，待 Restart 成功后生效。
	c.addrMu.Lock()
	c.pendingSlave = addr
	c.addrMu.Unlock()
	return nil
}

// SetBaudRate 修改探头波特率（寄存器 0x0601）。
//
// 允许值：9600 / 19200 / 38400 / 57600。变更在设备重启后生效。
func (c *Client) SetBaudRate(baud int) error {
	code, ok := BitRateCode(baud)
	if !ok {
		return fmt.Errorf("envsensor: 不支持的波特率 %d（允许 9600/19200/38400/57600）", baud)
	}
	req := buildWriteMultiple(c.currentSlave(), AddrBitRate, []uint16{code})
	resp, err := c.transceive(req)
	if err != nil {
		return err
	}
	return parseWriteMultiple(resp, c.currentSlave())
}

// Restart 触发设备重启（寄存器 0x0605 写 1），使通信设置变更生效。
//
// 重启命令以「当前地址」为目标（新地址尚未生效）；重启成功后切换到
// 待生效地址（pendingSlave），使后续读写帧指向正确从站。
func (c *Client) Restart() error {
	// 重启命令以「当前地址」为目标（新地址尚未生效）。
	req := buildWriteMultiple(c.currentSlave(), AddrRestart, []uint16{1})
	resp, err := c.transceive(req)
	if err != nil {
		return err
	}
	if err := parseWriteMultiple(resp, c.currentSlave()); err != nil {
		return err
	}
	// 重启成功：设备已切换到待生效的新地址（若有）。
	c.addrMu.Lock()
	if c.pendingSlave != 0 {
		c.slave = c.pendingSlave
		c.pendingSlave = 0
	}
	c.addrMu.Unlock()
	return nil
}
