// Package motion 提供 4 轴运动控制器（TCP）驱动。
//
// 通信协议：TCP 客户端，具体命令格式待补充。
package motion

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Config 运动控制器 TCP 连接参数。
type Config struct {
	Host string // 控制器 IP 地址
	Port string // 控制器 TCP 端口
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数。
func ParseConfig(opts map[string]string) (Config, error) {
	host, ok := opts["host"]
	if !ok || host == "" {
		return Config{}, fmt.Errorf("motion: 缺少 host 参数")
	}
	port, ok := opts["port"]
	if !ok || port == "" {
		port = "502"
	}
	return Config{Host: host, Port: port}, nil
}

// Driver 运动控制器驱动。
type Driver struct {
	cfg Config

	mu   sync.Mutex
	conn net.Conn
}

// New 构造运动控制器驱动。
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg}
}

// Connect 建立 TCP 连接。
//
// 快速检查已连接状态时不持锁；网络 IO 期间不持锁。
func (d *Driver) Connect(ctx context.Context) error {
	d.mu.Lock()
	if d.conn != nil {
		d.mu.Unlock()
		return nil
	}
	d.mu.Unlock()

	var dialer net.Dialer
	addr := net.JoinHostPort(d.cfg.Host, d.cfg.Port)
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("motion: TCP 连接失败: %w", err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		_ = conn.Close()
		return nil
	}
	d.conn = conn
	return nil
}

func (d *Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		_ = d.conn.Close()
		d.conn = nil
	}
	return nil
}

func (d *Driver) ReadOnce(ctx context.Context) (ports.Reading, error) {
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	if conn == nil {
		return ports.Reading{}, fmt.Errorf("motion: 未连接")
	}
	// TODO: 实现 TCP 读取命令
	//   - 使用 ctx 控制单帧总超时（建议 deadline → conn.SetReadDeadline）
	//   - 按运动控制器协议解析响应 → ports.Reading.Fields（轴位置/速度/状态）
	_ = ctx
	return ports.Reading{
		Timestamp: time.Now(),
		Fields:    map[string]float64{},
	}, fmt.Errorf("motion: 协议未实现 — 请补充具体的 TCP 命令格式")
}

func (d *Driver) WriteOnce(ctx context.Context, cmd ports.Command) error {
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("motion: 未连接")
	}
	// TODO: 实现 TCP 写入命令
	//   - 使用 ctx 控制单帧总超时
	_ = ctx
	_ = cmd
	return fmt.Errorf("motion: 协议未实现 — 请补充具体的 TCP 命令格式")
}
