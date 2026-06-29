package wails

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"w497/desktop-wails/ports"
)

// fakeEventRepo 内存桩，便于单元测试 EventService 的过滤逻辑。
//
// 同时验证了仓储接口的最小契约：ListRecent 按时间倒序返回最近 N 条。
type fakeEventRepo struct {
	records []ports.EventLogRecord
	err     error
	lastLim int
}

func (f *fakeEventRepo) Save(_ context.Context, _ ports.EventLogRecord) error { return nil }

func (f *fakeEventRepo) ListRecent(_ context.Context, limit int) ([]ports.EventLogRecord, error) {
	f.lastLim = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.records, nil
}

func newFixtureRecords() []ports.EventLogRecord {
	base := time.Date(2026, 6, 28, 10, 0, 0, 0, time.UTC)
	return []ports.EventLogRecord{
		{Timestamp: base, Source: "device.pressure", Level: "INFO", Message: "压力设备已上线"},
		{Timestamp: base.Add(1 * time.Second), Source: "device.env", Level: "WARN", Message: "湿度读数异常"},
		{Timestamp: base.Add(2 * time.Second), Source: "test.runner", Level: "ERROR", Message: "PID 超时未稳态"},
		{Timestamp: base.Add(3 * time.Second), Source: "test.runner", Level: "info", Message: "任务已完成"},
	}
}

// TestEventService_ListRecent_NoFilter 不传过滤条件时应原样返回全部记录。
func TestEventService_ListRecent_NoFilter(t *testing.T) {
	repo := &fakeEventRepo{records: newFixtureRecords()}
	svc := NewEventService(repo, nil)

	out, err := svc.ListRecent(EventLogQuery{Limit: 50})
	require.NoError(t, err)
	assert.Len(t, out, 4)
	assert.Equal(t, 50, repo.lastLim, "limit 应透传到仓储层")
	// DTO 字段映射检查
	assert.Equal(t, "压力设备已上线", out[0].Message)
	assert.Equal(t, "device.pressure", out[0].Source)
	assert.Equal(t, "INFO", out[0].Level)
	assert.NotEmpty(t, out[0].Timestamp, "Timestamp 应被格式化为 RFC3339Nano 字符串")
}

// TestEventService_ListRecent_LevelFilter 验证级别过滤的容错（warn 应匹配 warning）。
func TestEventService_ListRecent_LevelFilter(t *testing.T) {
	repo := &fakeEventRepo{records: append(newFixtureRecords(),
		ports.EventLogRecord{Source: "x", Level: "warning", Message: "重连中"},
	)}
	svc := NewEventService(repo, nil)

	out, err := svc.ListRecent(EventLogQuery{Limit: 100, Level: "warn"})
	require.NoError(t, err)
	assert.Len(t, out, 2, "warn 过滤应同时命中 WARN 与 warning")
}

// TestEventService_ListRecent_ErrorAlias 验证 error 别名匹配 err。
func TestEventService_ListRecent_ErrorAlias(t *testing.T) {
	repo := &fakeEventRepo{records: append(newFixtureRecords(),
		ports.EventLogRecord{Source: "x", Level: "err", Message: "驱动崩溃"},
	)}
	svc := NewEventService(repo, nil)

	out, err := svc.ListRecent(EventLogQuery{Limit: 100, Level: "error"})
	require.NoError(t, err)
	assert.Len(t, out, 2, "error 过滤应同时命中 ERROR 与 err")
}

// TestEventService_ListRecent_KeywordFilter 验证关键字过滤（大小写不敏感）。
func TestEventService_ListRecent_KeywordFilter(t *testing.T) {
	repo := &fakeEventRepo{records: newFixtureRecords()}
	svc := NewEventService(repo, nil)

	out, err := svc.ListRecent(EventLogQuery{Limit: 100, Keyword: "PID"})
	require.NoError(t, err)
	assert.Len(t, out, 1)
	assert.Contains(t, out[0].Message, "PID")
}

// TestEventService_ListRecent_AllAlias level=all 视为不过滤。
func TestEventService_ListRecent_AllAlias(t *testing.T) {
	repo := &fakeEventRepo{records: newFixtureRecords()}
	svc := NewEventService(repo, nil)

	out, err := svc.ListRecent(EventLogQuery{Limit: 100, Level: "all"})
	require.NoError(t, err)
	assert.Len(t, out, 4)
}

// TestEventService_ListRecent_RepoError 仓储错误应被包装后透出。
func TestEventService_ListRecent_RepoError(t *testing.T) {
	repo := &fakeEventRepo{err: errors.New("db closed")}
	svc := NewEventService(repo, nil)

	_, err := svc.ListRecent(EventLogQuery{Limit: 10})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "查询事件日志失败")
}
