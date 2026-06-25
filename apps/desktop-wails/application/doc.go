// Package application 是应用用例编排层。
//
// 每个用例聚焦一个完整的业务动作（如启动测试、暂停 PID、查询历史），
// 通过构造函数注入 ports 接口，组合 core 领域服务完成业务流程。
// 本层不直接依赖任何 adapters 实现。
package application
