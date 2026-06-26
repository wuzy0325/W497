package persistence

import (
	"context"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTaskRepo 创建内存 SQLite 数据库、执行迁移并返回 TaskRepository 实例。
func setupTaskRepo(t *testing.T) *TaskRepository {
	t.Helper()

	db, err := Open("file:test_tasks.db?cache=shared&mode=memory")
	require.NoError(t, err, "打开内存数据库失败")
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, Migrate(db), "数据库迁移失败")

	return NewTaskRepository(db)
}

// sampleTaskConfig 返回一份包含默认值的测试任务配置。
func sampleTaskConfig() domaintest.TaskConfig {
	return domaintest.ApplyDefaults(domaintest.TaskConfig{
		TargetVelocity: 5.0,
		RadiusM:        0.3,
	})
}

// TestTaskRepository_SaveAndFindByID 验证 Save 后可通过 FindByID 完整读取。
func TestTaskRepository_SaveAndFindByID(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	task, err := domaintest.NewTask(
		"test-id-001", "T001", "测试任务", "张三", "DUT-001",
		sampleTaskConfig(), []float64{0, 15, 30}, now,
	)
	require.NoError(t, err)

	// 保存任务
	err = repo.Save(ctx, task)
	require.NoError(t, err)

	// 通过 FindByID 读取并验证
	loaded, err := repo.FindByID(ctx, "test-id-001")
	require.NoError(t, err)
	require.NotNil(t, loaded)

	assert.Equal(t, task.ID, loaded.ID)
	assert.Equal(t, task.Code, loaded.Code)
	assert.Equal(t, task.Name, loaded.Name)
	assert.Equal(t, task.Operator, loaded.Operator)
	assert.Equal(t, task.DUTSN, loaded.DUTSN)
	assert.Equal(t, task.Status, loaded.Status)
	assert.Equal(t, "unknown", loaded.Conclusion)
	assert.WithinDuration(t, task.CreatedAt, loaded.CreatedAt, time.Second)
	assert.Nil(t, loaded.StartAt)
	assert.Nil(t, loaded.EndAt)

	assert.Equal(t, task.Config.TargetVelocity, loaded.Config.TargetVelocity)
	assert.Equal(t, task.Config.StableEps, loaded.Config.StableEps)
	assert.Equal(t, task.Config.StableKeep, loaded.Config.StableKeep)
	assert.Equal(t, task.Config.StableTimeout, loaded.Config.StableTimeout)
	assert.Equal(t, task.Config.SampleWindow, loaded.Config.SampleWindow)
	assert.Equal(t, task.Config.PIDKp, loaded.Config.PIDKp)
	assert.Equal(t, task.Config.PIDKi, loaded.Config.PIDKi)
	assert.Equal(t, task.Config.PIDKd, loaded.Config.PIDKd)
	assert.Equal(t, task.Config.PassThreshold, loaded.Config.PassThreshold)
}

// TestTaskRepository_FindByID_NotFound 验证查询不存在的 ID 返回错误。
func TestTaskRepository_FindByID_NotFound(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()

	_, err := repo.FindByID(ctx, "non-existent")
	require.Error(t, err)
}

// TestTaskRepository_Save_UpdateStatus 验证更新任务状态后可正确读取。
func TestTaskRepository_Save_UpdateStatus(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	task, err := domaintest.NewTask(
		"test-id-002", "T002", "状态更新测试", "李四", "DUT-002",
		sampleTaskConfig(), []float64{0, 30}, now,
	)
	require.NoError(t, err)

	// 首次保存（pending）
	require.NoError(t, repo.Save(ctx, task))

	// 更新为 running
	nowRunning := time.Now().Truncate(time.Millisecond)
	task.Status = domaintest.TaskStatusRunning
	task.StartAt = &nowRunning
	task.Conclusion = "unknown"
	require.NoError(t, repo.Save(ctx, task))

	// 验证
	loaded, err := repo.FindByID(ctx, "test-id-002")
	require.NoError(t, err)
	assert.Equal(t, domaintest.TaskStatusRunning, loaded.Status)
	assert.WithinDuration(t, nowRunning, *loaded.StartAt, time.Second)

	// 更新为 completed + pass
	nowEnd := time.Now().Truncate(time.Millisecond)
	task.Status = domaintest.TaskStatusCompleted
	task.EndAt = &nowEnd
	task.Conclusion = "pass"
	require.NoError(t, repo.Save(ctx, task))

	loaded, err = repo.FindByID(ctx, "test-id-002")
	require.NoError(t, err)
	assert.Equal(t, domaintest.TaskStatusCompleted, loaded.Status)
	assert.Equal(t, "pass", loaded.Conclusion)
	assert.WithinDuration(t, nowEnd, *loaded.EndAt, time.Second)
}

