package test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func makeSamples(vals ...float64) []Sample {
	now := time.Now()
	s := make([]Sample, len(vals))
	for i, v := range vals {
		s[i] = Sample{Timestamp: now.Add(time.Duration(i) * time.Second), VCalc: v, VDUT: v * 1.02}
	}
	return s
}

func TestBuildPointResult_CalculatesStats(t *testing.T) {
	point := Point{Index: 0, AngleDeg: 15, Stage: PointStageSampling}
	samples := makeSamples(5.0, 5.1, 4.9, 5.05, 4.95)

	result, err := BuildPointResult("t1", point, samples, "stable", 0.1)
	require.NoError(t, err)
	require.Equal(t, "t1", result.TaskID)
	require.Equal(t, 0, result.PointIndex)
	require.Equal(t, 15.0, result.AngleDeg)
	require.InDelta(t, 5.0, result.VCalcAvg, 0.05)
	require.InDelta(t, 5.1, result.VDUTAvg, 0.05) // 1.02 * 5.0 = 5.1
	require.InDelta(t, 0.1, result.DevAbs, 0.01)
	require.InDelta(t, 0.02, result.DevRel, 0.001) // 0.1/5.0 ≈ 0.02
	require.Greater(t, result.Stddev, 0.0)
	require.Equal(t, 5, result.SampleCount)
	require.True(t, result.Passed) // dev_abs(0.1) <= threshold(0.1)
}

func TestBuildPointResult_EmptySamples_ReturnsError(t *testing.T) {
	point := Point{Index: 0, AngleDeg: 15}
	_, err := BuildPointResult("t1", point, []Sample{}, "stable", 0.1)
	require.Error(t, err)
}

func TestBuildPointResult_FailCheck(t *testing.T) {
	point := Point{Index: 0, AngleDeg: 15}
	// v_dut 偏差远超阈值，应不合格
	samples := []Sample{
		{Timestamp: time.Now(), VCalc: 5.0, VDUT: 6.0},
		{Timestamp: time.Now(), VCalc: 5.0, VDUT: 6.0},
	}
	result, err := BuildPointResult("t1", point, samples, "stable", 0.1)
	require.NoError(t, err)
	require.False(t, result.Passed)
}

func TestBuildPointResult_PassCheck(t *testing.T) {
	point := Point{Index: 0, AngleDeg: 15}
	// v_dut 非常接近 v_calc，应合格
	samples := []Sample{
		{Timestamp: time.Now(), VCalc: 5.0, VDUT: 5.02},
		{Timestamp: time.Now(), VCalc: 5.0, VDUT: 5.01},
		{Timestamp: time.Now(), VCalc: 5.0, VDUT: 5.03},
	}
	result, err := BuildPointResult("t1", point, samples, "stable", 0.1)
	require.NoError(t, err)
	require.True(t, result.Passed)
}
