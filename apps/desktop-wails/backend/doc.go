// Package backend 是 Wails v3 桌面应用的桥接层。
//
// 职责：
//   - App 生命周期（Startup/Shutdown）
//   - 各 Service（前端可调用）的注册
//   - WebSocket Hub 启动
//
// 严格约束：本层不允许包含领域业务逻辑，仅做参数转换、
// 调用 usecase 用例，把 DTO 翻译为前端可消费的数据。
package backend
