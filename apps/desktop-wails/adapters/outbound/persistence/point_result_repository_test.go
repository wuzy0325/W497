package persistence

import (
	"context"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupPointResultRepo 创建内存 SQLite 数据库、执行迁移、保存一个父任务，
// 并返回 PointResultRepository 和任务 ID。
func setupPointResultRepo(t *testing.T) (*PointResultRepository, string) {
	t.Helper()

	db, err := Open("file:test_pointresult.db?cache=shared&mode=memory")
	require.NoError(t, err, "打开内存数据库失败")
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, Migrate(db), "数据库迁移失败")

	taskRepo := NewTaskRepository(db)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	task, err := domaintest.NewTask(
		"pr-test-task", "PR001", "点位结果测试任务", "张三", "DUT-001",
		domaintest.ApplyDefaults(domaintest.TaskConfig{
			TargetVelocity: 5.0,
			RadiusM:        0.3,
		}),
		[]float64{0, 15, 30}, now,
	)
	require.NoError(t, err)
	require.NoError(t, taskRepo.Save(ctx, task))

	return NewPointResultRepository(db), "pr-test-task"
}

// TestPointResultRepository_SaveAndList 验证保存点位结果后可正确查询列表。
func TestPointResultRepository_SaveAndList(t *testing.T) {
	repo, taskID := setupPointResultRepo(t)
	ctx := context.Background()

	// 创建三个点位结果
	now := time.Now()
	sampleCfg := domaintest.ApplyDefaults(domaintest.TaskConfig{TargetVelocity: 5.0, RadiusM: 0.3})

	point0, _ := domaintest.BuildPointResult(taskID,
		domaintest.Point{Index: 0, AngleDeg: 0, DisplacementM: domaintest.Displacement(0, sampleCfg.RadiusM)},
		[]domaintest.Sample{
			{Timestamp: now, VCalc: 5.0, VDUT: 4.95},
			{Timestamp: now.Add(time.Second), VCalc: 5.1, VDUT: 5.05},
		},
		"stable", sampleCfg.PassThreshold,
	)

	point1, _ := domaintest.BuildPointResult(taskID,
		domaintest.Point{Index: 1, AngleDeg: 15, DisplacementM: domaintest.Displacement(15, sampleCfg.RadiusM)},
		[]domaintest.Sample{
			{Timestamp: now, VCalc: 5.0, VDUT: 5.10},
		},
		"stable", sampleCfg.PassThreshold,
	)

	point2, _ := domaintest.BuildPointResult(taskID,
		domaintest.Point{Index: 2, AngleDeg: 30, DisplacementM: domaintest.Displacement(30, sampleCfg.RadiusM)},
		[]domaintest.Sample{
			{Timestamp: now, VCalc: 5.0, VDUT: 5.20},
		},
		"timeout", sampleCfg.PassThreshold,
	)

	// 保存点位结果
	id0, err := repo.Save(ctx, taskID, point0)
	require.NoError(t, err)
	require.Greater(t, id0, int64(0))

	id1, err := repo.Save(ctx, taskID, point1)
	require.NoError(t, err)
	require.Greater(t, id1, id0)

	id2, err := repo.Save(ctx, taskID, point2)
	require.NoError(t, err)
	require.Greater(t, id2, id1)

	// 查询列表
	results, err := repo.ListByTaskID(ctx, taskID)
	require.NoError(t, err)
	require.Len(t, results, 3)

	// 验证按 idx 升序排列
	assert.Equal(t, 0, results[0].PointIndex)
	assert.Equal(t, 0.0, results[0].AngleDeg)
	assert.True(t, results[0].Passed)

	assert.Equal(t, 1, results[1].PointIndex)
	assert.Equal(t, 15.0, results[1].AngleDeg)
	assert.True(t, results[1].Passed)

	assert.Equal(t, 2, results[2].PointIndex)
	assert.Equal(t, 30.0, results[2].AngleDeg)
	assert.False(t, results[2].Passed)
	assert.Equal(t, "timeout", results[2].StableState)
}

// TestPointResultRepository_ListByTaskID_Empty 验证查询不存在的任务 ID 返回空列表。
func TestPointResultRepository_ListByTaskID_Empty(t *testing.T) {
	repo, _ := setupPointResultRepo(t)
	ctx := context.Background()

	results, err := repo.ListByTaskID(ctx, "non-existent-task")
	require.NoError(t, err)
	assert.Len(t, results, 0)
}

// TestPointResultRepository_Save_VerifyFields 验证保存后所有字段值正确。
func TestPointResultRepository_Save_VerifyFields(t *testing.T) {
	repo, taskID := setupPointResultRepo(t)
	ctx := context.Background()
	now := time.Now()

	sampleCfg := domaintest.ApplyDefaults(domaintest.TaskConfig{TargetVelocity: 5.0, RadiusM: 0.3})

	result, err := domaintest.BuildPointResult(taskID,
		domaintest.Point{Index: 0, AngleDeg: 45, DisplacementM: domaintest.Displacement(45, sampleCfg.RadiusM)},
		[]domaintest.Sample{
			{Timestamp: now, VCalc: 4.8, VDUT: 4.75},
			{Timestamp: now.Add(time.Second), VCalc: 4.9, VDUT: 4.85},
			{Timestamp: now.Add(2 * time.Second), VCalc: 5.0, VDUT: 4.95},
		},
		"stable", 0.2,
	)
	require.NoError(t, err)

	id, err := repo.Save(ctx, taskID, result)
	require.NoError(t, err)
	require.Greater(t, id, int64(0))

	results, err := repo.ListByTaskID(ctx, taskID)
	require.NoError(t, err)
	require.Len(t, results, 1)

	saved := results[0]
	assert.Equal(t, taskID, saved.TaskID)
	assert.Equal(t, 0, saved.PointIndex)
	assert.Equal(t, 45.0, saved.AngleDeg)
	assert.InDelta(t, domaintest.Displacement(45, sampleCfg.RadiusM), saved.DisplacementM, 0.001)
	assert.InDelta(t, (4.8+4.9+5.0)/3, saved.VCalcAvg, 0.001)
	assert.InDelta(t, (4.75+4.85+4.95)/3, saved.VDUTAvg, 0.001)
	assert.Equal(t, 3, saved.SampleCount)
	assert.Equal(t, "stable", saved.StableState)
	assert.True(t, saved.Passed)
}
