package testtask

import (
	"context"
	"fmt"
	"sync"
	"time"

	domaintest "w497/desktop-wails/core/test"
)

// UseCase 测试任务用例层入口。
//
// 封装单任务运行约束：
//   - 同时最多一个任务在运行
//   - Start/Stop/Status 为线程安全
//   - Runner 在独立 goroutine 中执行
type UseCase struct {
	deps Deps
	mu   sync.Mutex

	runner   *Runner
	cancel   context.CancelFunc
	taskID   string
	taskCode string

	lastProgress ProgressDTO
}

// NewUseCase 构造测试任务用例。
func NewUseCase(deps Deps) *UseCase {
	return &UseCase{
		deps: deps,
		lastProgress: ProgressDTO{Status: "idle"},
	}
}

// Start 启动新测试任务。
//
// 若已有任务在运行则返回错误。
func (u *UseCase) Start(ctx context.Context, req StartTaskRequest) (StartTaskResponse, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.runner != nil {
		return StartTaskResponse{}, fmt.Errorf("已有测试任务在运行 (id=%s)", u.taskID)
	}

	if len(req.Points) == 0 {
		return StartTaskResponse{}, fmt.Errorf("点位列表不能为空")
	}

	// 填充默认值
	cfg := domaintest.ApplyDefaults(domaintest.TaskConfig{
		TargetVelocity: req.TargetVelocity,
		StableEps:      req.StableEps,
		StableKeep:     secondsToDuration(req.StableKeepS, 3),
		StableTimeout:  secondsToDuration(req.StableTimeoutS, 30),
		SampleWindow:   secondsToDuration(req.SampleWindowS, 10),
		PassThreshold:  req.PassThreshold,
		RadiusM:        req.RadiusM,
		PIDKp:          req.PIDKp,
		PIDKi:          req.PIDKi,
		PIDKd:          req.PIDKd,
	})

	taskID := fmt.Sprintf("TASK-%d", time.Now().UnixMilli())
	taskCode := taskID

	task, err := domaintest.NewTask(taskID, taskCode, req.Name, req.Operator, req.DUTSN, cfg, req.Points, time.Now())
	if err != nil {
		return StartTaskResponse{}, fmt.Errorf("创建任务失败: %w", err)
	}

	// 保存初始状态
	if u.deps.Tasks != nil {
		if err := u.deps.Tasks.Save(ctx, task); err != nil {
			return StartTaskResponse{}, fmt.Errorf("保存任务失败: %w", err)
		}
	}

	childCtx, cancel := context.WithCancel(ctx)
	runner := newRunner(u.deps, task, cfg)

	u.runner = runner
	u.cancel = cancel
	u.taskID = task.ID
	u.taskCode = task.Code

	// 启动 Runner goroutine
	go func() {
		runner.run(childCtx)
		u.mu.Lock()
		u.runner = nil
		u.cancel = nil
		u.lastProgress = ProgressDTO{Status: string(task.Status)}
		u.mu.Unlock()
	}()

	return StartTaskResponse{TaskID: task.ID, Code: task.Code}, nil
}

// Stop 停止当前运行的任务。
func (u *UseCase) Stop() error {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.cancel == nil {
		return fmt.Errorf("当前没有运行中的任务")
	}
	u.cancel()
	return nil
}

// Status 返回当前任务进度。
func (u *UseCase) Status() ProgressDTO {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.runner == nil {
		return u.lastProgress
	}
	return ProgressDTO{
		TaskID:  u.taskID,
		Status:  "running",
		Message: "测试执行中",
	}
}

// SetPidGains 在线调整 PID 参数（FR-PID-03）。
//
// 仅在有任务运行时生效；无任务运行时直接返回 nil
// 以便前端的"应用 PID"按钮在调试阶段不报错（参数仍由 StartTaskRequest 注入）。
func (u *UseCase) SetPidGains(kp, ki, kd float64) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.runner == nil || u.runner.pidLoop == nil {
		return nil
	}
	u.runner.pidLoop.SetGains(kp, ki, kd)
	return nil
}

// SetControlMode 切换控制模式（FR-INV-04/05）。
//
// mode 仅接受 "auto" / "manual"，其它值会被规范化为 "auto"。
// manualOutput 为 mode="manual" 时下发到变频器的频率（Hz）。
func (u *UseCase) SetControlMode(mode string, manualOutput float64) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.runner == nil || u.runner.pidLoop == nil {
		return fmt.Errorf("当前没有运行中的任务，无法切换控制模式")
	}
	u.runner.pidLoop.SetMode(mode, manualOutput)
	return nil
}

// secondsToDuration 将秒数转换为 time.Duration。
// 若 secs <= 0 则使用 defaultSecs 秒。
func secondsToDuration(secs float64, defaultSecs float64) time.Duration {
	if secs <= 0 {
		secs = defaultSecs
	}
	return time.Duration(secs * float64(time.Second))
}
