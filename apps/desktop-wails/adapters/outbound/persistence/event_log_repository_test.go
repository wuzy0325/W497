package persistence

import (
	"context"
	"testing"
	"time"

	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupEventLogRepo 创建内存 SQLite 数据库、执行迁移并返回 EventLogRepository。
func setupEventLogRepo(t *testing.T) *EventLogRepository {
	t.Helper()

	db, err := Open("file:test_eventlog.db?cache=shared&mode=memory")
	require.NoError(t, err, "打开内存数据库失败")
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, Migrate(db), "数据库迁移失败")

	return NewEventLogRepository(db)
}

// TestEventLogRepository_SaveAndListRecent 验证保存日志后可正确查询最近记录。
func TestEventLogRepository_SaveAndListRecent(t *testing.T) {
	repo := setupEventLogRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	// 保存三条日志，时间依次递增
	err := repo.Save(ctx, ports.EventLogRecord{
		Timestamp: now.Add(-2 * time.Minute),
		Source:    "pressure-device",
		Level:     "info",
		Message:   "设备已连接",
	})
	require.NoError(t, err)

	err = repo.Save(ctx, ports.EventLogRecord{
		Timestamp: now.Add(-time.Minute),
		Source:    "test-engine",
		Level:     "warn",
		Message:   "稳定等待超时",
		DetailJSON: `{"point_idx":0,"timeout_s":30}`,
	})
	require.NoError(t, err)

	err = repo.Save(ctx, ports.EventLogRecord{
		Timestamp: now,
		Source:    "system",
		Level:     "error",
		Message:   "传感器通讯失败",
		DetailJSON: `{"device":"dut","code":-1}`,
	})
	require.NoError(t, err)

	// 查询最近 10 条
	records, err := repo.ListRecent(ctx, 10)
	require.NoError(t, err)
	require.Len(t, records, 3)

	// 验证按时间降序排列（最新的在前）
	assert.Equal(t, "error", records[0].Level)
	assert.Equal(t, "传感器通讯失败", records[0].Message)
	assert.Equal(t, `{"device":"dut","code":-1}`, records[0].DetailJSON)
	assert.Equal(t, "system", records[0].Source)

	assert.Equal(t, "warn", records[1].Level)
	assert.Equal(t, "稳定等待超时", records[1].Message)
	assert.Equal(t, `{"point_idx":0,"timeout_s":30}`, records[1].DetailJSON)
	assert.Equal(t, "test-engine", records[1].Source)

	assert.Equal(t, "info", records[2].Level)
	assert.Equal(t, "设备已连接", records[2].Message)
	assert.Equal(t, "pressure-device", records[2].Source)
}

// TestEventLogRepository_ListRecent_LimitCaps 验证 limit 被正确限制在 500 以内。
func TestEventLogRepository_ListRecent_LimitCaps(t *testing.T) {
	repo := setupEventLogRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	// 写入 600 条日志
	for i := 0; i < 600; i++ {
		err := repo.Save(ctx, ports.EventLogRecord{
			Timestamp: now.Add(time.Duration(i) * time.Millisecond),
			Source:    "test",
			Level:     "info",
			Message:   "日志条目",
		})
		require.NoError(t, err)
	}

	// 请求 1000 条，实际应只返回 500 条
	records, err := repo.ListRecent(ctx, 1000)
	require.NoError(t, err)
	assert.Len(t, records, 500)
}

// TestEventLogRepository_ListRecent_NoRecords 验证无日志时返回空列表。
func TestEventLogRepository_ListRecent_NoRecords(t *testing.T) {
	repo := setupEventLogRepo(t)
	ctx := context.Background()

	records, err := repo.ListRecent(ctx, 10)
	require.NoError(t, err)
	assert.Len(t, records, 0)
}

// TestEventLogRepository_ListRecent_DefaultLimit 验证 limit <= 0 时使用默认值 50。
func TestEventLogRepository_ListRecent_DefaultLimit(t *testing.T) {
	repo := setupEventLogRepo(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Millisecond)

	for i := 0; i < 100; i++ {
		err := repo.Save(ctx, ports.EventLogRecord{
			Timestamp: now.Add(time.Duration(i) * time.Second),
			Source:    "test",
			Level:     "info",
			Message:   "日志条目",
		})
		require.NoError(t, err)
	}

	// limit = 0 应使用默认值 50
	records, err := repo.ListRecent(ctx, 0)
	require.NoError(t, err)
	assert.Len(t, records, 50)

	// limit = -1 也应使用默认值 50
	records, err = repo.ListRecent(ctx, -1)
	require.NoError(t, err)
	assert.Len(t, records, 50)
}
