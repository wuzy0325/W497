package ports

// LogField 结构化日志字段。
type LogField struct {
	Key   string
	Value any
}

// ILogger 日志接口。
//
// 实现方应保证：
//   - 多 goroutine 并发安全
//   - With 返回的子 logger 不污染父 logger
type ILogger interface {
	Debug(msg string, fields ...LogField)
	Info(msg string, fields ...LogField)
	Warn(msg string, fields ...LogField)
	Error(msg string, fields ...LogField)
	// With 返回带固定字段的子 logger，常用于按模块加 tag。
	With(fields ...LogField) ILogger
}

// F 便捷构造 LogField，等价于 LogField{Key: k, Value: v}。
func F(k string, v any) LogField { return LogField{Key: k, Value: v} }
