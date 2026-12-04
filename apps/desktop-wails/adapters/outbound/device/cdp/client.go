// Package cdp 的 client.go 实现 CDP 模块式压力校验仪的串口客户端。
//
// 与 protocol.go（纯函数）解耦：本文件负责串口 IO 与超时控制。
//
// 设计要点（用户规则 6/7/8）：
//   - serialPort 抽象最小契约，便于注入 fake 实现做单测（参考 b140/controller_test.go 的 net.Pipe 思路）
//   - sendCommand 内部加 mu 锁，保证单设备串口访问串行（用户规则 9）
//   - ReadTimeout 控制单次响应等待；逐字节读取直到 0x00 终止符
//   - 9 个对外方法覆盖 CDP 协议全部指令
package cdp

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
)

// serialPort 串口连接的最小契约。
//
// 抽象 go.bug.st/serial.Port 的子集，便于测试注入 fake 实现（基于 bytes.Buffer）。
// 实际运行时由 go.bug.st/serial.Open 返回的 serial.Port 满足本接口。
type serialPort interface {
	io.ReadWriter
	// ResetInputBuffer 清空接收缓冲区，避免历史脏数据干扰当前响应
	ResetInputBuffer() error
	// Close 释放串口资源
	Close() error
	// SetReadTimeout 设置串口读取超时（单字节读取最大等待时间）
	SetReadTimeout(t time.Duration) error
}

// Client CDP 模块式压力校验仪客户端。
//
// 每个实例管理一个串口连接，所有公开方法都是并发安全的（用户规则 9）。
type Client struct {
	port    serialPort
	address string
	mu      sync.Mutex
}

// NewClient 创建并初始化一个 CDP 客户端。
//
// 参数：
//   - portName ：串口名称（Windows 如 "COM8"，Linux 如 "/dev/ttyUSB0"）
//   - address  ：模块串口地址（001~127），传空字符串则使用默认地址 "001"
//
// 失败时返回错误，不返回部分初始化的 Client。
func NewClient(portName, address string) (*Client, error) {
	if address == "" {
		address = DefaultAddress
	}

	mode := &serial.Mode{
		BaudRate: DefaultBaudRate,
		DataBits: DefaultDataBits,
		Parity:   serial.NoParity,
		StopBits: serial.TwoStopBits,
	}

	port, err := serial.Open(portName, mode)
	if err != nil {
		return nil, fmt.Errorf("cdp: 打开串口失败: %w", err)
	}

	// 设置串口读取超时，避免真实硬件无响应时 Read 永久阻塞。
	// ReadTimeout 为 var 允许测试加速，生产环境默认 2s。
	// 单字节读取超时设为 50ms，确保循环中能及时跳出检查超时条件。
	_ = port.SetReadTimeout(50 * time.Millisecond)

	return &Client{
		port:    port,
		address: address,
	}, nil
}

// NewClientWithPort 通过注入 serialPort 构造 Client，主要用于测试。
//
// 生产代码应使用 NewClient；本函数允许注入 fake 串口实现做单测。
func NewClientWithPort(port serialPort, address string) *Client {
	if address == "" {
		address = DefaultAddress
	}
	return &Client{
		port:    port,
		address: address,
	}
}

// Address 返回当前模块地址（用于上层显示与诊断）。
func (c *Client) Address() string {
	return c.address
}

// Close 关闭串口连接。重复 Close 安全。
func (c *Client) Close() error {
	if c.port != nil {
		return c.port.Close()
	}
	return nil
}

// sendCommand 核心发送与接收方法。
//
// 流程：
//  1. 加锁（保证单设备串口访问串行）
//  2. 构造指令 buildCommand
//  3. ResetInputBuffer 清空接收缓冲区
//  4. Write 发送指令
//  5. 逐字节 Read 至 0x00 终止符或 ReadTimeout 超时
//  6. parseResponse 解析响应
//
// 参数：
//   - rw     ：读/写标志 "R"/"W"
//   - cmd    ：指令码
//   - params ：可变参数列表
//
// 返回：响应数据部分（F 状态成功时）；错误含 *CDPError 时为设备级错误。
func (c *Client) sendCommand(rw, cmd string, params ...string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.port == nil {
		return "", errors.New("cdp: 未连接")
	}

	sendData := buildCommand(c.address, rw, cmd, params...)

	// 清空接收缓冲区，防止历史脏数据干扰
	if err := c.port.ResetInputBuffer(); err != nil {
		return "", fmt.Errorf("cdp: 清空接收缓冲失败: %w", err)
	}

	// 发送指令
	if _, err := c.port.Write(sendData); err != nil {
		return "", fmt.Errorf("cdp: 串口写入失败: %w", err)
	}

	// 逐字节读取，直到遇到 0x00 终止符或超时
	respBuf := make([]byte, 0, 128)
	tmpBuf := make([]byte, 1)
	startTime := time.Now()

	for {
		if time.Since(startTime) > ReadTimeout {
			return "", errors.New("cdp: 读取超时，未收到 0x00 终止符")
		}

		n, err := c.port.Read(tmpBuf)
		if err != nil {
			return "", fmt.Errorf("cdp: 串口读取失败: %w", err)
		}
		if n == 1 {
			if tmpBuf[0] == Terminator {
				break
			}
			respBuf = append(respBuf, tmpBuf[0])
		}
	}

	return parseResponse(string(respBuf), c.address, cmd)
}

