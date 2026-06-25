package testtask

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	domaintest "w497/desktop-wails/core/test"
)

var ErrTaskRunning = errors.New("已有测试任务正在运行")

type UseCase struct {
	deps Deps
	mu   sync.Mutex

	runner   *Runner
	progress ProgressDTO
}

func NewUseCase(deps Deps) *UseCase {
	return &UseCase{deps: deps}
}

func (u *UseCase) Start(ctx context.Context, req StartTaskRequest) (StartTaskResponse, error) {
	u.mu.Lock()
	if u.runner != nil && u.runner.IsRunning() {
		u.mu.Unlock()
		return StartTaskResponse{}, ErrTaskRunning
	}
	taskID := fmt.Sprintf("task-%d", time.Now().UnixNano())
	code := fmt.Sprintf("T%s", time.Now().Format("20060102150405"))
	cfg := domaintest.TaskConfig{TargetVelocity: req.TargetVelocity, StableEps: req.StableEps, StableKeep: seconds(req.StableKeepS), StableTimeout: seconds(req.StableTimeoutS), SampleWindow: seconds(req.SampleWindowS), PassThreshold: req.PassThreshold, RadiusM: req.RadiusM, PIDKp: req.PIDKp, PIDKi: req.PIDKi, PIDKd: req.PIDKd}
	task, err := domaintest.NewTask(taskID, code, req.Name, req.Operator, req.DUTSN, cfg, req.Points, time.Now())
	if err != nil {
		u.mu.Unlock()
		return StartTaskResponse{}, err
	}
	if err := u.deps.Tasks.Save(ctx, task); err != nil {
		u.mu.Unlock()
		return StartTaskResponse{}, err
	}
	runnerCtx, cancel := context.WithCancel(context.Background())
	runner := NewRunner(u.deps, task, cancel, u.setProgress)
	u.runner = runner
	u.progress = ProgressDTO{TaskID: task.ID, Status: string(task.Status), Stage: string(domaintest.PointStagePending), Total: len(task.Points), TargetVelocity: task.Config.TargetVelocity}
	u.mu.Unlock()
	go runner.Run(runnerCtx)
	return StartTaskResponse{TaskID: task.ID, Code: task.Code}, nil
}

func (u *UseCase) Stop(ctx context.Context) error {
	u.mu.Lock()
	runner := u.runner
	u.mu.Unlock()
	if runner == nil {
		return nil
	}
	runner.Stop(ctx)
	return nil
}

func (u *UseCase) Status() ProgressDTO {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.progress
}

func (u *UseCase) setProgress(progress ProgressDTO) {
	u.mu.Lock()
	u.progress = progress
	u.mu.Unlock()
	if u.deps.Bus != nil {
		u.deps.Bus.Publish("task.progress", progress)
	}
}

func seconds(value float64) time.Duration {
	if value <= 0 {
		return 0
	}
	return time.Duration(value * float64(time.Second))
}
