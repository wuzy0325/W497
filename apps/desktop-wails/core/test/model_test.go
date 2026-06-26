package test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewTask_ValidAngles_Success(t *testing.T) {
	now := time.Now()
	cfg := TaskConfig{
		TargetVelocity: 5.0,
		StableEps:      0.05,
		StableKeep:     3 * time.Second,
		StableTimeout:  30 * time.Second,
		SampleWindow:   10 * time.Second,
		PassThreshold:  0.1,
		RadiusM:        0.3,
		PIDKp:          3.0,
		PIDKi:          0.5,
		PIDKd:          0.1,
	}
	task, err := NewTask("t1", "T001", "测试任务", "张三", "DUT-001", cfg, []float64{0, 15, 30}, now)
	require.NoError(t, err)
	require.Equal(t, "t1", task.ID)
	require.Equal(t, TaskStatusPending, task.Status)
	require.Len(t, task.Points, 3)
	require.Equal(t, 0.0, task.Points[0].AngleDeg)
	require.Equal(t, 15.0, task.Points[1].AngleDeg)
	require.Equal(t, 30.0, task.Points[2].AngleDeg)
	require.Equal(t, now, task.CreatedAt)
	require.Nil(t, task.StartAt)
}

func TestNewTask_EmptyPoints_ReturnsError(t *testing.T) {
	cfg := TaskConfig{TargetVelocity: 5.0, RadiusM: 0.3}
	_, err := NewTask("t1", "T001", "", "张三", "DUT-001", cfg, []float64{}, time.Now())
	require.Error(t, err)
	require.Contains(t, err.Error(), "点位列表不能为空")
}

func TestNewTask_NegativeAngle_ReturnsError(t *testing.T) {
	cfg := TaskConfig{TargetVelocity: 5.0, RadiusM: 0.3}
	_, err := NewTask("t1", "T001", "", "张三", "DUT-001", cfg, []float64{-10, 15}, time.Now())
	require.Error(t, err)
	require.Contains(t, err.Error(), "角度不能为负")
}

func TestDisplacement_CalculatesCorrectly(t *testing.T) {
	// 圆周上角度对应的弧长：s = r * θ(弧度)
	// 15° = π/12 rad, r=0.3m → s=0.3*π/12≈0.0785
	disp := Displacement(15, 0.3)
	require.InDelta(t, 0.0785, disp, 0.001)
}

func TestDisplacement_ZeroAngle_ReturnsZero(t *testing.T) {
	disp := Displacement(0, 0.3)
	require.InDelta(t, 0, disp, 0.001)
}

func TestApplyDefaults_ZeroValues_Filled(t *testing.T) {
	cfg := ApplyDefaults(TaskConfig{TargetVelocity: 5.0})
	require.Equal(t, 0.05, cfg.StableEps)
	require.Equal(t, 3*time.Second, cfg.StableKeep)
	require.Equal(t, 30*time.Second, cfg.StableTimeout)
	require.Equal(t, 10*time.Second, cfg.SampleWindow)
	require.Equal(t, 0.1, cfg.PassThreshold)
	require.Equal(t, 0.3, cfg.RadiusM)
}

func TestApplyDefaults_ProvidedValues_Kept(t *testing.T) {
	cfg := ApplyDefaults(TaskConfig{
		TargetVelocity: 5.0,
		StableKeep:     5 * time.Second,
	})
	require.Equal(t, 5*time.Second, cfg.StableKeep)
	require.Equal(t, 0.05, cfg.StableEps) // 默认值仍填充
}
