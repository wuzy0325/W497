package testtask

import (
	"context"
	"time"

	"w497/desktop-wails/core/pid"
	"w497/desktop-wails/ports"
)

type PIDLoopConfig struct {
	Inverter ports.IDevice
	Snapshot *Snapshot
	Bus      ports.IEventBus
	Target   float64
	Kp       float64
	Ki       float64
	Kd       float64
	MinFreq  float64
	MaxFreq  float64
	Period   time.Duration
}

type PIDLoop struct {
	cfg        PIDLoopConfig
	controller *pid.Controller
}

func NewPIDLoop(cfg PIDLoopConfig) *PIDLoop {
	if cfg.Period <= 0 {
		cfg.Period = 100 * time.Millisecond
	}
	if cfg.MaxFreq == 0 {
		cfg.MaxFreq = 50
	}
	return &PIDLoop{cfg: cfg, controller: pid.NewController(pid.Config{Kp: cfg.Kp, Ki: cfg.Ki, Kd: cfg.Kd, OutMin: cfg.MinFreq, OutMax: cfg.MaxFreq})}
}

func (l *PIDLoop) Run(ctx context.Context) {
	ticker := time.NewTicker(l.cfg.Period)
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			_ = l.Stop(context.Background())
			return
		case <-ticker.C:
			now := time.Now()
			snapshot := l.cfg.Snapshot.Current()
			out := l.controller.Compute(l.cfg.Target, snapshot.VCalc, now.Sub(last))
			last = now
			_ = l.cfg.Inverter.Write(ctx, ports.Command{Name: "set_freq", Params: map[string]float64{"value": out}})
			if l.cfg.Bus != nil {
				l.cfg.Bus.Publish("pid.debug", map[string]any{"setpoint": l.cfg.Target, "feedback": snapshot.VCalc, "error": l.cfg.Target - snapshot.VCalc, "output": out, "freq": out})
			}
		}
	}
}

func (l *PIDLoop) Stop(ctx context.Context) error {
	if l.cfg.Inverter == nil {
		return nil
	}
	return l.cfg.Inverter.Write(ctx, ports.Command{Name: "stop", Params: map[string]float64{}})
}
