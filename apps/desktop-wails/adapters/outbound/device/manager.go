package device

import (
	"context"
	"fmt"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Manager 设备统一管理器。
//
// 职责：
//   - 注册并打开设备：Register
//   - 查询：Get / List
//   - 关闭单个或全部设备：Close / CloseAll
//   - 状态监听：每设备一个监听 goroutine，状态变化时发布到 EventBus；
//     若状态变为 StatusError，则执行重连（指数退避）。
//
// 设计取舍：
//   - 重连逻辑放在 Manager 而非 BaseDevice，以保持设备类专注于本设备生命周期。
//   - 状态变化检测采用轮询（500ms）而非订阅，避免对 BaseDevice 引入回调依赖。
type Manager struct {
	factory ports.IDeviceFactory
	bus     ports.IEventBus
	logger  ports.ILogger

	mu      sync.RWMutex
	devices map[string]ports.IDevice
	cancels map[string]context.CancelFunc
}

// NewManager 构造设备管理器。
func NewManager(f ports.IDeviceFactory, bus ports.IEventBus, logger ports.ILogger) *Manager {
	return &Manager{
		factory: f,
		bus:     bus,
		logger:  logger,
		devices: make(map[string]ports.IDevice),
		cancels: make(map[string]context.CancelFunc),
	}
}

// Register 创建并打开设备，启动状态监听 goroutine。
// 若设备 ID 已注册则返回错误（避免覆盖）。
func (m *Manager) Register(ctx context.Context, cfg ports.DeviceConfig) error {
	m.mu.Lock()
	if _, exists := m.devices[cfg.ID]; exists {
		m.mu.Unlock()
		return fmt.Errorf("设备 ID 已注册: %s", cfg.ID)
	}
	m.mu.Unlock()

	dev, err := m.factory.Create(cfg)
	if err != nil {
		return err
	}
	if err := dev.Open(ctx); err != nil {
		return err
	}

	childCtx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.devices[cfg.ID] = dev
	m.cancels[cfg.ID] = cancel
	m.mu.Unlock()

	go m.watch(childCtx, dev)
	return nil
}

// Get 根据 ID 取设备。
func (m *Manager) Get(id string) (ports.IDevice, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.devices[id]
	return d, ok
}

// List 列出所有已注册设备 ID。
func (m *Manager) List() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.devices))
	for id := range m.devices {
		ids = append(ids, id)
	}
	return ids
}

// Close 关闭指定设备（终止监听 + 调用 IDevice.Close）。
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	cancel, hasCancel := m.cancels[id]
	dev, hasDev := m.devices[id]
	delete(m.cancels, id)
	delete(m.devices, id)
	m.mu.Unlock()

	if hasCancel {
		cancel()
	}
	if hasDev {
		return dev.Close()
	}
	return nil
}

// CloseAll 关闭全部设备。
func (m *Manager) CloseAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.devices))
	for id := range m.devices {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Close(id)
	}
}

// watch 监听设备状态变化；遇到 StatusError 触发重连（指数退避）。
func (m *Manager) watch(ctx context.Context, dev ports.IDevice) {
	const (
		minBackoff = 200 * time.Millisecond
		maxBackoff = 30 * time.Second
	)
	backoff := minBackoff
	last := dev.Status()

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cur := dev.Status()
			if cur != last {
				if m.bus != nil {
					m.bus.Publish("device.status", map[string]any{
						"id":     dev.ID(),
						"type":   string(dev.Type()),
						"status": string(cur),
					})
				}
				last = cur
			}
			if cur == ports.StatusError {
				if m.logger != nil {
					m.logger.Warn("设备掉线，尝试重连",
						ports.F("id", dev.ID()),
						ports.F("backoff_ms", backoff.Milliseconds()),
					)
				}
				_ = dev.Close()
				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
				}
				if err := dev.Open(ctx); err != nil {
					// 重连失败，扩大退避；下一轮 ticker 再尝试
					if backoff < maxBackoff {
						backoff *= 2
						if backoff > maxBackoff {
							backoff = maxBackoff
						}
					}
					continue
				}
				backoff = minBackoff
			}
		}
	}
}
