// Package pid 提供位置式 PID 控制器实现。
//
// 设计特性：
//   - 位置式 PID（含 P / I / D 三项）
//   - 输出限幅（OutMin / OutMax）
//   - 抗积分饱和（IntegralMin / IntegralMax）
//   - 支持在线调参（Tune）与复位（Reset）
//   - 线程安全：内部 sync.Mutex，所有公开方法均可在多 goroutine 中调用
//
// 使用约束：
//   - 每个被控对象建议专用一个 Controller 实例；不同被控对象不要共享。
//   - dt（控制周期）单位为秒；建议 100ms（10Hz）。
//   - 输出限幅与积分限幅可在构造时配置，未配置则使用宽松默认值。
package pid

import (
	"sync"
	"time"
)

// Config PID 控制器配置。
type Config struct {
	// Kp / Ki / Kd PID 三项增益。
	Kp float64
	Ki float64
	Kd float64
	// OutMin / OutMax 输出限幅。
	OutMin float64
	OutMax float64
	// IntegralMin / IntegralMax 积分项限幅，用于抗积分饱和。
	// 若两者均为 0，则使用默认值 ±1e6（实际上不限制）。
	IntegralMin float64
	IntegralMax float64
}

// Controller PID 控制器。
//
// 字段不可直接访问，必须通过公开方法操作以保证并发安全。
type Controller struct {
	mu       sync.Mutex
	cfg      Config
	integral float64
	lastErr  float64
	hasLast  bool
}

// NewController 构造 PID 控制器。
//
// 若 cfg.IntegralMin/Max 均为 0，则使用默认积分限幅 ±1e6（事实上不限制）。
func NewController(cfg Config) *Controller {
	if cfg.IntegralMin == 0 && cfg.IntegralMax == 0 {
		cfg.IntegralMin = -1e6
		cfg.IntegralMax = 1e6
	}
	return &Controller{cfg: cfg}
}

// Tune 在线修改 PID 三项增益，立即生效。
func (c *Controller) Tune(kp, ki, kd float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg.Kp = kp
	c.cfg.Ki = ki
	c.cfg.Kd = kd
}

// Reset 复位积分项与上一次误差，常用于切换手动/自动模式时。
func (c *Controller) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.integral = 0
	c.lastErr = 0
	c.hasLast = false
}

// Compute 计算一次控制输出。
//
// 参数：
//
//	setpoint : 给定值（如目标速度）
//	feedback : 反馈值（如计算速度）
//	dt       : 自上次调用以来的时间间隔
//
// 返回：经过限幅后的输出值（如变频器频率）。
//
// 当 dt ≤ 0 时使用 1ms 兜底，避免除零异常。
func (c *Controller) Compute(setpoint, feedback float64, dt time.Duration) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	sec := dt.Seconds()
	if sec <= 0 {
		sec = 1e-3
	}

	// 当前误差
	err := setpoint - feedback

	// 积分项 + 抗饱和限幅
	c.integral += err * sec
	if c.integral > c.cfg.IntegralMax {
		c.integral = c.cfg.IntegralMax
	} else if c.integral < c.cfg.IntegralMin {
		c.integral = c.cfg.IntegralMin
	}

	// 微分项：首次调用无前次误差，导数视为 0
	var deriv float64
	if c.hasLast {
		deriv = (err - c.lastErr) / sec
	}
	c.lastErr = err
	c.hasLast = true

	// 加权求和
	out := c.cfg.Kp*err + c.cfg.Ki*c.integral + c.cfg.Kd*deriv

	// 输出限幅
	if out > c.cfg.OutMax {
		out = c.cfg.OutMax
	} else if out < c.cfg.OutMin {
		out = c.cfg.OutMin
	}
	return out
}
