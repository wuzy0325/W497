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
	drivers map[string]string
}

// NewManager 构造设备管理器。
func NewManager(f ports.IDeviceFactory, bus ports.IEventBus, logger ports.ILogger) *Manager {
	return &Manager{
		factory: f,
		bus:     bus,
		logger:  logger,
		devices: make(map[string]ports.IDevice),
		cancels: make(map[string]context.CancelFunc),
		drivers: make(map[string]string),
	}
}

// Register 创建并打开设备，启动状态监听 goroutine。
// 若设备 ID 已注册则返回错误（避免覆盖）。
//
// 启动两个常驻 goroutine：
//   - watch：监听设备 status 变化，发布 device.status 事件，error 时重连
//   - forwardReadings：订阅设备 Subscribe 通道，把 Reading 发布到 metric.update
//
// 两个 goroutine 共用 childCtx，Close 时 cancel 统一停止。
//
// forwardReadings 的必要性：原实现只有 testtask/runner.go 在测试任务期间订阅设备
// Reading 推到 metric.update，导致温湿度计等独立传感器在无测试任务时数据无人消费——
// readLoop 推到 out channel 后，buffer 满（64 帧）即静默丢弃，前端永远收不到数据。
// 加常驻转发后，所有设备的 Reading 实时推到 metric.update，前端 metricStore 持续更新。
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
	m.drivers[cfg.ID] = cfg.Driver
	m.mu.Unlock()

	go m.watch(childCtx, dev)
	go m.forwardReadings(childCtx, dev)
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

// DriverOf 返回设备所用的驱动名（如 "mock" / "plc_inverter"）。
// 未注册时返回空字符串；供 UI 区分"真实/模拟"设备，避免 mock 数据被误认为现场数据。
func (m *Manager) DriverOf(id string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.drivers[id]
}

// Close 关闭指定设备（终止监听 + 调用 IDevice.Close）。
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	cancel, hasCancel := m.cancels[id]
	dev, hasDev := m.devices[id]
	delete(m.cancels, id)
	delete(m.devices, id)
	delete(m.drivers, id)
	m.mu.Unlock()

	if hasCancel {
		cancel()
	}
	if hasDev {
		err := dev.Close()
		// 设备彻底关闭后，主动发布 disconnected 事件，让前端 deviceStore 立即同步
		// 离线状态。否则 watch goroutine 在 ctx 取消后直接 return，不会再推送
		// disconnected，前端会残留旧的 online 状态，造成"断开不了"的假象。
		if m.bus != nil {
			m.bus.Publish("device.status", map[string]any{
				"id":     dev.ID(),
				"type":   string(dev.Type()),
				"status": string(ports.StatusDisconnected),
			})
		}
		return err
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
//
// 启动时主动推送一次初始 status，让前端 deviceStore 立即同步当前状态——
// 原实现仅在 cur != last 时推送，但 watch 启动时 last 已被 Open 设为 Online/Connecting，
// 正常连接场景下 status 不再变化，前端永远收不到 online 事件，导致：
//   - 前端 deviceStore.list 初始为空，无事件就显示 undefined
//   - 用户点"立即连接"后 1.5s 内拿不到稳定 status，提示"状态尚未稳定"
//
// 主动推送初始 status 后，前端在连接完成瞬间即可收到 online/error 事件，
// 无需依赖 1.5s 等待窗口的时序竞态。
func (m *Manager) watch(ctx context.Context, dev ports.IDevice) {
	const (
		minBackoff = 200 * time.Millisecond
		maxBackoff = 30 * time.Second
	)
	backoff := minBackoff
	last := dev.Status()

	// 启动时主动推送一次初始 status，让前端立即同步
	if m.bus != nil {
		m.bus.Publish("device.status", map[string]any{
			"id":     dev.ID(),
			"type":   string(dev.Type()),
			"status": string(last),
		})
	}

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
				// Close 失败不阻塞重连流程，但记日志便于排查（如串口关闭异常但底层资源未释放）
				if err := dev.Close(); err != nil && m.logger != nil {
					m.logger.Warn("设备 Close 失败（重连流程继续）",
						ports.F("id", dev.ID()),
						ports.F("err", err.Error()))
				}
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

// forwardReadings 订阅设备 Reading 通道，把每帧数据发布到 EventBus 的 metric.update 主题。
//
// 设计动机：温湿度计/压力传感器等独立传感器需要实时把数据推到前端 metricStore，
// 但原实现只有 testtask/runner.go 在测试任务期间订阅设备 Reading，无任务时数据被丢弃。
// 本方法作为常驻转发器，Register 时启动，Close 时随 childCtx 退出。
//
// 发布格式与 pid_loop.go 的 metric.update 对齐：
//
//	{"fields": map[string]float64{...}, "device_id": "...", "ts": <unixMilli>}
//
// 前端 ws.ts 的 extractFields 兼容 Fields/fields 两种 key，applyFields 按字段名
// 映射到 metricStore.snapshot（temperature/humidity/dewpoint/pressure 等）。
//
// 退出条件：childCtx 取消（Close 触发）或 Subscribe 通道关闭（设备 Close 时）。
func (m *Manager) forwardReadings(ctx context.Context, dev ports.IDevice) {
	ch := dev.Subscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case r, ok := <-ch:
			if !ok {
				// 设备 Close 时关闭 out 通道，转发器退出
				return
			}
			if m.bus == nil || r.Fields == nil {
				continue
			}
			m.bus.Publish("metric.update", map[string]any{
				"fields":    r.Fields,
				"device_id": r.DeviceID,
				"ts":        r.Timestamp.UnixMilli(),
			})
		}
	}
}
