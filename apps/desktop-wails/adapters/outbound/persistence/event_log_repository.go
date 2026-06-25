package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"w497/desktop-wails/ports"
)

type EventLogRepository struct {
	db *sql.DB
}

func NewEventLogRepository(db *sql.DB) *EventLogRepository {
	return &EventLogRepository{db: db}
}

func (r *EventLogRepository) Save(ctx context.Context, e ports.EventLogRecord) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO event_log (ts, source, level, message, detail_json)
VALUES (?, ?, ?, ?, ?)
`, formatTime(e.Timestamp), e.Source, e.Level, e.Message, e.DetailJSON)
	if err != nil {
		return fmt.Errorf("保存事件日志失败: %w", err)
	}
	return nil
}

func (r *EventLogRepository) ListRecent(ctx context.Context, limit int) ([]ports.EventLogRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT ts, source, level, message, detail_json
FROM event_log
ORDER BY ts DESC
LIMIT ?
`, limit)
	if err != nil {
		return nil, fmt.Errorf("查询事件日志失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	records := make([]ports.EventLogRecord, 0)
	for rows.Next() {
		var record ports.EventLogRecord
		var ts string
		if err := rows.Scan(&ts, &record.Source, &record.Level, &record.Message, &record.DetailJSON); err != nil {
			return nil, fmt.Errorf("扫描事件日志失败: %w", err)
		}
		parsed, err := parseTime(ts)
		if err != nil {
			return nil, fmt.Errorf("解析事件日志时间失败: %w", err)
		}
		record.Timestamp = parsed
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历事件日志失败: %w", err)
	}
	return records, nil
}
