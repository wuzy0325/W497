package pid

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPID_PureP 验证纯比例项：Kp=2, err=4 → out=8。
func TestPID_PureP_ProducesKpTimesError(t *testing.T) {
	c := NewController(Config{Kp: 2.0, OutMin: -1000, OutMax: 1000})
	out := c.Compute(10, 6, time.Second)
	require.InDelta(t, 8.0, out, 1e-9)
}

// TestPID_OutputClampedMax 验证输出上限：Kp=100, err=10 → 应被限幅为 OutMax=5。
func TestPID_OutputClampedToMax(t *testing.T) {
	c := NewController(Config{Kp: 100, OutMin: -5, OutMax: 5})
	out := c.Compute(10, 0, time.Second)
	require.Equal(t, 5.0, out)
}

// TestPID_OutputClampedMin 验证输出下限。
func TestPID_OutputClampedToMin(t *testing.T) {
	c := NewController(Config{Kp: 100, OutMin: -5, OutMax: 5})
	out := c.Compute(0, 10, time.Second)
	require.Equal(t, -5.0, out)
}

// TestPID_RuntimeTune 验证在线调参立即生效。
func TestPID_RuntimeTune(t *testing.T) {
	c := NewController(Config{Kp: 1, OutMin: -100, OutMax: 100})
	c.Tune(2, 0, 0)
	out := c.Compute(10, 0, time.Second)
	require.InDelta(t, 20.0, out, 1e-9)
}

// TestPID_Reset 验证 Reset 清空积分项。
func TestPID_Reset_ClearsIntegral(t *testing.T) {
	c := NewController(Config{Ki: 1, OutMin: -1000, OutMax: 1000})
	_ = c.Compute(10, 0, time.Second) // 积分累积 10
	c.Reset()
	out := c.Compute(0, 0, time.Second) // 复位后误差为 0，积分应为 0
	require.InDelta(t, 0.0, out, 1e-9)
}

// TestPID_IntegralWindup 验证抗积分饱和：积分项不超过 IntegralMax。
func TestPID_IntegralAntiWindup(t *testing.T) {
	c := NewController(Config{Ki: 1, IntegralMax: 5, IntegralMin: -5, OutMin: -1000, OutMax: 1000})
	for i := 0; i < 100; i++ {
		_ = c.Compute(10, 0, time.Second)
	}
	// 积分项被限制在 5，输出应该 = Ki * 5 = 5
	out := c.Compute(10, 10, time.Second) // err=0，仅有积分项
	require.InDelta(t, 5.0, out, 1e-9)
}

// TestPID_DerivativeFirstCallNoSpike 验证首次调用微分项为 0，避免冲击。
func TestPID_DerivativeFirstCallNoSpike(t *testing.T) {
	c := NewController(Config{Kd: 100, OutMin: -1000, OutMax: 1000})
	out := c.Compute(10, 0, time.Second)
	// 首次调用 hasLast=false，微分项应为 0
	require.InDelta(t, 0.0, out, 1e-9)
}

// TestPID_ZeroDtFallback 验证 dt<=0 使用 1ms 兜底，不应除零 panic。
func TestPID_ZeroDtUsesFallback(t *testing.T) {
	c := NewController(Config{Kp: 1, OutMin: -1000, OutMax: 1000})
	require.NotPanics(t, func() {
		_ = c.Compute(10, 0, 0)
	})
}
