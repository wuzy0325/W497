package testtask

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"w497/desktop-wails/core/pid"
	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"
)

// 设备默认 ID 常量。
const (
	EnvDeviceID      = "env-1"
	PressureDeviceID = "dp-1"
	InverterDeviceID = "inv-1"
	MotionDeviceID   = "motion-1"
	DUTDeviceID      = "dut-1"
)

// DeviceLookup 设备查找接口，供用例层通过 ID 获取设备。
//
// 实现方通常为 adapters 层的 device.Manager。
type DeviceLookup interface {
	Get(id string) (ports.IDevice, bool)
}

// Deps 测试任务用例所需的外部依赖。
type Deps struct {
	Tasks   ports.ITaskRepository
	Points  ports.IPointResultRepository
	Samples ports.ISampleRepository
	Events  ports.IEventLogRepository
	Devices DeviceLookup
	Bus     ports.IEventBus
	Logger  ports.ILogger
}

// Runner 测试任务执行器。
//
// 在独立 goroutine 中运行，管理点位执行状态机：
//   - 打开设备订阅 → 启动 PID 循环 → 逐点执行 → 完成
type Runner struct {
	deps Deps

	task        *domaintest.Task
	cfg         domaintest.TaskConfig
	snapshot    *Snapshot
	pidLoop     *PIDLoop
	taskStarted time.Time

	// 设备订阅通道
	subs []<-chan ports.Reading

	// subWg 等待所有 forwardReadings goroutine 退出，避免 Runner 返回后 goroutine 仍引用 snapshot。
	// subCancel 用于 closeSubscriptions 主动取消订阅 context，不依赖 run 的 ctx cancel（defer 顺序原因）。
	subWg     sync.WaitGroup
	subCancel context.CancelFunc

	cancel context.CancelFunc
}

// newRunner 构造 Runner。
func newRunner(deps Deps, task *domaintest.Task, cfg domaintest.TaskConfig) *Runner {
	return &Runner{
		deps:     deps,
		task:     task,
		cfg:      cfg,
		snapshot: &Snapshot{},
	}
}

// run 在主 goroutine 中执行完整的测试流程。
func (r *Runner) run(parentCtx context.Context) {
	ctx, cancel := context.WithCancel(parentCtx)
	r.cancel = cancel
	defer cancel()

	r.emitEvent("任务启动", nil)

	// 打开设备订阅
	r.openSubscriptions(ctx)
	defer r.closeSubscriptions()

	r.taskStarted = time.Now()
	r.task.Status = domaintest.TaskStatusRunning
	r.task.StartAt = &r.taskStarted
	if r.deps.Tasks != nil {
		_ = r.deps.Tasks.Save(ctx, r.task)
	}
	r.publishProgress("running", 0, "任务开始执行")

	// 获取设备引用
	//
	// 架构说明（已知问题 #7）：当前 Runner 通过 device.Manager 获取 motion-1 设备下发命令与读取状态，
	// 而 UI 通过 MotionService.MotionMoveTo 操作的是 MotionManager 管理的控制器实例。
	// 两条路径操作不同的控制器实例，UI 手动移动不会更新 Runner 看到的角度，反之亦然。
	// 临时方案：Runner 在 device.Manager 路径内自洽（命令下发与状态读取一致）。
	// 后续重构方向：统一为 MotionManager 单一入口，Runner 通过 MotionCommander 接口下发命令、
	// 通过订阅 motion.status 事件读取状态。
	var inv, motion ports.IDevice
	var invOk, motionOk bool
	if r.deps.Devices != nil {
		inv, invOk = r.deps.Devices.Get(InverterDeviceID)
		motion, motionOk = r.deps.Devices.Get(MotionDeviceID)
	}

	if !invOk || !motionOk {
		r.failTask(ctx, "设备未注册")
		return
	}

	// 启动 PID 控制循环
	r.pidLoop = NewPIDLoop(
		pid.Config{
			Kp: r.cfg.PIDKp, Ki: r.cfg.PIDKi, Kd: r.cfg.PIDKd,
			OutMin: 0, OutMax: 50,
		},
		inv, r.snapshot, r.deps.Bus, r.cfg.TargetVelocity,
	)
	go r.pidLoop.Run(ctx)

	// 逐个执行点位
	var allResults []domaintest.PointResult

	for i, point := range r.task.Points {
		select {
		case <-ctx.Done():
			r.abortTask(ctx, "任务被中止")
			return
		default:
		}

		r.task.Points[i].Stage = domaintest.PointStageMoving
		r.publishProgress("running", i, fmt.Sprintf("移动到角度 %.1f°", point.AngleDeg))

		// 运动到位
		// 命令参数：axis=1（X 轴，旋转轴），position=目标角度（度）。
		// axis 编码：1=X, 2=Y, 3=Z, 4=U（见 motion/driver.go WriteOnce 注释）。
		_ = motion.Write(ctx, ports.Command{
			Name: "move_to",
			Params: map[string]float64{
				"axis":     1,
				"position": point.AngleDeg,
			},
		})

		if err := r.waitMotionArrived(ctx, point.AngleDeg); err != nil {
			r.emitEvent("运动到位失败", map[string]any{"angle": point.AngleDeg, "error": err.Error()})
			continue
		}

		// 等待稳态
		r.task.Points[i].Stage = domaintest.PointStageWaitingStable
		r.publishProgress("running", i, "等待稳态")

		stableState, err := r.waitStable(ctx, r.cfg.TargetVelocity)
		if err != nil {
			r.emitEvent("点位稳态超时", map[string]any{"angle": point.AngleDeg, "state": stableState})
		}

		// 采样
		r.task.Points[i].Stage = domaintest.PointStageSampling
		r.publishProgress("running", i, "采样中")

		samples := r.collectSamples(ctx, r.cfg.SampleWindow)

		// 统计结果
		result, buildErr := domaintest.BuildPointResult(
			r.task.ID, r.task.Points[i], samples, stableState, r.cfg.PassThreshold,
		)
		if buildErr != nil {
			r.emitEvent("构建点位结果失败", map[string]any{"angle": point.AngleDeg, "error": buildErr.Error()})
			continue
		}

		// 保存结果
		var pointResultID int64
		if r.deps.Points != nil {
			var saveErr error
			pointResultID, saveErr = r.deps.Points.Save(ctx, r.task.ID, result)
			if saveErr == nil && len(samples) > 0 && r.deps.Samples != nil {
				if err := r.deps.Samples.SaveBatch(ctx, pointResultID, samples); err != nil {
					r.emitEvent("保存采样数据失败", map[string]any{"point_result_id": pointResultID, "error": err.Error()})
				}
			}
		}

		r.task.Points[i].Result = &result
		r.task.Points[i].Stage = domaintest.PointStageCompleted
		allResults = append(allResults, result)

		r.emitEvent("点位完成", map[string]any{
			"angle": point.AngleDeg,
			"dev":   result.DevAbs,
			"pass":  result.Passed,
		})
	}

	// 完成任务
	r.completeTask(ctx, allResults)
}

