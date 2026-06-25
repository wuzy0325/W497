package ports

// IEventBus 进程内事件总线接口。
//
// 实现要求：
//   - Publish 必须非阻塞（订阅者满则丢弃），保护生产者；
//   - Subscribe 返回的 channel 在调用 Close / Unsubscribe 时由实现方关闭；
//   - 实现方必须并发安全。
//
// 主要 topic 约定：
//   - "metric.update"  : 实时指标
//   - "device.status"  : 设备状态变化
//   - "task.progress"  : 测试任务进度
//   - "pid.debug"      : PID 调试数据
//   - "event.log"      : 事件日志
type IEventBus interface {
	Publish(topic string, payload any)
	Subscribe(topic string) <-chan any
	Unsubscribe(topic string, ch <-chan any)
	Close() error
}
