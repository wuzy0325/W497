// Package shared 提供项目内通用的横切基础设施。
//
// 子目录划分：
//   - errors/ ：统一 AppError 类型与错误码
//   - logger/ ：基于 zap 的 ILogger 实现
//   - config/ ：配置加载
//
// 本包内容可被 adapters / usecase / backend 各层引用，
// 但不得反向依赖具体业务。
package shared
