package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"w497/desktop-wails/ports"
)

// EventLogRepository 事件日志仓储，基于 SQLite 实现 ports.IEventLogRepository。
type EventLogRepository struct {
	db *sql.DB
}

// NewEventLogRepository 创建 EventLogRepository。
func NewEventLogRepository(db *sql.DB) *EventLogRepository {
	return &EventLogRepository{db: db}
}

// Save 插入一条事件日志记录。
func (r *EventLogRepository) Save(ctx context.Context, e ports.EventLogRecord) error {
	const query = `
		INSERT INTO event_log (ts, source, level, message, detail_json)
		VALUES (?, ?, ?, ?, ?)`

	ts := e.Timestamp.Format(time.RFC3339Nano)

	_, err := r.db.ExecContext(ctx, query,
		ts, nullableStr(e.Source), e.Level, e.Message, nullableStr(e.DetailJSON),
	)
	if err != nil {
		return fmt.Errorf("保存事件日志失败: %w", err)
	}
	return nil
}

// ListRecent 查询最近的事件日志记录，按时间降序排列，limit 最大值为 500。
func (r *EventLogRepository) ListRecent(ctx context.Context, limit int) ([]ports.EventLogRecord, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 500 {
		limit = 500
	}

	const query = `
		SELECT id, ts, source, level, message, detail_json
		FROM event_log
		ORDER BY ts DESC
		LIMIT ?`

	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("查询事件日志列表失败: %w", err)
	}
	defer rows.Close()

	var records []ports.EventLogRecord
	for rows.Next() {
		var (
			dbID                                                        int64
			tsStr, level, message                                       string
			sourceStr, detailJSONStr                                    sql.NullString
		)

		err := rows.Scan(&dbID, &tsStr, &sourceStr, &level, &message, &detailJSONStr)
		if err != nil {
			return nil, fmt.Errorf("扫描事件日志行失败: %w", err)
		}

		ts, _ := time.Parse(time.RFC3339Nano, tsStr)

		records = append(records, ports.EventLogRecord{
			Timestamp:  ts,
			Source:     sourceStr.String,
			Level:      level,
			Message:    message,
			DetailJSON: detailJSONStr.String,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历事件日志行失败: %w", err)
	}

	if records == nil {
		records = []ports.EventLogRecord{}
	}
	return records, nil
}