func (r *Runner) openSubscriptions(ctx context.Context) {
	if r.deps.Devices == nil {
		return
	}
	// 创建独立的子 context，使 closeSubscriptions 能主动取消订阅，
	// 不依赖 run 的 ctx cancel（defer 顺序：closeSubscriptions 先于 cancel 执行）。
	subCtx, subCancel := context.WithCancel(ctx)
	r.subCancel = subCancel
	ids := []string{EnvDeviceID, PressureDeviceID, InverterDeviceID, MotionDeviceID, DUTDeviceID}
	for _, id := range ids {
		d, ok := r.deps.Devices.Get(id)
		if !ok {
			continue
		}
		ch := d.Subscribe()
		r.subs = append(r.subs, ch)
		// 通过 WaitGroup 跟踪 forwardReadings goroutine，确保 closeSubscriptions 能等待全部退出。
		r.subWg.Add(1)
		go func() {
			defer r.subWg.Done()
			r.forwardReadings(subCtx, ch)
		}()
	}
}

func (r *Runner) closeSubscriptions() {
	// 主动取消订阅 context，触发 forwardReadings 的 ctx.Done 退出。
	if r.subCancel != nil {
		r.subCancel()
	}
	r.subs = nil
	// 等待所有 forwardReadings goroutine 退出，避免 Runner 返回后 goroutine 仍引用 snapshot。
	r.subWg.Wait()
}

func (r *Runner) forwardReadings(ctx context.Context, ch <-chan ports.Reading) {
	for {
		select {
		case <-ctx.Done():
			return
		case reading, ok := <-ch:
			if !ok {
				return
			}
			r.snapshot.Apply(reading)
		}
	}
}

func (r *Runner) waitMotionArrived(ctx context.Context, targetAngle float64) error {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	timeout := time.After(10 * time.Second)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			return fmt.Errorf("运动到位超时: target=%.1f", targetAngle)
		case <-ticker.C:
			cur := r.snapshot.Current()
			if math.Abs(cur.Angle-targetAngle) < 1.0 {
				return nil
			}
		}
	}
}

