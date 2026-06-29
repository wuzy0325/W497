package wails

import (
	"context"
	"fmt"
	"strings"
	"time"

	"w497/desktop-wails/ports"
)

// EventLogQuery 事件日志查询条件。
//
// 设计要点：
//   - Limit 与底层 ListRecent 对齐：≤ 0 时使用默认值 50，> 500 时被仓储自动 clamp
//   - Level 在应用层做过滤（仓储接口暂未提供级别过滤参数）；
//     若需要按级别精确召回，调用方可适当调大 Limit 以保证可见数量
//   - Keyword 在应用层对 message 做大小写不敏感的子串匹配
type EventLogQuery struct {
	Limit   int    `json:"limit"`
	Level   string `json:"level"`
	Keyword string `json:"keyword"`
}

// EventLogDTO 事件日志的前端展示对象。
type EventLogDTO struct {
	Timestamp  string `json:"timestamp"`
	Source     string `json:"source"`
	Level      string `json:"level"`
	Message    string `json:"message"`
	DetailJSON string `json:"detailJson,omitempty"`
}

// EventService 历史事件日志查询服务。
//
// 职责：
//   - 透传 IEventLogRepository.ListRecent 的最近日志查询
//   - 在 Wails/应用层叠加级别与关键字过滤（仓储接口暂不提供这两项参数）
//   - 将领域 ports.EventLogRecord 转为前端友好的字符串 DTO
type EventService struct {
	events ports.IEventLogRepository
	logger ports.ILogger
}

// NewEventService 构造 EventService。
func NewEventService(events ports.IEventLogRepository, logger ports.ILogger) *EventService {
	return &EventService{events: events, logger: logger}
}

// ListRecent 查询最近事件日志，应用层过滤级别与关键字。
//
// 返回数据按时间降序（最新在前），与底层 ListRecent 保持一致。
func (s *EventService) ListRecent(q EventLogQuery) ([]EventLogDTO, error) {
	if s.logger != nil {
		s.logger.Info("EventService.ListRecent",
			ports.F("limit", q.Limit),
			ports.F("level", q.Level),
			ports.F("keyword", q.Keyword),
		)
	}

	// 仓储层会自动 clamp limit ∈ [1, 500]，这里只做语义补全
	records, err := s.events.ListRecent(context.Background(), q.Limit)
	if err != nil {
		return nil, fmt.Errorf("查询事件日志失败: %w", err)
	}

	wantLevel := strings.ToLower(strings.TrimSpace(q.Level))
	wantKeyword := strings.ToLower(strings.TrimSpace(q.Keyword))

	out := make([]EventLogDTO, 0, len(records))
	for _, r := range records {
		if wantLevel != "" && wantLevel != "all" && !matchEventLevel(r.Level, wantLevel) {
			continue
		}
		if wantKeyword != "" && !strings.Contains(strings.ToLower(r.Message), wantKeyword) {
			continue
		}
		out = append(out, EventLogDTO{
			Timestamp:  r.Timestamp.Format(time.RFC3339Nano),
			Source:     r.Source,
			Level:      r.Level,
			Message:    r.Message,
			DetailJSON: r.DetailJSON,
		})
	}
	return out, nil
}

// matchEventLevel 判断记录级别是否匹配目标过滤值。
//
// 规则：
//   - want == "warn"：匹配 "warn" / "warning"
//   - want == "error"：匹配 "error" / "err"
//   - 其它：全等比较（大小写不敏感）
func matchEventLevel(recordLevel, want string) bool {
	lv := strings.ToLower(strings.TrimSpace(recordLevel))
	switch want {
	case "warn":
		return lv == "warn" || lv == "warning"
	case "error":
		return lv == "error" || lv == "err"
	default:
		return lv == want
	}
}
