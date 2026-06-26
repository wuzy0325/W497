// Package pressure 提供高精度压力传感器（RS232）驱动。
//
// 通信协议：RS232 串口，具体命令格式待补充。
package pressure

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Config 压力传感器 RS232 连接参数。
type Config struct {
	Port     string // 串口号，如 COM4
	BaudRate int    // 波特率，默认 9600
	DataBits int    // 数据位，默认 8
	StopBits int    // 停止位，默认 1
	Parity   string // 校验位："N"/"E"/"O"，默认 "N"
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数。
func ParseConfig(opts map[string]string) (Config, error) {
	port, ok := opts["port"]
	if !ok || port == "" {
		return Config{}, fmt.Errorf("pressure: 缺少 port 参数")
	}
	cfg := Config{Port: port, BaudRate: 9600, DataBits: 8, StopBits: 1, Parity: "N"}
	if v, ok := opts["baudRate"]; ok && v != "" {
		cfg.BaudRate = 9600 // TODO: 接入串口库后实现 strconv.Atoi 解析
	}
	return cfg, nil
}

// serialPort 串口连接的最小契约，便于未来替换串口库。
type serialPort interface {
	io.ReadWriteCloser
}

// Driver 压力传感器驱动。
type Driver struct {
	cfg Config

	mu   sync.Mutex
	port serialPort
}

// New 构造压力传感器驱动。
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg}
}

func (d *Driver) Connect(_ context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.port != nil {
		return nil
	}
	// TODO: 使用串口库打开 COM 口
	return nil
}

func (d *Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.port != nil {
		_ = d.port.Close()
	}
	d.port = nil
	return nil
}

func (d *Driver) ReadOnce(ctx context.Context) (ports.Reading, error) {
	d.mu.Lock()
	p := d.port
	d.mu.Unlock()
	if p == nil {
		return ports.Reading{}, fmt.Errorf("pressure: 未连接")
	}
	// TODO: 实现 RS232 读取命令
	//   - 使用 ctx 控制单帧总超时（建议 deadline → SetReadDeadline）
	//   - 解析数据帧 → ports.Reading.Fields（差压/压力值）
	_ = ctx
	return ports.Reading{
		Timestamp: time.Now(),
		Fields:    map[string]float64{},
	}, fmt.Errorf("pressure: 协议未实现 — 请补充 RS232 读取逻辑")
}

func (d *Driver) WriteOnce(ctx context.Context, cmd ports.Command) error {
	d.mu.Lock()
	p := d.port
	d.mu.Unlock()
	if p == nil {
		return fmt.Errorf("pressure: 未连接")
	}
	// TODO: 实现 RS232 写入命令
	//   - 使用 ctx 控制单帧总超时
	_ = ctx
	_ = cmd
	return fmt.Errorf("pressure: 协议未实现 — 请补充 RS232 写入逻辑")
}