func (r *Runner) waitStable(ctx context.Context, target float64) (string, error) {
	keepTicker := time.NewTicker(50 * time.Millisecond)
	defer keepTicker.Stop()

	timeout := time.After(r.cfg.StableTimeout)

	var stableDuration time.Duration
	checkStart := time.Now()

	for {
		select {
		case <-ctx.Done():
			return "error", ctx.Err()
		case <-timeout:
			return "timeout", fmt.Errorf("稳态等待超时")
		case <-keepTicker.C:
			cur := r.snapshot.Current()
			dev := math.Abs(cur.VCalc - target)
			if dev <= r.cfg.StableEps {
				stableDuration = time.Since(checkStart)
				if stableDuration >= r.cfg.StableKeep {
					return "stable", nil
				}
			} else {
				checkStart = time.Now()
			}
		}
	}
}

func (r *Runner) collectSamples(ctx context.Context, window time.Duration) []domaintest.Sample {
	deadline := time.Now().Add(window)
	var samples []domaintest.Sample

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return samples
		default:
			s := r.snapshot.ToSample()
			samples = append(samples, s)
			time.Sleep(50 * time.Millisecond)
		}
	}
	return samples
}

func (r *Runner) completeTask(ctx context.Context, results []domaintest.PointResult) {
	r.task.Status = domaintest.TaskStatusCompleted
	now := time.Now()
	r.task.EndAt = &now

	allPassed := true
	for _, res := range results {
		if !res.Passed {
			allPassed = false
			break
		}
	}
	if allPassed {
		r.task.Conclusion = "pass"
	} else {
		r.task.Conclusion = "fail"
	}

	if r.deps.Tasks != nil {
		_ = r.deps.Tasks.Save(ctx, r.task)
	}
	r.publishProgress("completed", len(r.task.Points), "任务完成")

	r.emitEvent("任务完成", map[string]any{
		"conclusion": r.task.Conclusion,
		"points":     len(results),
	})
}

func (r *Runner) failTask(ctx context.Context, reason string) {
	r.task.Status = domaintest.TaskStatusFailed
	now := time.Now()
	r.task.EndAt = &now
	r.task.Conclusion = "fail"
	if r.deps.Tasks != nil {
		_ = r.deps.Tasks.Save(ctx, r.task)
	}
	r.publishProgress("failed", 0, reason)
	r.emitEvent("任务失败", map[string]any{"reason": reason})
}

func (r *Runner) abortTask(ctx context.Context, reason string) {
	r.task.Status = domaintest.TaskStatusAborted
	now := time.Now()
	r.task.EndAt = &now
	if r.deps.Tasks != nil {
		_ = r.deps.Tasks.Save(ctx, r.task)
	}
	r.publishProgress("aborted", len(r.task.Points), reason)
	r.emitEvent("任务中止", map[string]any{"reason": reason})
}

func (r *Runner) publishProgress(status string, currentIndex int, message string) {
	if r.deps.Bus == nil {
		return
	}
	total := len(r.task.Points)
	percent := 0.0
	if total > 0 {
		percent = float64(currentIndex) / float64(total) * 100
	}

	stage := ""
	currentAngle := 0.0
	if currentIndex < len(r.task.Points) {
		stage = string(r.task.Points[currentIndex].Stage)
		currentAngle = r.task.Points[currentIndex].AngleDeg
	}

	r.deps.Bus.Publish("task.progress", ProgressDTO{
		TaskID:         r.task.ID,
		Status:         status,
		Stage:          stage,
		CurrentIndex:   currentIndex,
		Total:          total,
		Percent:        percent,
		Message:        message,
		CurrentAngle:   currentAngle,
		TargetVelocity: r.cfg.TargetVelocity,
	})
}

func (r *Runner) emitEvent(message string, detail map[string]any) {
	// 入口统一取时间戳，保证 WS 推送与 DB 落库时间一致，便于事件排序。
	now := time.Now()

	// 序列化 detail 为 JSON 字符串，供 Events 仓储持久化（DB 列 detail_json）。
	// 序列化失败时回退为空字符串，不影响事件主流程。
	detailJSON := ""
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			detailJSON = string(b)
		}
	}

	// Bus 推送与 Events 持久化是独立依赖，分别判断：
	// 避免 Bus 为 nil 时事件也不落库（两个职责不应耦合）。
	if r.deps.Bus != nil {
		r.deps.Bus.Publish("event.log", map[string]any{
			"ts":      now.Format(time.RFC3339Nano),
			"source":  "testtask",
			"level":   "info",
			"message": message,
			"detail":  detail,
		})
	}

	if r.deps.Events != nil {
		_ = r.deps.Events.Save(context.Background(), ports.EventLogRecord{
			Timestamp:  now,
			Source:     "testtask",
			Level:      "info",
			Message:    message,
			DetailJSON: detailJSON,
		})
	}
}
