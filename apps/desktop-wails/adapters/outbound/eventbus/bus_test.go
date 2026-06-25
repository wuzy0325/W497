package eventbus

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// 验证基础发布/订阅。
func TestBus_PublishSubscribe(t *testing.T) {
	b := New()
	defer func() { _ = b.Close() }()

	ch := b.Subscribe("metric.update")
	go b.Publish("metric.update", 42)

	select {
	case v := <-ch:
		require.Equal(t, 42, v)
	case <-time.After(time.Second):
		t.Fatal("订阅未在 1s 内收到事件")
	}
}

// 验证多订阅者均收到同一消息。
func TestBus_MultipleSubscribers(t *testing.T) {
	b := New()
	defer func() { _ = b.Close() }()

	ch1 := b.Subscribe("topic")
	ch2 := b.Subscribe("topic")
	go b.Publish("topic", "hello")

	for _, ch := range []<-chan any{ch1, ch2} {
		select {
		case v := <-ch:
			require.Equal(t, "hello", v)
		case <-time.After(time.Second):
			t.Fatal("某个订阅者未收到事件")
		}
	}
}

// 验证 Unsubscribe 后不再接收事件。
func TestBus_Unsubscribe(t *testing.T) {
	b := New()
	defer func() { _ = b.Close() }()

	ch := b.Subscribe("t")
	b.Unsubscribe("t", ch)
	b.Publish("t", 1)
	// 取消订阅后 channel 已关闭，从中读取应立即得到零值且 ok=false。
	v, ok := <-ch
	require.False(t, ok)
	require.Nil(t, v)
}

// 验证 Close 幂等且后续 Publish 不 panic。
func TestBus_CloseIsIdempotent(t *testing.T) {
	b := New()
	require.NoError(t, b.Close())
	require.NoError(t, b.Close())
	require.NotPanics(t, func() { b.Publish("t", 1) })
}

// 验证订阅者消费慢时 Publish 不阻塞（丢弃策略）。
func TestBus_PublishNonBlockingOnSlowSubscriber(t *testing.T) {
	b := New()
	defer func() { _ = b.Close() }()
	_ = b.Subscribe("t") // 不消费

	done := make(chan struct{})
	go func() {
		// 缓冲 64，多发 200 条不应阻塞
		for i := 0; i < 200; i++ {
			b.Publish("t", i)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish 被阻塞")
	}
}
