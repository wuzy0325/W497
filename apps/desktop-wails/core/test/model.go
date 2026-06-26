// Package test 提供 W497 测试任务领域模型。
//
// 包含任务（Task）、点位（Point）、采样（Sample）、点位结果（PointResult）
// 等纯领域类型，不依赖任何 I/O 或框架。
//
// 本包是六边形架构中的领域核心层，可被 usecase 和 ports 依赖。
// 禁止 import 任何 adapters 包或框架特定类型。
package test

import (
	"fmt"
	"time"
)

// TaskStatus 测试任务生命周期状态。
type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"   // 等待执行
	TaskStatusRunning   TaskStatus = "running"   // 执行中
	TaskStatusPaused    TaskStatus = "paused"    // 暂停
	TaskStatusCompleted TaskStatus = "completed" // 完成（成功/失败）
	TaskStatusAborted   TaskStatus = "aborted"   // 人工中止
	TaskStatusFailed    TaskStatus = "failed"    // 异常退出
)

// PointStage 单个点位的执行阶段。
type PointStage string

const (
	PointStagePending       PointStage = "pending"        // 未开始
	PointStageMoving        PointStage = "moving"         // 运动轴正在到位
	PointStageWaitingStable PointStage = "waiting_stable" // 等待稳定
	PointStageSampling      PointStage = "sampling"       // 采样中
	PointStageCompleted     PointStage = "completed"      // 完成
	PointStageSkipped       PointStage = "skipped"        // 跳过（超时）
)

// Sample 单帧原始采样数据。
type Sample struct {
	Timestamp time.Time // 采样时间戳
	DeltaP    float64   // 差压（Pa）
	VCalc     float64   // 计算风速（m/s）
	VDUT      float64   // DUT 读风速（m/s）
	EnvP      float64   // 环境大气压（Pa）
	EnvT      float64   // 环境温度（°C）
	EnvRH     float64   // 环境湿度（%RH）
	AngleDeg  float64   // 当前角度（°）
}

// Point 测试任务中的一个点位。
type Point struct {
	Index         int          // 点位序号（从 0 开始）
	AngleDeg      float64      // 角度（°）
	DisplacementM float64      // 弧长位移（m）
	Stage         PointStage   // 当前执行阶段
	Result        *PointResult // 执行结果（完成后设置）
}

// PointResult 单个点位的计算结果。
type PointResult struct {
	TaskID       string    // 所属任务 ID
	PointIndex   int       // 点位序号
	AngleDeg     float64   // 角度（°）
	DisplacementM float64  // 弧长位移（m）
	VCalcAvg     float64   // v_calc 均值（m/s）
	VDUTAvg      float64   // v_dut 均值（m/s）
	DevAbs       float64   // 绝对偏差 |v_dut - v_calc|（m/s）
	DevRel       float64   // 相对偏差 |v_dut - v_calc| / v_calc
	Stddev       float64   // 标准差（m/s）
	SampleCount  int       // 采样数
	StableState  string    // 稳态状态："stable"/"timeout"/"error"
	Passed       bool      // 是否合格
	Samples      []Sample  // 原始采样数据
}

// TaskConfig 测试任务配置参数。
type TaskConfig struct {
	TargetVelocity float64       // 目标风速（m/s）
	StableEps      float64       // 稳态判定阈值（m/s）
	StableKeep     time.Duration // 稳态保持时间
	StableTimeout  time.Duration // 稳态等待超时
	SampleWindow   time.Duration // 采样窗口时间
	PassThreshold  float64       // 合格判定阈值（绝对偏差 m/s）
	RadiusM        float64       // 旋转半径（m）
	PIDKp          float64       // PID Kp
	PIDKi          float64       // PID Ki
	PIDKd          float64       // PID Kd
}

// Task 测试任务聚合根。
type Task struct {
	ID         string       // 任务唯一 ID（UUID）
	Code       string       // 任务编号（人类可读）
	Name       string       // 任务名称
	Operator   string       // 测试操作人
	DUTSN      string       // 被测设备序列号
	Status     TaskStatus   // 任务状态
	Conclusion string       // 结论（pass/fail/unknown）
	Config     TaskConfig   // 任务配置
	Points     []Point      // 点位列表
	CreatedAt  time.Time    // 创建时间
	StartAt    *time.Time   // 开始时间（运行后设置）
	EndAt      *time.Time   // 结束时间（完成后设置）
}

// NewTask 创建新测试任务。
//
// angles 为角度列表（°），每个角度对应一个点位。
// 返回 error 当点位列表为空或角度包含负数。
func NewTask(id, code, name, operator, dutSN string, cfg TaskConfig, angles []float64, now time.Time) (*Task, error) {
	if len(angles) == 0 {
		return nil, fmt.Errorf("点位列表不能为空")
	}
	points := make([]Point, len(angles))
	for i, a := range angles {
		if a < 0 {
			return nil, fmt.Errorf("角度不能为负: %.2f", a)
		}
		points[i] = Point{
			Index:         i,
			AngleDeg:      a,
			DisplacementM: Displacement(a, cfg.RadiusM),
			Stage:         PointStagePending,
		}
	}
	return &Task{
		ID: id, Code: code, Name: name,
		Operator: operator, DUTSN: dutSN,
		Status: TaskStatusPending,
		Config: cfg,
		Points: points,
		CreatedAt: now,
	}, nil
}
