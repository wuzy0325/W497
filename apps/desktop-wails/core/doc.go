// Package core 是 W497 系统的领域核心层。
//
// 本包及其所有子包仅包含：
//   - 纯函数（如物理计算、PID）
//   - 值对象（如 Velocity、Pressure 等强类型）
//   - 聚合根 / 实体（如 TestTask、Point）
//   - 领域服务与状态机（如测试编排）
//
// 严格约束：禁止 import 任何 I/O、设备 SDK、HTTP、数据库、日志库。
// 所有跨边界依赖必须通过 ports 层接口由外层注入。
package core
