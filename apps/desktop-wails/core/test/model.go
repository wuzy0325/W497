package test

import (
	"errors"
	"math"
	"time"
)

var (
	// ErrEmptyPoints 表示测试任务没有任何点位。
	ErrEmptyPoints = errors.New("测试任务至少需要一个点位")
	// ErrInvalidAngle 表示点位角度不合法。
	ErrInvalidAngle = errors.New("点位角度必须大于等于 0")
)

type TaskStatus string

const (
	// TaskStatusPending 表示任务已创建但尚未运行。
	TaskStatusPending TaskStatus = "pending"
	// TaskStatusRunning 表示任务正在运行。
	TaskStatusRunning TaskStatus = "running"
	// TaskStatusPaused 表示任务暂停。
	TaskStatusPaused TaskStatus = "paused"
	// TaskStatusCompleted 表示任务正常完成。
	TaskStatusCompleted TaskStatus = "completed"
	// TaskStatusAborted 表示任务被用户中止。
	TaskStatusAborted TaskStatus = "aborted"
	// TaskStatusFailed 表示任务异常失败。
	TaskStatusFailed TaskStatus = "failed"
)

type PointStage string

const (
	// PointStagePending 表示点位等待执行。
	PointStagePending PointStage = "pending"
	// PointStageMoving 表示运动轴正在移动到点位。
	PointStageMoving PointStage = "moving"
	// PointStageWaitingStable 表示正在等待风速稳态。
	PointStageWaitingStable PointStage = "waiting_stable"
	// PointStageSampling 表示正在采样。
	PointStageSampling PointStage = "sampling"
	// PointStageCompleted 表示点位已完成。
	PointStageCompleted PointStage = "completed"
	// PointStageSkipped 表示点位被跳过。
	PointStageSkipped PointStage = "skipped"
)

type Sample struct {
	Timestamp time.Time
	DeltaP    float64
	VCalc     float64
	VDUT      float64
	EnvP      float64
	EnvT      float64
	EnvRH     float64
	AngleDeg  float64
}

type Point struct {
	Index         int
	AngleDeg      float64
	DisplacementM float64
	Stage         PointStage
	Result        *PointResult
}

type PointResult struct {
	TaskID        string
	PointIndex    int
	AngleDeg      float64
	DisplacementM float64
	VCalcAvg      float64
	VDUTAvg       float64
	DevAbs        float64
	DevRel        float64
	Stddev        float64
	SampleCount   int
	StableState   string
	Passed        bool
	Samples       []Sample
}

type TaskConfig struct {
	TargetVelocity float64
	StableEps      float64
	StableKeep     time.Duration
	StableTimeout  time.Duration
	SampleWindow   time.Duration
	PassThreshold  float64
	RadiusM        float64
	PIDKp          float64
	PIDKi          float64
	PIDKd          float64
}

type Task struct {
	ID         string
	Code       string
	Name       string
	Operator   string
	DUTSN      string
	Status     TaskStatus
	Conclusion string
	Config     TaskConfig
	Points     []Point
	CreatedAt  time.Time
	StartAt    *time.Time
	EndAt      *time.Time
}

func NewTask(id string, code string, name string, operator string, dutSN string, cfg TaskConfig, angles []float64, now time.Time) (*Task, error) {
	if len(angles) == 0 {
		return nil, ErrEmptyPoints
	}

	cfg = ApplyDefaults(cfg)
	points := make([]Point, 0, len(angles))
	for idx, angle := range angles {
		if angle < 0 {
			return nil, ErrInvalidAngle
		}
		points = append(points, Point{
			Index:         idx,
			AngleDeg:      angle,
			DisplacementM: Displacement(angle, cfg.RadiusM),
			Stage:         PointStagePending,
		})
	}

	return &Task{
		ID:        id,
		Code:      code,
		Name:      name,
		Operator:  operator,
		DUTSN:     dutSN,
		Status:    TaskStatusPending,
		Config:    cfg,
		Points:    points,
		CreatedAt: now,
	}, nil
}

func ApplyDefaults(cfg TaskConfig) TaskConfig {
	if cfg.StableEps == 0 {
		cfg.StableEps = 0.05
	}
	if cfg.StableKeep == 0 {
		cfg.StableKeep = 3 * time.Second
	}
	if cfg.StableTimeout == 0 {
		cfg.StableTimeout = 30 * time.Second
	}
	if cfg.SampleWindow == 0 {
		cfg.SampleWindow = 10 * time.Second
	}
	if cfg.PassThreshold == 0 {
		cfg.PassThreshold = 0.1
	}
	if cfg.RadiusM == 0 {
		cfg.RadiusM = 0.3
	}
	if cfg.PIDKp == 0 {
		cfg.PIDKp = 3
	}
	if cfg.PIDKi == 0 {
		cfg.PIDKi = 0.5
	}
	if cfg.PIDKd == 0 {
		cfg.PIDKd = 0.1
	}
	return cfg
}

func Displacement(angleDeg float64, radiusM float64) float64 {
	return angleDeg * math.Pi / 180 * radiusM
}