// ReadMeasurement 读取当前测量值（指令 MRMD）。
//
// 返回：
//   - value：压力数值
//   - unit ：单位字符串（如 "KPA"、"MPA"）
//   - err  ：通信错误或 *CDPError 设备错误
//
// 设备响应数据格式：" value:UNIT"，例如 " 0.000005:KPA"。
func (c *Client) ReadMeasurement() (float64, string, error) {
	resp, err := c.sendCommand("R", "MRMD")
	if err != nil {
		return 0, "", err
	}
	parts := strings.SplitN(resp, ":", 2)
	valStr := strings.TrimSpace(parts[0])
	unit := ""
	if len(parts) > 1 {
		unit = strings.TrimSpace(parts[1])
	}
	val, err := strconv.ParseFloat(valStr, 64)
	if err != nil {
		return 0, "", fmt.Errorf("cdp: 解析测量值失败 %q: %w", resp, err)
	}
	return val, unit, nil
}

// ReadSoftwareVersion 读取软件版本号（指令 OVER）。
//
// 返回类似 "DPS-EX V00.00.00.27" 的版本字符串。
func (c *Client) ReadSoftwareVersion() (string, error) {
	resp, err := c.sendCommand("R", "OVER")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}

// ReadSensorType 读取传感器类型（指令 OSENS）。
//
// 返回值："A"=绝压 / "D"=差压 / "G"=表压。
func (c *Client) ReadSensorType() (string, error) {
	resp, err := c.sendCommand("R", "OSENS")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}

// ReadAccuracy 读取仪表准确度等级（指令 OACCY）。
//
// 注意：实测 DPS-EX 型号不支持此指令，会返回错误码 1018。
func (c *Client) ReadAccuracy() (string, error) {
	resp, err := c.sendCommand("R", "OACCY")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}

// ZeroClear 执行清零操作（指令 OZERO）。
//
// 当当前压力偏差小于 2% FS 时生效，用于扣除零位偏移。
func (c *Client) ZeroClear() error {
	_, err := c.sendCommand("W", "OZERO")
	return err
}

// CancelZero 取消清零偏移量（指令 MZERO），恢复原始零位。
func (c *Client) CancelZero() error {
	_, err := c.sendCommand("W", "MZERO")
	return err
}

// SetBaudRate 设置设备波特率（指令 OBAUD）。
//
// 允许值：4800 / 9600 / 19200 / 38400 / 115200。
// 注意：更改后需重新创建客户端连接才能以新波特率通信。
func (c *Client) SetBaudRate(baud int) error {
	switch baud {
	case 4800, 9600, 19200, 38400, 115200:
		// 合法值
	default:
		return errors.New("cdp: 非法的波特率（允许 4800/9600/19200/38400/115200）")
	}
	_, err := c.sendCommand("W", "OBAUD", strconv.Itoa(baud))
	return err
}

// ReadCalibrationDate 读取用户校准日期（指令 OCDATE）。
//
// 注意：实测 DPS-EX 型号不支持此指令，会返回错误码 1018。
func (c *Client) ReadCalibrationDate() (string, error) {
	resp, err := c.sendCommand("R", "OCDATE")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}

// ReadRange 读取量程信息（指令 ORAN）。
//
// 返回：
//   - minVal   ：量程最小值（含单位，如 "  -2.5000KPA"）
//   - maxVal   ：量程最大值（含单位，如 "   2.5000KPA"）
//   - sensType ：传感器类型（"A"/"D"/"G"）
//   - accuracy ：仪表精度（如 " 4"）
//   - err      ：通信错误或 *CDPError
func (c *Client) ReadRange() (string, string, string, string, error) {
	resp, err := c.sendCommand("R", "ORAN")
	if err != nil {
		return "", "", "", "", err
	}
	parts := strings.Split(resp, ":")
	if len(parts) < 4 {
		return "", "", "", "", fmt.Errorf("cdp: 无效的 ORAN 响应: %q", resp)
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]),
		strings.TrimSpace(parts[2]), strings.TrimSpace(parts[3]), nil
}
