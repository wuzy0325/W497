// Package envsensor 提供 Vaisala HMP60 / HMP110 系列温湿度探头驱动。
//
// 通信协议：Modbus RTU over RS-485（19200 8N2，出厂从站地址 240）。
//
// 职责分工（对齐 cdp 驱动约定）：
//   - protocol.go ：纯协议层（CRC / 构帧 / 解析 / 寄存器映射）
//   - client.go   ：串口 IO 层（NewClient / transceive / 读写方法）
//   - driver.go   ：适配层，实现 device.Driver 接口对接 BaseDevice
package envsensor

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Config 温湿度计 Modbus RTU 连接参数。
type Config struct {
	Port     string // 串口号，如 COM11
	BaudRate int    // 波特率，默认 19200
	DataBits int    // 数据位，默认 8
	StopBits int    // 停止位，默认 2
	Parity   string // 校验位："N"/"E"/"O"，默认 "N"
	SlaveID  byte   // Modbus 从站地址，默认 240
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数。
//
// 支持的 Options 键：
//   - port     ：串口号（必填）
//   - baudRate ：波特率，可选（默认 19200）
//   - slaveId  ：从站地址，可选（默认 240）
//   - dataBits ：数据位，可选（默认 8）
//   - stopBits ：停止位，可选（默认 2）
//   - parity   ：校验位，可选（默认 N）
//
// 缺省值对应 HMP60/HMP110 出厂 Modbus 设置：19200 / 8 / N / 2 / 从站 240。
func ParseConfig(opts map[string]string) (Config, error) {
	port := strings.TrimSpace(opts["port"])
	if port == "" {
		return Config{}, fmt.Errorf("envsensor: 缺少 port 参数")
	}
	cfg := Config{
		Port:     port,
		BaudRate: DefaultBaudRate,
		DataBits: DefaultDataBits,
		StopBits: DefaultStopBits,
		Parity:   DefaultParity,
		SlaveID:  DefaultSlaveID,
	}
	if v := strings.TrimSpace(opts["baudRate"]); v != "" {
		cfg.BaudRate = parseInt(v, DefaultBaudRate)
	}
	if v := strings.TrimSpace(opts["slaveId"]); v != "" {
		cfg.SlaveID = byte(parseInt(v, int(DefaultSlaveID)))
	}
	if v := strings.TrimSpace(opts["dataBits"]); v != "" {
		cfg.DataBits = parseInt(v, DefaultDataBits)
	}
	if v := strings.TrimSpace(opts["stopBits"]); v != "" {
		cfg.StopBits = parseInt(v, DefaultStopBits)
	}
	if v := strings.TrimSpace(opts["parity"]); v != "" {
		cfg.Parity = strings.ToUpper(v)
	}
	return cfg, nil
}

// parseInt 辅助解析整数选项，解析失败回退默认值。
func parseInt(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// Driver 温湿度计驱动，实现 device.Driver 接口。
//
// 通过组合 *Client 完成实际 IO，本结构只负责生命周期与命令路由。
type Driver struct {
	cfg    Config
	mu     sync.Mutex
	client *Client
}

// New 构造温湿度计驱动。仅初始化结构，不打开串口（由 Connect 触发）。
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg}
}

// openClient 是 Connect 用于打开真实串口的钩子，便于测试注入 fake 实现。
var openClient = NewClient

