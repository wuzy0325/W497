package ports

import (
	"context"
	"time"

	domaintest "w497/desktop-wails/core/test"
)

// TaskFilter 任务查询过滤器。
type TaskFilter struct {
	Operator string // 测试人
	DUTSN    string // 被测设备 SN
	Passed   *bool  // 是否合格（nil 表示不过滤）
}

// ITaskRepository 测试任务仓储接口。
type ITaskRepository interface {
	Save(ctx context.Context, t *domaintest.Task) error
	FindByID(ctx context.Context, id string) (*domaintest.Task, error)
	List(ctx context.Context, filter TaskFilter) ([]*domaintest.Task, error)
	Delete(ctx context.Context, id string) error
}

// IPointResultRepository 点位结果仓储接口。
type IPointResultRepository interface {
	Save(ctx context.Context, taskID string, result domaintest.PointResult) (int64, error)
	ListByTaskID(ctx context.Context, taskID string) ([]domaintest.PointResult, error)
}

// ISampleRepository 原始采样数据仓储接口。
type ISampleRepository interface {
	SaveBatch(ctx context.Context, pointResultID int64, samples []domaintest.Sample) error
	ListByPointResultID(ctx context.Context, pointResultID int64) ([]domaintest.Sample, error)
}

// EventLogRecord 事件日志记录。
type EventLogRecord struct {
	Timestamp  time.Time
	Source     string
	Level      string
	Message    string
	DetailJSON string
}

// IEventLogRepository 事件日志仓储接口。
type IEventLogRepository interface {
	Save(ctx context.Context, e EventLogRecord) error
	ListRecent(ctx context.Context, limit int) ([]EventLogRecord, error)
}

// ReportData 报表导出数据。
type ReportData struct {
	Task   *domaintest.Task
	Points []domaintest.PointResult
}

// IReportExporter 报表导出接口。
type IReportExporter interface {
	ExportTask(ctx context.Context, data ReportData, outputPath string) error
}
