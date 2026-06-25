package persistence

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/require"
)

func openMigratedTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, Migrate(db))
	return db
}

func newRepositoryTestTask(t *testing.T, id string, operator string, dutSN string, conclusion string) *domaintest.Task {
	t.Helper()
	now := time.Date(2026, 6, 25, 10, 0, 0, 123, time.UTC)
	task, err := domaintest.NewTask(id, "T-"+id, "仓储测试", operator, dutSN, domaintest.TaskConfig{TargetVelocity: 5}, []float64{0, 45}, now)
	require.NoError(t, err)
	task.Conclusion = conclusion
	return task
}

func TestTaskRepository_SaveAndFindByID(t *testing.T) {
	ctx := context.Background()
	repo := NewTaskRepository(openMigratedTestDB(t))
	task := newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "unknown")

	require.NoError(t, repo.Save(ctx, task))

	got, err := repo.FindByID(ctx, "task-1")
	require.NoError(t, err)
	require.Equal(t, task.ID, got.ID)
	require.Equal(t, task.Code, got.Code)
	require.Equal(t, task.Name, got.Name)
	require.Equal(t, task.Operator, got.Operator)
	require.Equal(t, task.DUTSN, got.DUTSN)
	require.Equal(t, task.Status, got.Status)
	require.Equal(t, task.Conclusion, got.Conclusion)
	require.Equal(t, task.Config.TargetVelocity, got.Config.TargetVelocity)
	require.Equal(t, task.Config.StableKeep, got.Config.StableKeep)
	require.Equal(t, task.Config.StableTimeout, got.Config.StableTimeout)
	require.Equal(t, task.Config.SampleWindow, got.Config.SampleWindow)
	require.WithinDuration(t, task.CreatedAt, got.CreatedAt, time.Nanosecond)
}

func TestTaskRepository_SaveUpdatesExistingTask(t *testing.T) {
	ctx := context.Background()
	repo := NewTaskRepository(openMigratedTestDB(t))
	task := newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "unknown")
	require.NoError(t, repo.Save(ctx, task))

	endAt := time.Date(2026, 6, 25, 11, 0, 0, 0, time.UTC)
	task.Status = domaintest.TaskStatusCompleted
	task.Conclusion = "pass"
	task.EndAt = &endAt
	require.NoError(t, repo.Save(ctx, task))

	got, err := repo.FindByID(ctx, "task-1")
	require.NoError(t, err)
	require.Equal(t, domaintest.TaskStatusCompleted, got.Status)
	require.Equal(t, "pass", got.Conclusion)
	require.NotNil(t, got.EndAt)
	require.WithinDuration(t, endAt, *got.EndAt, time.Nanosecond)
}

func TestTaskRepository_ListFilters(t *testing.T) {
	ctx := context.Background()
	repo := NewTaskRepository(openMigratedTestDB(t))
	require.NoError(t, repo.Save(ctx, newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "pass")))
	require.NoError(t, repo.Save(ctx, newRepositoryTestTask(t, "task-2", "李四", "DUT-001", "fail")))
	require.NoError(t, repo.Save(ctx, newRepositoryTestTask(t, "task-3", "张三", "DUT-002", "fail")))

	passed := true
	got, err := repo.List(ctx, ports.TaskFilter{Operator: "张三", DUTSN: "DUT-001", Passed: &passed})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "task-1", got[0].ID)

	failed := false
	got, err = repo.List(ctx, ports.TaskFilter{Passed: &failed})
	require.NoError(t, err)
	require.Len(t, got, 2)
}

func TestTaskRepository_DeleteAndFindMissing(t *testing.T) {
	ctx := context.Background()
	repo := NewTaskRepository(openMigratedTestDB(t))
	require.NoError(t, repo.Save(ctx, newRepositoryTestTask(t, "task-1", "张三", "DUT-001", "pass")))
	require.NoError(t, repo.Delete(ctx, "task-1"))

	_, err := repo.FindByID(ctx, "task-1")
	require.Error(t, err)
}
