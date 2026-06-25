package test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDisplacement_ConvertsAngleToArcLength(t *testing.T) {
	require.InDelta(t, 0.5*3.141592653589793/2, Displacement(90, 0.5), 0.000001)
}

func TestNewTask_RejectsEmptyPoints(t *testing.T) {
	_, err := NewTask("task-1", "T-001", "空点位", "张三", "DUT-001", TaskConfig{}, nil, time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC))
	require.Error(t, err)
}

func TestNewTask_RejectsNegativeAngle(t *testing.T) {
	_, err := NewTask("task-1", "T-001", "负角度", "张三", "DUT-001", TaskConfig{}, []float64{0, -1}, time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC))
	require.Error(t, err)
}

func TestNewTask_BuildsPointsAndAppliesDefaults(t *testing.T) {
	now := time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC)
	task, err := NewTask("task-1", "T-001", "Mock 测试", "张三", "DUT-001", TaskConfig{TargetVelocity: 5, RadiusM: 0.5}, []float64{0, 45, 90}, now)
	require.NoError(t, err)
	require.Equal(t, "task-1", task.ID)
	require.Equal(t, TaskStatusPending, task.Status)
	require.Equal(t, now, task.CreatedAt)
	require.Len(t, task.Points, 3)
	require.Equal(t, 2, task.Points[2].Index)
	require.Equal(t, 90.0, task.Points[2].AngleDeg)
	require.InDelta(t, 0.5*3.141592653589793/2, task.Points[2].DisplacementM, 0.000001)
	require.Equal(t, PointStagePending, task.Points[2].Stage)
	require.Equal(t, 3*time.Second, task.Config.StableKeep)
	require.Equal(t, 30*time.Second, task.Config.StableTimeout)
	require.Equal(t, 10*time.Second, task.Config.SampleWindow)
	require.Equal(t, 0.05, task.Config.StableEps)
	require.Equal(t, 0.1, task.Config.PassThreshold)
}
