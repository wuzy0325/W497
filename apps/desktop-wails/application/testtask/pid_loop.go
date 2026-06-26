package testtask

import (
	"context"
	"time"

	"w497/desktop-wails/core/pid"
	"w497/desktop-wails/ports"
)

const (
	// defaultPIDPeriod PID 默认控制周期（100ms → 10Hz）。
	defaultPIDPeriod = 100 * time.Millisecond
	// defaultMinFreq 变频器最小输出频率（Hz）。
	defaultMinFreq = 0
	// defaultMaxFreq 变频器最大输出频率（Hz）。
	defaultMaxFreq = 50
)

// PIDLoop PID 控制循环。
//
// 以固定周期（默认 100ms）从 Snapshot 获取 v_calc 作为反馈，
// 调用 PID Compute 计算输出频率并下发到变频器。
type PIDLoop struct {
	controller *pid.Controller
	inverter   ports.IDevice
	snapshot   *Snapshot
	bus        ports.IEventBus
	target    float64
	minFreq   float64
	maxFreq   float64
	period    time.Duration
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
		target:    target,
		minFreq:   defaultMinFreq,
		maxFreq:   defaultMaxFreq,
		period:    defaultPIDPeriod,
	}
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

			output := l.controller.Compute(l.target, feedback, dt)

			// clamp 到频率范围
			if output < l.minFreq {
				output = l.minFreq
			} else if output > l.maxFreq {
				output = l.maxFreq
			}

			_ = l.inverter.Write(ctx, ports.Command{
				Name:   "set_freq",
				Params: map[string]float64{"value": output},
			})

			if l.bus != nil {
				l.bus.Publish("pid.debug", map[string]any{
					"setpoint": l.target,
					"feedback": feedback,
					"error":    l.target - feedback,
					"output":   output,
					"freq":     cur.Freq,
				})
				l.bus.Publish("metric.update", map[string]any{
					"fields": map[string]float64{
						"v_target": l.target,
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
