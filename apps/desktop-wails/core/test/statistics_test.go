package test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuildPointResult_CalculatesStatisticsAndPassState(t *testing.T) {
	point := Point{Index: 1, AngleDeg: 45, DisplacementM: 0.25, Stage: PointStageSampling}
	samples := []Sample{
		{Timestamp: time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC), DeltaP: 10, VCalc: 5.0, VDUT: 5.05, EnvP: 101325, EnvT: 25, EnvRH: 50, AngleDeg: 45},
		{Timestamp: time.Date(2026, 6, 25, 10, 0, 1, 0, time.UTC), DeltaP: 11, VCalc: 5.2, VDUT: 5.25, EnvP: 101325, EnvT: 25, EnvRH: 50, AngleDeg: 45},
		{Timestamp: time.Date(2026, 6, 25, 10, 0, 2, 0, time.UTC), DeltaP: 9, VCalc: 4.8, VDUT: 4.85, EnvP: 101325, EnvT: 25, EnvRH: 50, AngleDeg: 45},
	}

	result, err := BuildPointResult("task-1", point, samples, "stable", 0.1)
	require.NoError(t, err)
	require.Equal(t, "task-1", result.TaskID)
	require.Equal(t, 1, result.PointIndex)
	require.Equal(t, 45.0, result.AngleDeg)
	require.Equal(t, 3, result.SampleCount)
	require.InDelta(t, 5.0, result.VCalcAvg, 0.000001)
	require.InDelta(t, 5.05, result.VDUTAvg, 0.000001)
	require.InDelta(t, 0.05, result.DevAbs, 0.000001)
	require.InDelta(t, 1.0, result.DevRel, 0.000001)
	require.InDelta(t, 0.163299, result.Stddev, 0.000001)
	require.Equal(t, "stable", result.StableState)
	require.True(t, result.Passed)
	require.Len(t, result.Samples, 3)
}

func TestBuildPointResult_RejectsEmptySamples(t *testing.T) {
	_, err := BuildPointResult("task-1", Point{Index: 1, AngleDeg: 45}, nil, "stable", 0.1)
	require.Error(t, err)
}

func TestBuildPointResult_FailsWhenDeviationExceedsThreshold(t *testing.T) {
	result, err := BuildPointResult("task-1", Point{Index: 1, AngleDeg: 45}, []Sample{
		{VCalc: 5, VDUT: 5.5},
	}, "stable", 0.1)
	require.NoError(t, err)
	require.False(t, result.Passed)
	require.InDelta(t, 0.5, result.DevAbs, 0.000001)
}
