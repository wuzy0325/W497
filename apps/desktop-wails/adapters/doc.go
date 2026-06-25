// Package adapters 是适配器层（被驱动方与驱动方）。
//
// 子目录划分：
//   - device/      ：各设备驱动（实现 ports.IDevice）
//   - persistence/ ：SQLite 持久化（实现 ports.ITaskRepository）
//   - report/      ：Excel 报表（实现 ports.IReportExporter）
//   - eventbus/    ：进程内事件总线（实现 ports.IEventBus）
//
// 本层禁止包含领域业务逻辑，仅做协议翻译、IO、序列化等技术工作。
package adapters
