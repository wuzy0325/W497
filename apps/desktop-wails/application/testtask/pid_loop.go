package testtask

import (
	"context"
	"sync"
	"time"

	"w497/desktop-wails/core/pid"
	"w497/desktop-wails/ports"
)

const (
	// defaultPIDPeriod PID 默认控制周期（500ms → 2Hz）。
	// 取 PLC 侧建议的上位机读写周期 500ms，避免 10Hz 写入超过链路能力。
	defaultPIDPeriod = 500 * time.Millisecond
	// defaultMinFreq 变频器最小输出频率（Hz）。
	defaultMinFreq = 0
	// defaultMaxFreq 变频器最大输出频率（Hz）。
	defaultMaxFreq = 50
)

// PIDLoop PID 控制循环。
//
// 以固定周期（默认 100ms）从 Snapshot 获取 v_calc 作为反馈，
// 调用 PID Compute 计算输出频率并下发到变频器。
//
// 控制模式（FR-INV-04/05）：
//   - "auto"  ：使用 PID 闭环计算输出
//   - "manual"：直接下发 manualOutput（频率 Hz）
type PIDLoop struct {
	controller *pid.Controller
	inverter   ports.IDevice
	snapshot   *Snapshot
	bus        ports.IEventBus

	mu           sync.Mutex
	target       float64
	mode         string  // "auto" 或 "manual"
	manualOutput float64 // 手动模式下的固定输出（Hz）

	minFreq float64
	maxFreq float64
	period  time.Duration
}

// NewPIDLoop 构造 PID 控制循环。
func NewPIDLoop(cfg pid.Config, inverter ports.IDevice, snapshot *Snapshot, bus ports.IEventBus, target float64) *PIDLoop {
	if cfg.Kp == 0 && cfg.Ki == 0 && cfg.Kd == 0 {
		cfg.Kp = 3.0
		cfg.Ki = 0.5
		cfg.Kd = 0.1
	}
	return &PIDLoop{
		controller: pid.NewController(cfg),
		inverter:   inverter,
		snapshot:   snapshot,
		bus:        bus,
		target:     target,
		mode:       "auto",
		minFreq:    defaultMinFreq,
		maxFreq:    defaultMaxFreq,
		period:     defaultPIDPeriod,
	}
}

// SetGains 在线调整 PID 三项增益（FR-PID-03）。
//
// 立即生效；保留当前积分项，避免切换瞬间出现阶跃。
func (l *PIDLoop) SetGains(kp, ki, kd float64) {
	l.controller.Tune(kp, ki, kd)
}

// SetMode 切换 auto / manual（FR-INV-04/05）。
//
// 切换到手动时记录 manualOutput；切换回自动时复位 PID 积分项防止跳变。
func (l *PIDLoop) SetMode(mode string, manualOutput float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if mode != "manual" {
		mode = "auto"
	}
	if l.mode != mode && mode == "auto" {
		l.controller.Reset()
	}
	l.mode = mode
	l.manualOutput = manualOutput
}

// SetTarget 在线修改给定值。
func (l *PIDLoop) SetTarget(v float64) {
	l.mu.Lock()
	l.target = v
	l.mu.Unlock()
}

// modeSnapshot 取当前 mode/target/manualOutput 的一致快照，避免 Run 中持锁过久。
func (l *PIDLoop) modeSnapshot() (mode string, target, manual float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.mode, l.target, l.manualOutput
}

// Run 启动 PID 控制循环，直到 ctx 被取消。
func (l *PIDLoop) Run(ctx context.Context) {
	ticker := time.NewTicker(l.period)
	defer ticker.Stop()

	lastTime := time.Now()

	for {
		select {
		case <-ctx.Done():
			_ = l.stop()
			return
		case now := <-ticker.C:
			dt := now.Sub(lastTime)
			lastTime = now

			cur := l.snapshot.Current()
			feedback := cur.VCalc

			mode, target, manual := l.modeSnapshot()
			var output float64
			if mode == "manual" {
				// 手动模式：直接下发用户设定的频率
				output = manual
			} else {
				output = l.controller.Compute(target, feedback, dt)
			}

			// clamp 到频率范围
			if output < l.minFreq {
				output = l.minFreq
			} else if output > l.maxFreq {
				output = l.maxFreq
			}

			if err := l.inverter.Write(ctx, ports.Command{
				Name:   "set_freq",
				Params: map[string]float64{"value": output},
			}); err != nil {
				// 写失败不得静默忽略：停止调频、请求停机并记事件，
				// 避免链路异常时持续下发无效频率。
				if l.bus != nil {
					l.bus.Publish("event.log", map[string]any{
						"ts":      time.Now().Format(time.RFC3339Nano),
						"source":  "testtask",
						"level":   "error",
						"message": "PID 频率下发失败，已停止调频并请求停机",
						"detail":  map[string]any{"error": err.Error(), "output_hz": output},
					})
				}
				_ = l.stop()
				return
			}

			if l.bus != nil {
				l.bus.Publish("pid.debug", map[string]any{
					"setpoint":  target,
					"feedback":  feedback,
					"error":     target - feedback,
					"output_hz": output,
					"freq":      cur.Freq,
					"mode":      mode,
				})
				l.bus.Publish("metric.update", map[string]any{
					"fields": map[string]float64{
						"v_target": target,
						"v_calc":   feedback,
						"v_dut":    cur.VDUT,
						"freq":     cur.Freq,
						"delta_p":  cur.DeltaP,
						"angle":    cur.Angle,
					},
				})
			}
		}
	}
}

func (l *PIDLoop) stop() error {
	return l.inverter.Write(context.Background(), ports.Command{Name: "stop"})
}
