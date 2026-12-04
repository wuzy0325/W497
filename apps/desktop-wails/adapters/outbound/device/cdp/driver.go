// Package cdp 的 driver.go 将 Client 适配为 device.Driver 接口。
//
// 职责分工：
//   - protocol.go ：纯协议层（指令构造 / 响应解析）
//   - client.go   ：串口 IO 层（NewClient / sendCommand / 9 个对外方法）
//   - driver.go   ：适配层，实现 device.Driver 接口对接 BaseDevice
//
// 设计要点（用户规则 4/8）：
//   - Config 与 ParseConfig 提供统一配置入口，便于 Factory 装配
//   - Connect/Disconnect 幂等，失败时不修改内部状态
//   - ReadOnce 将 measurement 映射为 ports.Reading.Fields，单位归一化为 Pa
//   - WriteOnce 路由命令到 client 对应方法
//   - 暴露 Client() 方法供上层 CDPService 调用协议级方法（如 ReadRange）
package cdp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"w497/desktop-wails/ports"
)

// Config CDP 校验仪串口连接参数。
//
// 与 pressure.Config 字段相似但默认值不同（CDP 默认 4800 8N2，pressure 默认 9600 8N1）。
type Config struct {
	Port     string // 串口号，如 COM8
	BaudRate int    // 波特率，默认 4800
	DataBits int    // 数据位，默认 8
	StopBits int    // 停止位，默认 2（8N2）
	Parity   string // 校验位："N"/"E"/"O"，默认 "N"
	Address  string // 模块地址，默认 "001"
}

// ParseConfig 从 DeviceConfig.Options 解析 CDP 配置。
//
// 支持的 Options 键：
//   - port     ：串口号（必填）
//   - baudRate ：波特率，可选
//   - address  ：模块地址，可选
//   - dataBits  ：数据位，可选
//   - stopBits ：停止位，可选
//   - parity   ：校验位，可选
//
// 缺省值：4800 / 8 / 2 / N / 001。
// port 为空时返回错误。
func ParseConfig(opts map[string]string) (Config, error) {
	port := strings.TrimSpace(opts["port"])
	if port == "" {
		return Config{}, fmt.Errorf("cdp: 缺少 port 参数")
	}

	cfg := Config{
		Port:     port,
		BaudRate: DefaultBaudRate,
		DataBits: DefaultDataBits,
		StopBits: DefaultStopBits,
		Parity:   "N",
		Address:  DefaultAddress,
	}

	if v := strings.TrimSpace(opts["baudRate"]); v != "" {
		baud, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("cdp: 非法的 baudRate %q: %w", v, err)
		}
		cfg.BaudRate = baud
	}

	if v := strings.TrimSpace(opts["address"]); v != "" {
		cfg.Address = v
	}

	if v := strings.TrimSpace(opts["dataBits"]); v != "" {
		db, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("cdp: 非法的 dataBits %q: %w", v, err)
		}
		cfg.DataBits = db
	}

	if v := strings.TrimSpace(opts["stopBits"]); v != "" {
		sb, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("cdp: 非法的 stopBits %q: %w", v, err)
		}
		cfg.StopBits = sb
	}

	if v := strings.TrimSpace(opts["parity"]); v != "" {
		cfg.Parity = strings.ToUpper(v)
	}

	return cfg, nil
}

// Driver CDP 校验仪驱动，实现 device.Driver 接口。
//
// 通过组合 *Client 完成实际 IO，本结构只负责生命周期与命令路由。
type Driver struct {
	cfg    Config
	mu     sync.Mutex
	client *Client
}

// New 构造 Driver。仅初始化结构，不打开串口（由 Connect 触发）。
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg}
}

// Connect 打开串口并初始化 Client。幂等。
//
// 通过 goroutine + select 实现串口打开可取消，避免串口不可用时永久阻塞。
// 失败时不会修改 client 字段，保证状态一致。
func (d *Driver) Connect(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client != nil {
		return nil
	}

	// 在 goroutine 中打开串口，支持 ctx 取消
	type clientResult struct {
		c   *Client
		err error
	}
	done := make(chan clientResult, 1)
	go func() {
		c, err := NewClient(d.cfg.Port, d.cfg.Address)
		done <- clientResult{c, err}
	}()

	select {
	case <-ctx.Done():
		// ctx 取消时仍需等待后台 goroutine 结束，否则 NewClient 成功打开的串口句柄会泄漏。
		// 若 r.c 非 nil（串口已打开），主动 Close 释放句柄。
		r := <-done
		if r.c != nil {
			_ = r.c.Close()
		}
		return fmt.Errorf("cdp: 串口打开被取消: %w", ctx.Err())
	case r := <-done:
		if r.err != nil {
			return r.err
		}
		d.client = r.c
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
// 字段映射：
//   - pressure  ：压力值（Pa）。KPA→×1000，MPA→×1000000，其他单位保持原值
//   - unit      ：单位数字编码（1=KPA / 2=MPA / 0=其他）
//   - raw_value ：设备返回的原始数值（未做单位换算）
//
// 设备未连接时返回错误。
func (d *Driver) ReadOnce(_ context.Context) (ports.Reading, error) {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return ports.Reading{}, fmt.Errorf("cdp: 未连接")
	}

	value, unit, err := c.ReadMeasurement()
	if err != nil {
		return ports.Reading{}, err
	}

	fields := map[string]float64{
		"raw_value": value,
	}

	// 单位归一化为 Pa
	switch strings.ToUpper(unit) {
	case "KPA":
		fields["pressure"] = value * 1000
		fields["unit"] = 1
	case "MPA":
		fields["pressure"] = value * 1000000
		fields["unit"] = 2
	default:
		fields["pressure"] = value
		fields["unit"] = 0
	}

	return ports.Reading{
		Fields: fields,
	}, nil
}

// WriteOnce 路由命令到 client 对应方法。
//
// 支持的命令：
//   - zero_clear     ：清零
//   - cancel_zero    ：取消清零
//   - set_baud_rate  ：设置波特率，Params["baud"] 必填
//
// 其他命令返回 "不支持的命令" 错误。
func (d *Driver) WriteOnce(_ context.Context, cmd ports.Command) error {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return fmt.Errorf("cdp: 未连接")
	}

	switch cmd.Name {
	case "zero_clear":
		return c.ZeroClear()
	case "cancel_zero":
		return c.CancelZero()
	case "set_baud_rate":
		baudVal, ok := cmd.Params["baud"]
		if !ok {
			return fmt.Errorf("cdp: set_baud_rate 缺少 baud 参数")
		}
		return c.SetBaudRate(int(baudVal))
	default:
		return fmt.Errorf("cdp: 不支持的命令 %q", cmd.Name)
	}
}

// Client 返回底层客户端，供上层调用协议级方法（如 ReadRange / ReadSoftwareVersion）。
//
// 未连接时返回 nil。调用方应先确认设备已 Connect。
func (d *Driver) Client() *Client {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.client
}
