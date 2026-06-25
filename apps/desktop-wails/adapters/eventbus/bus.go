// Package eventbus 提供 W497 系统进程内事件总线实现。
//
// 设计要点：
//   - 基于 channel 的发布/订阅模型
//   - Publish 非阻塞：订阅者通道满则丢弃当前消息，保护生产者
//   - 每个 topic 维护独立订阅者列表，互不影响
//   - 并发安全：内部 sync.RWMutex
//   - Close 后所有订阅 channel 都会被关闭
//
// 适用场景：单进程内跨模块解耦（设备 → 计算 → 推送）。
// 注意：丢消息策略适合实时指标推送，不适合关键业务事件；
// 关键事件请走 ITaskRepository 落库以保证持久化。
package eventbus

import (
	"sync"

	"w497/desktop-wails/ports"
)

// defaultBuffer 默认每个订阅 channel 的缓冲长度。
const defaultBuffer = 64

// bus 是 ports.IEventBus 的实现。
type bus struct {
	mu     sync.RWMutex
	subs   map[string][]chan any
	closed bool
}

// New 构造进程内事件总线。
func New() ports.IEventBus {
	return &bus{subs: make(map[string][]chan any)}
}

// Publish 向所有订阅 topic 的 channel 发送消息（非阻塞）。
// 若订阅者消费过慢导致 channel 满，则该消息对该订阅者被丢弃。
func (b *bus) Publish(topic string, payload any) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return
	}
	for _, ch := range b.subs[topic] {
		select {
		case ch <- payload:
		default:
			// 订阅者消费过慢，丢弃以保护系统
		}
	}
}

// Subscribe 订阅 topic，返回只读 channel。
// channel 缓冲长度为 defaultBuffer。
func (b *bus) Subscribe(topic string) <-chan any {
	ch := make(chan any, defaultBuffer)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[topic] = append(b.subs[topic], ch)
	return ch
}

// Unsubscribe 取消订阅并关闭对应 channel。
// 若 target 不在订阅列表，则静默返回。
func (b *bus) Unsubscribe(topic string, target <-chan any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.subs[topic]
	for i, ch := range list {
		if ch == target {
			close(ch)
			b.subs[topic] = append(list[:i], list[i+1:]...)
			return
		}
	}
}

// Close 关闭所有订阅 channel，并标记 bus 不可用。
// 重复 Close 安全。
func (b *bus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	for _, list := range b.subs {
		for _, ch := range list {
			close(ch)
		}
	}
	b.subs = map[string][]chan any{}
	return nil
}
