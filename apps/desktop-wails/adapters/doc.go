// Package adapters 是适配器层。
//
// 子目录划分：
//   - inbound/           ：入站适配器（面向 UI 和应用入口）
//     - wails/           ：Wails v3 桥接层（App 容器 + Services）
//     - wsx/             ：WebSocket Hub（实时推送）
//   - outbound/          ：出站适配器（面向外部系统）
//     - device/          ：各设备驱动（实现 ports.IDevice）
//     - persistence/     ：SQLite 持久化（实现 ports.ITaskRepository）
//     - eventbus/        ：进程内事件总线（实现 ports.IEventBus）
//     - report/          ：Excel 报表（实现 ports.IReportExporter，待实现）
//
// 本层禁止包含领域业务逻辑，仅做协议翻译、IO、序列化等技术工作。
package adapters
