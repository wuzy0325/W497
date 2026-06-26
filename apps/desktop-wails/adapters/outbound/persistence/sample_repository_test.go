package persistence

import (
	"context"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupSampleRepo 创建内存 SQLite 数据库、执行迁移、保存父任务和父点位结果，
// 并返回 SampleRepository 和已保存的点位结果 ID。
func setupSampleRepo(t *testing.T) (*SampleRepository, int64) {
	t.Helper()

	db, err := Open("file:test_samples.db?cache=shared&mode=memory")
	require.NoError(t, err, "打开内存数据库失败")
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, Migrate(db), "数据库迁移失败")

	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	// 保存父任务
	taskRepo := NewTaskRepository(db)
	task, err := domaintest.NewTask(
		"sample-test-task", "S001", "采样测试任务", "李四", "DUT-002",
		domaintest.ApplyDefaults(domaintest.TaskConfig{
			TargetVelocity: 5.0,
			RadiusM:        0.3,
		}),
		[]float64{0}, now,
	)
	require.NoError(t, err)
	require.NoError(t, taskRepo.Save(ctx, task))

	// 保存父点位结果
	pointRepo := NewPointResultRepository(db)
	sampleCfg := domaintest.ApplyDefaults(domaintest.TaskConfig{TargetVelocity: 5.0, RadiusM: 0.3})
	pointResult, err := domaintest.BuildPointResult(
		"sample-test-task",
		domaintest.Point{Index: 0, AngleDeg: 0, DisplacementM: domaintest.Displacement(0, sampleCfg.RadiusM)},
		[]domaintest.Sample{
			{Timestamp: now, VCalc: 5.0, VDUT: 5.0},
		},
		"stable", sampleCfg.PassThreshold,
	)
	require.NoError(t, err)

	pointID, err := pointRepo.Save(ctx, "sample-test-task", pointResult)
	require.NoError(t, err)
	require.Greater(t, pointID, int64(0))

	return NewSampleRepository(db), pointID
}

// TestSampleRepository_SaveBatchAndList 验证批量保存采样数据后可按点位结果 ID 查询。
func TestSampleRepository_SaveBatchAndList(t *testing.T) {
	repo, pointID := setupSampleRepo(t)
	ctx := context.Background()

	now := time.Now().Truncate(time.Millisecond)

	samples := []domaintest.Sample{
		{Timestamp: now, DeltaP: 15.0, VCalc: 5.0, VDUT: 4.95, EnvP: 101325, EnvT: 25.0, EnvRH: 50.0, AngleDeg: 0},
		{Timestamp: now.Add(100 * time.Millisecond), DeltaP: 15.1, VCalc: 5.05, VDUT: 5.0, EnvP: 101325, EnvT: 25.0, EnvRH: 50.0, AngleDeg: 0},
		{Timestamp: now.Add(200 * time.Millisecond), DeltaP: 14.9, VCalc: 4.95, VDUT: 5.0, EnvP: 101326, EnvT: 25.1, EnvRH: 50.1, AngleDeg: 0},
	}

	// 批量保存
	err := repo.SaveBatch(ctx, pointID, samples)
	require.NoError(t, err)

	// 查询并验证
	loaded, err := repo.ListByPointResultID(ctx, pointID)
	require.NoError(t, err)
	require.Len(t, loaded, 3)

	// 验证按 ts 升序排列
	assert.True(t, loaded[0].Timestamp.Equal(now))
	assert.True(t, loaded[1].Timestamp.Equal(now.Add(100*time.Millisecond)))
	assert.True(t, loaded[2].Timestamp.Equal(now.Add(200*time.Millisecond)))

	// 验证字段值
	assert.InDelta(t, 15.0, loaded[0].DeltaP, 0.001)
	assert.InDelta(t, 5.0, loaded[0].VCalc, 0.001)
	assert.InDelta(t, 4.95, loaded[0].VDUT, 0.001)
	assert.InDelta(t, 101325, loaded[0].EnvP, 0.001)
	assert.InDelta(t, 25.0, loaded[0].EnvT, 0.001)
	assert.InDelta(t, 50.0, loaded[0].EnvRH, 0.001)
	assert.InDelta(t, 0.0, loaded[0].AngleDeg, 0.001)
}

// TestSampleRepository_SaveBatch_EmptyList 验证空采样列表不会报错。
func TestSampleRepository_SaveBatch_EmptyList(t *testing.T) {
	repo, pointID := setupSampleRepo(t)
	ctx := context.Background()

	err := repo.SaveBatch(ctx, pointID, []domaintest.Sample{})
	require.NoError(t, err)

	loaded, err := repo.ListByPointResultID(ctx, pointID)
	require.NoError(t, err)
	assert.Len(t, loaded, 0)
}

// TestSampleRepository_ListByPointResultID_NotFound 验证查询不存在的点位结果 ID 返回空列表。
func TestSampleRepository_ListByPointResultID_NotFound(t *testing.T) {
	repo, _ := setupSampleRepo(t)
	ctx := context.Background()

	samples, err := repo.ListByPointResultID(ctx, 99999)
	require.NoError(t, err)
	assert.Len(t, samples, 0)
}
