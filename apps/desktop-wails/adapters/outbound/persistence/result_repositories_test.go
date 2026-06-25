package persistence

import (
	"context"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/require"
)

func TestPointResultRepository_SaveAndListByTaskID(t *testing.T) {
	ctx := context.Background()
	db := openMigratedTestDB(t)
	tasks := NewTaskRepository(db)
	points := NewPointResultRepository(db)
	require.NoError(t, tasks.Save(ctx, newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "unknown")))

	firstID, err := points.Save(ctx, "task-1", domaintest.PointResult{TaskID: "ignored", PointIndex: 2, AngleDeg: 30, DisplacementM: 0.2, VCalcAvg: 5, VDUTAvg: 5.1, DevAbs: 0.1, DevRel: 2, Stddev: 0.01, SampleCount: 10, StableState: "stable", Passed: true})
	require.NoError(t, err)
	secondID, err := points.Save(ctx, "task-1", domaintest.PointResult{PointIndex: 1, AngleDeg: 15, DisplacementM: 0.1, VCalcAvg: 4, VDUTAvg: 4.2, DevAbs: 0.2, DevRel: 5, Stddev: 0.02, SampleCount: 8, StableState: "timeout", Passed: false})
	require.NoError(t, err)
	require.NotZero(t, firstID)
	require.NotZero(t, secondID)

	got, err := points.ListByTaskID(ctx, "task-1")
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, 1, got[0].PointIndex)
	require.Equal(t, 2, got[1].PointIndex)
	require.False(t, got[0].Passed)
	require.True(t, got[1].Passed)
	require.Equal(t, "task-1", got[0].TaskID)
}

func TestSampleRepository_SaveBatchAndListByPointResultID(t *testing.T) {
	ctx := context.Background()
	db := openMigratedTestDB(t)
	tasks := NewTaskRepository(db)
	points := NewPointResultRepository(db)
	samples := NewSampleRepository(db)
	require.NoError(t, tasks.Save(ctx, newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "unknown")))
	pointID, err := points.Save(ctx, "task-1", domaintest.PointResult{PointIndex: 1, Passed: true})
	require.NoError(t, err)

	later := time.Date(2026, 6, 25, 10, 0, 1, 0, time.UTC)
	earlier := time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC)
	require.NoError(t, samples.SaveBatch(ctx, pointID, []domaintest.Sample{
		{Timestamp: later, DeltaP: 11, VCalc: 5.1, VDUT: 5.2, EnvP: 101325, EnvT: 25, EnvRH: 50, AngleDeg: 30},
		{Timestamp: earlier, DeltaP: 10, VCalc: 5, VDUT: 5.1, EnvP: 101300, EnvT: 24, EnvRH: 51, AngleDeg: 30},
	}))

	got, err := samples.ListByPointResultID(ctx, pointID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.WithinDuration(t, earlier, got[0].Timestamp, time.Nanosecond)
	require.WithinDuration(t, later, got[1].Timestamp, time.Nanosecond)
	require.Equal(t, 5.0, got[0].VCalc)
	require.Equal(t, 5.2, got[1].VDUT)
}

func TestEventLogRepository_SaveAndListRecent(t *testing.T) {
	ctx := context.Background()
	repo := NewEventLogRepository(openMigratedTestDB(t))
	oldTime := time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC)
	newTime := time.Date(2026, 6, 25, 10, 1, 0, 0, time.UTC)

	require.NoError(t, repo.Save(ctx, ports.EventLogRecord{Timestamp: oldTime, Source: "runner", Level: "info", Message: "旧事件", DetailJSON: "{}"}))
	require.NoError(t, repo.Save(ctx, ports.EventLogRecord{Timestamp: newTime, Source: "runner", Level: "warn", Message: "新事件", DetailJSON: "{\"a\":1}"}))

	got, err := repo.ListRecent(ctx, 1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "新事件", got[0].Message)
	require.Equal(t, "warn", got[0].Level)
	require.Equal(t, "{\"a\":1}", got[0].DetailJSON)
}

func TestRepositories_CascadeDeleteTaskResults(t *testing.T) {
	ctx := context.Background()
	db := openMigratedTestDB(t)
	tasks := NewTaskRepository(db)
	points := NewPointResultRepository(db)
	require.NoError(t, tasks.Save(ctx, newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "unknown")))
	_, err := points.Save(ctx, "task-1", domaintest.PointResult{PointIndex: 1, Passed: true})
	require.NoError(t, err)

	require.NoError(t, tasks.Delete(ctx, "task-1"))
	got, err := points.ListByTaskID(ctx, "task-1")
	require.NoError(t, err)
	require.Empty(t, got)
}
