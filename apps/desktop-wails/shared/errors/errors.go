// Package errors 提供 W497 系统统一的 AppError 类型，用于跨层错误传递。
//
// 设计目标：
//   - 错误自带错误码（Code），便于前端识别与国际化
//   - 错误自带级别（Level），便于日志与告警分级
//   - 支持错误链：通过 Wrap / Unwrap，可用 errors.Is / errors.As 判定原因
//
// 推荐用法：
//
//	return errors.New("DEVICE_OPEN_TIMEOUT", "设备打开超时").
//	    WithLevel(errors.LevelError).
//	    Wrap(rawErr)
package errors

import "fmt"

// Level 错误严重级别。
type Level string

// 错误级别枚举。
const (
	LevelFatal    Level = "fatal"    // 不可恢复，进程退出
	LevelCritical Level = "critical" // 影响主流程，需要立即处理
	LevelError    Level = "error"    // 单次操作失败，可重试
	LevelWarn     Level = "warn"     // 偏差但可继续
)

// AppError 应用统一错误类型。
type AppError struct {
	Code    string // 错误码，如 DEVICE_OPEN_TIMEOUT
	Message string // 人类可读描述（中文）
	Level   Level  // 级别
	Cause   error  // 底层原因（可选）
}

// New 创建新的 AppError，默认级别 LevelError。
func New(code, message string) *AppError {
	return &AppError{Code: code, Message: message, Level: LevelError}
}

// WithLevel 链式设置错误级别。
func (e *AppError) WithLevel(l Level) *AppError {
	e.Level = l
	return e
}

// Wrap 链式包装底层错误。
func (e *AppError) Wrap(cause error) *AppError {
	e.Cause = cause
	return e
}

// Error 实现 error 接口。
func (e *AppError) Error() string {
	if e.Cause == nil {
		return fmt.Sprintf("[%s] %s", e.Code, e.Message)
	}
	return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
}

// Unwrap 支持 errors.Is / errors.As 判定底层原因。
func (e *AppError) Unwrap() error { return e.Cause }