// TestTaskRepository_List_WithFilter 验证带过滤条件的列表查询。
func TestTaskRepository_List_WithFilter(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()
	baseTime := time.Now().Add(-time.Hour).Truncate(time.Millisecond)

	// 创建三个不同维度的任务
	cfg := sampleTaskConfig()

	taskA, _ := domaintest.NewTask("list-a", "L001", "任务A", "张三", "DUT-001", cfg, []float64{0, 15}, baseTime)
	taskB, _ := domaintest.NewTask("list-b", "L002", "任务B", "李四", "DUT-001", cfg, []float64{0, 30}, baseTime.Add(time.Minute))
	taskC, _ := domaintest.NewTask("list-c", "L003", "任务C", "张三", "DUT-002", cfg, []float64{0, 45}, baseTime.Add(2*time.Minute))

	require.NoError(t, repo.Save(ctx, taskA))
	require.NoError(t, repo.Save(ctx, taskB))
	require.NoError(t, repo.Save(ctx, taskC))

	// taskC 设为 pass
	taskC.Status = domaintest.TaskStatusCompleted
	taskC.Conclusion = "pass"
	require.NoError(t, repo.Save(ctx, taskC))

	// 测试 1：按 operator 过滤
	t.Run("filter_by_operator", func(t *testing.T) {
		tasks, err := repo.List(ctx, ports.TaskFilter{Operator: "张三"})
		require.NoError(t, err)
		assert.Len(t, tasks, 2)
		for _, tt := range tasks {
			assert.Equal(t, "张三", tt.Operator)
		}
	})

	// 测试 2：按 dut_sn 过滤
	t.Run("filter_by_dut_sn", func(t *testing.T) {
		tasks, err := repo.List(ctx, ports.TaskFilter{DUTSN: "DUT-001"})
		require.NoError(t, err)
		assert.Len(t, tasks, 2)
		for _, tt := range tasks {
			assert.Equal(t, "DUT-001", tt.DUTSN)
		}
	})

	// 测试 3：按 passed = true 过滤（conclusion = 'pass'）
	t.Run("filter_by_passed", func(t *testing.T) {
		passed := true
		tasks, err := repo.List(ctx, ports.TaskFilter{Passed: &passed})
		require.NoError(t, err)
		assert.Len(t, tasks, 1)
		assert.Equal(t, "list-c", tasks[0].ID)
	})

	// 测试 4：无条件（返回全部）
	t.Run("filter_none", func(t *testing.T) {
		tasks, err := repo.List(ctx, ports.TaskFilter{})
		require.NoError(t, err)
		assert.Len(t, tasks, 3)
	})

	// 测试 5：组合条件（operator=张三 + conclusion=pass → 匹配 taskC）
	t.Run("filter_combined", func(t *testing.T) {
		passed := true
		tasks, err := repo.List(ctx, ports.TaskFilter{Operator: "张三", Passed: &passed})
		require.NoError(t, err)
		assert.Len(t, tasks, 1)
		assert.Equal(t, "list-c", tasks[0].ID)
	})

	// 测试 6：空结果
	t.Run("filter_no_match", func(t *testing.T) {
		tasks, err := repo.List(ctx, ports.TaskFilter{Operator: "王五"})
		require.NoError(t, err)
		assert.Len(t, tasks, 0)
	})
}

// TestTaskRepository_Delete 验证删除和删除不存在的记录。
func TestTaskRepository_Delete(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	task, err := domaintest.NewTask(
		"delete-id", "D001", "删除测试", "张三", "DUT-001",
		sampleTaskConfig(), []float64{0}, now,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, task))

	// 删除前可以查到
	loaded, err := repo.FindByID(ctx, "delete-id")
	require.NoError(t, err)
	require.NotNil(t, loaded)

	// 执行删除
	err = repo.Delete(ctx, "delete-id")
	require.NoError(t, err)

	// 删除后查询应返回错误
	_, err = repo.FindByID(ctx, "delete-id")
	require.Error(t, err)

	// 重复删除应返回错误
	err = repo.Delete(ctx, "delete-id")
	require.Error(t, err)
}

// TestTaskRepository_Save_Upsert 验证重复 Save 同一 ID 为更新而非报错。
func TestTaskRepository_Save_Upsert(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	task, err := domaintest.NewTask(
		"upsert-id", "U001", "初始名称", "张三", "DUT-001",
		sampleTaskConfig(), []float64{0, 15}, now,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, task))

	// 修改名称后再次 Save（同 ID）
	task.Name = "更新后的名称"
	task.Operator = "李四"
	require.NoError(t, repo.Save(ctx, task))

	// 验证字段已更新
	loaded, err := repo.FindByID(ctx, "upsert-id")
	require.NoError(t, err)
	assert.Equal(t, "更新后的名称", loaded.Name)
	assert.Equal(t, "李四", loaded.Operator)
	// Points 数不变（点位由独立仓储管理）
}

// TestTaskRepository_ConclusionMapping 验证结论的 unknown ↔ ∅ 映射正确。
func TestTaskRepository_ConclusionMapping(t *testing.T) {
	repo := setupTaskRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	cfg := sampleTaskConfig()

	// 保存时 conclusion 为 "unknown" → 数据库中存 ""
	task, _ := domaintest.NewTask("conc-1", "C001", "", "张三", "DUT-001", cfg, []float64{0}, now)
	task.Conclusion = "unknown"
	require.NoError(t, repo.Save(ctx, task))

	loaded, err := repo.FindByID(ctx, "conc-1")
	require.NoError(t, err)
	assert.Equal(t, "unknown", loaded.Conclusion)

	// 保存时 conclusion 为 "pass" → 数据库中存 "pass"
	task2, _ := domaintest.NewTask("conc-2", "C002", "", "李四", "DUT-002", cfg, []float64{0}, now)
	task2.Conclusion = "pass"
	require.NoError(t, repo.Save(ctx, task2))

	loaded2, err := repo.FindByID(ctx, "conc-2")
	require.NoError(t, err)
	assert.Equal(t, "pass", loaded2.Conclusion)

	// 保存时 conclusion 为 "" → 读取时应转为 "unknown"
	task3, _ := domaintest.NewTask("conc-3", "C003", "", "王五", "DUT-003", cfg, []float64{0}, now)
	task3.Conclusion = ""
	require.NoError(t, repo.Save(ctx, task3))

	loaded3, err := repo.FindByID(ctx, "conc-3")
	require.NoError(t, err)
	assert.Equal(t, "unknown", loaded3.Conclusion)
}
