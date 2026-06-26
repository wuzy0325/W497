// Package envsensor 提供温湿度计（Modbus RTU）驱动。
//
// 通信协议：Modbus RTU over RS485，具体寄存器映射待补充。
package envsensor

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Config 温湿度计 Modbus RTU 连接参数。
type Config struct {
	Port     string // 串口号，如 COM3
	BaudRate int    // 波特率，默认 9600
	DataBits int    // 数据位，默认 8
	StopBits int    // 停止位，默认 1
	Parity   string // 校验位："N"/"E"/"O"，默认 "N"
	SlaveID  byte   // Modbus 从站地址
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数。
func ParseConfig(opts map[string]string) (Config, error) {
	port, ok := opts["port"]
	if !ok || port == "" {
		return Config{}, fmt.Errorf("envsensor: 缺少 port 参数")
	}
	cfg := Config{Port: port, BaudRate: 9600, DataBits: 8, StopBits: 1, Parity: "N", SlaveID: 1}
	if v, ok := opts["baudRate"]; ok {
		cfg.BaudRate = parseInt(v, 9600)
	}
	if v, ok := opts["slaveId"]; ok {
		cfg.SlaveID = byte(parseInt(v, 1))
	}
	return cfg, nil
}

// parseInt 辅助解析整数选项。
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

// serialPort 串口连接的最小契约，便于未来替换串口库。
type serialPort interface {
	// TODO: 替换为 go.bug.st/serial.Port（含有 Read/Write/Close）
	// 当前仅用作非 nil 占位标记。
}

// Driver 温湿度计驱动。
type Driver struct {
	cfg Config

	mu   sync.Mutex
	port serialPort
}

// New 构造温湿度计驱动。
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg}
}

func (d *Driver) Connect(_ context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.port != nil {
		return nil
	}
	// TODO: 使用串口库打开 COM 口并配置 Modbus RTU 参数
	return nil
}

func (d *Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.port = nil
	return nil
}

func (d *Driver) ReadOnce(ctx context.Context) (ports.Reading, error) {
	d.mu.Lock()
	p := d.port
	d.mu.Unlock()
	if p == nil {
		return ports.Reading{}, fmt.Errorf("envsensor: 未连接")
	}
	// TODO: 实现 Modbus RTU 读寄存器命令
	//   - 使用 ctx 控制单帧总超时（建议 deadline → SetReadDeadline）
	//   - 解析寄存器值 → ports.Reading.Fields（温度/湿度/大气压）
	_ = ctx
	return ports.Reading{
		Timestamp: time.Now(),
		Fields:    map[string]float64{},
	}, fmt.Errorf("envsensor: 协议未实现 — 请补充 Modbus RTU 读取逻辑")
}

func (d *Driver) WriteOnce(ctx context.Context, cmd ports.Command) error {
	d.mu.Lock()
	p := d.port
	d.mu.Unlock()
	if p == nil {
		return fmt.Errorf("envsensor: 未连接")
	}
	// TODO: 实现 Modbus RTU 写寄存器命令
	//   - 使用 ctx 控制单帧总超时
	_ = ctx
	_ = cmd
	return fmt.Errorf("envsensor: 协议未实现 — 请补充 Modbus RTU 写入逻辑")
}