// Connect 打开串口并做一次 Modbus 握手验证。幂等。
//
// 设计动机：原实现仅打开串口即视为连接成功，但串口打开 ≠ 设备在线。
// 从站地址错、波特率错、设备未通电等情况，串口仍能打开，导致 status 立即变 online
// 但 readLoop 首次 ReadOnce 才发现错误，前端在 1.5s 等待窗口内看到 status 反复跳变
// 或始终拿不到稳定的 online 事件（watch 只在 status 变化时推送）。
//
// 改进：Open 后立即做一次 ReadMeasurement 握手：
//   - 成功：设备真实在线，保留 client，返回 nil
//   - 失败：关闭 client，返回错误，让上层 BaseDevice.Open 把 status 设为 Error
//     而非 Online，watch 即可推送 error 事件让前端准确感知
//
// 代价：Connect 耗时增加一次 Modbus 往返（~50ms-1.5s），但只发生在 Open 时，
// 不影响 readLoop 周期。值得换取"连接状态可信"的语义。
//
// ctx 在打开或握手过程中被取消时：等待后台操作结束并关闭可能已打开的端口，
// 避免串口句柄泄漏（done 带缓冲，goroutine 必然能完成并退出）。
func (d *Driver) Connect(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client != nil {
		return nil
	}

	// 阶段 1：异步打开串口（serial.Open 可能阻塞，放 goroutine 配合 ctx 取消）
	type openResult struct {
		c   *Client
		err error
	}
	openDone := make(chan openResult, 1)
	go func() {
		c, err := openClient(d.cfg)
		openDone <- openResult{c, err}
	}()

	var c *Client
	select {
	case <-ctx.Done():
		r := <-openDone // 等待后台打开结束（buffered，goroutine 必然返回）
		if r.c != nil {
			_ = r.c.Close() // 回收被取消期间打开的端口，避免句柄泄漏
		}
		return fmt.Errorf("envsensor: 串口打开被取消: %w", ctx.Err())
	case r := <-openDone:
		if r.err != nil {
			return r.err
		}
		c = r.c
	}

	// 阶段 2：Modbus 握手——做一次 ReadMeasurement 验证设备真实在线。
	// 失败时立即关闭 client，返回错误让上层设 status=Error 而非 Online。
	// 握手用独立 ctx（不复用上层 ctx，避免上层 ctx 已取消但握手仍需完成判断），
	// 超时取 ReadTimeout（1.5s）+ 500ms 余量，与 transceive 内部超时对齐。
	handshakeCtx, handshakeCancel := context.WithTimeout(ctx, ReadTimeout+500*time.Millisecond)
	defer handshakeCancel()

	handshakeDone := make(chan error, 1)
	go func() {
		_, err := c.ReadMeasurement()
		handshakeDone <- err
	}()

	select {
	case <-handshakeCtx.Done():
		// 握手超时（含上层 ctx 取消）：关闭 client，返回超时错误
		_ = c.Close()
		return fmt.Errorf("envsensor: Modbus 握手超时（串口已打开但设备无响应，检查从站地址/波特率/硬件）: %w", handshakeCtx.Err())
	case err := <-handshakeDone:
		if err != nil {
			_ = c.Close()
			return fmt.Errorf("envsensor: Modbus 握手失败（串口已打开但读取失败）: %w", err)
		}
		d.client = c
		return nil
	}
}

// Disconnect 关闭串口并释放 Client。幂等。
func (d *Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client == nil {
		return nil
	}
	err := d.client.Close()
	d.client = nil
	return err
}

// ReadOnce 读取一帧测量数据并映射为 ports.Reading。
//
// 字段映射（key 约定为小写，供前端 EnvPanel 直接消费）：
//   - humidity    ：相对湿度 %RH
//   - temperature ：温度 °C
//   - dewpoint    ：露点温度 °C
//
// 设备未连接时返回错误。
func (d *Driver) ReadOnce(_ context.Context) (ports.Reading, error) {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return ports.Reading{}, fmt.Errorf("envsensor: 未连接")
	}

	m, err := c.ReadMeasurement()
	if err != nil {
		return ports.Reading{}, err
	}
	return ports.Reading{
		Fields: map[string]float64{
			"humidity":    m.Humidity,
			"temperature": m.Temperature,
			"dewpoint":    m.Dewpoint,
		},
	}, nil
}

// WriteOnce 路由命令到 client 对应方法。
//
// 支持的命令：
//   - set_slave_id  ：修改从站地址，Params["value"] 必填（1..247）
//   - set_baud_rate ：修改波特率，Params["baud"] 必填（9600/19200/38400/57600）
//   - restart       ：重启设备使通信设置生效
//
// 其他命令返回 "不支持的命令" 错误。
func (d *Driver) WriteOnce(_ context.Context, cmd ports.Command) error {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return fmt.Errorf("envsensor: 未连接")
	}

	switch cmd.Name {
	case "set_slave_id":
		fv, ok := cmd.Params["value"]
		if !ok {
			return fmt.Errorf("envsensor: set_slave_id 缺少 value 参数")
		}
		// Params 为 float64：先校验原始值范围，避免 byte(fv) 静默截断
		// （如 300.0 → byte=44，会绕过 1..247 校验而被设为错误地址）。
		if fv < 1 || fv > 247 {
			return fmt.Errorf("envsensor: 非法从站地址 %v（应为 1..247）", fv)
		}
		return c.SetSlaveAddress(byte(int(fv)))
	case "set_baud_rate":
		v, ok := cmd.Params["baud"]
		if !ok {
			return fmt.Errorf("envsensor: set_baud_rate 缺少 baud 参数")
		}
		return c.SetBaudRate(int(v))
	case "restart":
		return c.Restart()
	default:
		return fmt.Errorf("envsensor: 不支持的命令 %q", cmd.Name)
	}
}

// Client 返回底层客户端，供上层调用协议级方法（如 SelfTest / ReadErrorStatus）。
//
// 未连接时返回 nil。调用方应先确认设备已 Connect。
func (d *Driver) Client() *Client {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.client
}
