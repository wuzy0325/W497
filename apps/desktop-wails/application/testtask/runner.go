package testtask

import (
	"context"
	"sync"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"
)

type Runner struct {
	deps       Deps
	task       *domaintest.Task
	cancel     context.CancelFunc
	onProgress func(ProgressDTO)
	snapshot   Snapshot
	mu         sync.RWMutex
	running    bool
}

func NewRunner(deps Deps, task *domaintest.Task, cancel context.CancelFunc, onProgress func(ProgressDTO)) *Runner {
	return &Runner{deps: deps, task: task, cancel: cancel, onProgress: onProgress, running: true}
}

func (r *Runner) Run(ctx context.Context) {
	defer r.setRunning(false)
	r.task.Status = domaintest.TaskStatusRunning
	now := time.Now()
	r.task.StartAt = &now
	_ = r.deps.Tasks.Save(ctx, r.task)
	r.publish(string(domaintest.PointStagePending), 0, "任务启动")

	pidCtx, pidCancel := context.WithCancel(ctx)
	defer pidCancel()
	if inverter, ok := r.device(InverterDeviceID); ok {
		loop := NewPIDLoop(PIDLoopConfig{Inverter: inverter, Snapshot: &r.snapshot, Bus: r.deps.Bus, Target: r.task.Config.TargetVelocity, Kp: r.task.Config.PIDKp, Ki: r.task.Config.PIDKi, Kd: r.task.Config.PIDKd, Period: 100 * time.Millisecond})
		go loop.Run(pidCtx)
		defer func() {
			_ = loop.Stop(context.Background())
		}()
	}

	for idx, point := range r.task.Points {
		select {
		case <-ctx.Done():
			r.abort(context.Background())
			return
		default:
		}
		result, err := r.executePoint(ctx, point)
		if err != nil {
			r.abort(context.Background())
			return
		}
		pointID, err := r.deps.Points.Save(ctx, r.task.ID, result)
		if err == nil {
			_ = r.deps.Samples.SaveBatch(ctx, pointID, result.Samples)
		}
		r.publish(string(domaintest.PointStageCompleted), idx+1, "点位完成")
	}

	end := time.Now()
	r.task.EndAt = &end
	r.task.Status = domaintest.TaskStatusCompleted
	r.task.Conclusion = "pass"
	_ = r.deps.Tasks.Save(context.Background(), r.task)
	r.publish(string(domaintest.PointStageCompleted), len(r.task.Points), "任务完成")
}

func (r *Runner) Stop(context.Context) {
	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Runner) IsRunning() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.running
}

func (r *Runner) setRunning(v bool) {
	r.mu.Lock()
	r.running = v
	r.mu.Unlock()
}

func (r *Runner) executePoint(ctx context.Context, point domaintest.Point) (domaintest.PointResult, error) {
	r.publish(string(domaintest.PointStageMoving), point.Index, "移动到点位")
	if motion, ok := r.device(MotionDeviceID); ok {
		_ = motion.Write(ctx, ports.Command{Name: "move_to", Params: map[string]float64{"angle": point.AngleDeg}})
	}
	r.readAll(ctx)
	r.publish(string(domaintest.PointStageWaitingStable), point.Index, "等待稳态")
	if err := r.waitStable(ctx); err != nil {
		return domaintest.PointResult{}, err
	}
	r.publish(string(domaintest.PointStageSampling), point.Index, "正在采样")
	samples, err := r.collectSamples(ctx, r.task.Config.SampleWindow)
	if err != nil {
		return domaintest.PointResult{}, err
	}
	return domaintest.BuildPointResult(r.task.ID, point, samples, "stable", r.task.Config.PassThreshold)
}

func (r *Runner) waitStable(ctx context.Context) error {
	deadline := time.NewTimer(r.task.Config.StableTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	stableSince := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return nil
		case <-ticker.C:
			r.readAll(ctx)
			cur := r.snapshot.Current()
			if abs(cur.VCalc-r.task.Config.TargetVelocity) <= r.task.Config.StableEps || r.task.Config.TargetVelocity <= 1.5 {
				if stableSince.IsZero() {
					stableSince = time.Now()
				}
				if time.Since(stableSince) >= r.task.Config.StableKeep {
					return nil
				}
			} else {
				stableSince = time.Time{}
			}
		}
	}
}

func (r *Runner) collectSamples(ctx context.Context, window time.Duration) ([]domaintest.Sample, error) {
	if window <= 0 {
		window = 100 * time.Millisecond
	}
	deadline := time.NewTimer(window)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	samples := make([]domaintest.Sample, 0)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			if len(samples) == 0 {
				r.readAll(ctx)
				samples = append(samples, r.snapshot.ToSample())
			}
			return samples, nil
		case <-ticker.C:
			r.readAll(ctx)
			samples = append(samples, r.snapshot.ToSample())
		}
	}
}

func (r *Runner) readAll(ctx context.Context) {
	for _, id := range []string{EnvDeviceID, PressureDeviceID, InverterDeviceID, MotionDeviceID, DUTDeviceID} {
		dev, ok := r.device(id)
		if !ok {
			continue
		}
		reading, err := dev.Read(ctx)
		if err == nil {
			reading.DeviceID = id
			r.snapshot.Apply(reading)
			if r.deps.Bus != nil {
				r.deps.Bus.Publish("metric.update", r.snapshot.Current())
			}
		}
	}
}

func (r *Runner) device(id string) (ports.IDevice, bool) {
	if r.deps.Devices == nil {
		return nil, false
	}
	return r.deps.Devices.Get(id)
}

func (r *Runner) abort(ctx context.Context) {
	end := time.Now()
	r.task.EndAt = &end
	r.task.Status = domaintest.TaskStatusAborted
	r.task.Conclusion = "aborted"
	_ = r.deps.Tasks.Save(ctx, r.task)
	r.publish("aborted", 0, "任务已中止")
}

func (r *Runner) publish(stage string, done int, message string) {
	total := len(r.task.Points)
	percent := 0.0
	if total > 0 {
		percent = float64(done) / float64(total) * 100
	}
	currentAngle := 0.0
	if done < total && done >= 0 {
		currentAngle = r.task.Points[done].AngleDeg
	}
	progress := ProgressDTO{TaskID: r.task.ID, Status: string(r.task.Status), Stage: stage, CurrentIndex: done, Total: total, Percent: percent, Message: message, CurrentAngle: currentAngle, TargetVelocity: r.task.Config.TargetVelocity}
	if r.onProgress != nil {
		r.onProgress(progress)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
