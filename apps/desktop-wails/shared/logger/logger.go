// Package logger 提供基于 uber-go/zap 的 ILogger 实现。
//
// 设计要点：
//   - 实现 ports.ILogger，使上层透明依赖接口
//   - 提供 New() 生产环境 logger 与 NewDevelopment() 开发态 logger
//   - With 返回的子 logger 携带固定字段，便于按模块加 tag
//   - 内部 toZap 函数把 ports.LogField 转 zap.Field，零反射成本
package logger

import (
	"go.uber.org/zap"

	"w497/desktop-wails/ports"
)

// zapLogger 是 ports.ILogger 的 zap 实现。
type zapLogger struct {
	z *zap.Logger
}

// New 构造生产环境 logger（JSON 输出、Info 起步）。
func New() (ports.ILogger, error) {
	z, err := zap.NewProduction()
	if err != nil {
		return nil, err
	}
	return &zapLogger{z: z}, nil
}

// NewDevelopment 构造开发态 logger（彩色文本、Debug 起步）。
func NewDevelopment() (ports.ILogger, error) {
	z, err := zap.NewDevelopment()
	if err != nil {
		return nil, err
	}
	return &zapLogger{z: z}, nil
}

// Debug 输出 debug 级别日志。
func (l *zapLogger) Debug(msg string, fields ...ports.LogField) {
	l.z.Debug(msg, toZap(fields)...)
}

// Info 输出 info 级别日志。
func (l *zapLogger) Info(msg string, fields ...ports.LogField) {
	l.z.Info(msg, toZap(fields)...)
}

// Warn 输出 warn 级别日志。
func (l *zapLogger) Warn(msg string, fields ...ports.LogField) {
	l.z.Warn(msg, toZap(fields)...)
}

// Error 输出 error 级别日志。
func (l *zapLogger) Error(msg string, fields ...ports.LogField) {
	l.z.Error(msg, toZap(fields)...)
}

// With 返回带固定字段的子 logger。
func (l *zapLogger) With(fields ...ports.LogField) ports.ILogger {
	return &zapLogger{z: l.z.With(toZap(fields)...)}
}

// toZap 把 ports.LogField 切片转换为 zap.Field 切片。
func toZap(fs []ports.LogField) []zap.Field {
	out := make([]zap.Field, 0, len(fs))
	for _, f := range fs {
		out = append(out, zap.Any(f.Key, f.Value))
	}
	return out
}
