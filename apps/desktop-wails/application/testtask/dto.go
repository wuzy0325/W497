// Package testtask 提供 W497 测试任务编排的用例层实现。
//
// 职责：
//   - 启动/停止测试任务
//   - 管理任务生命周期与点位执行状态机
//   - 集成 PID 实时闭环控制
//   - 聚合设备读数快照，供采样统计使用
//
// 遵守六边形架构：本层仅依赖 core/*（领域模型）和 ports/*（接口）。
// 禁止 import 任何 adapters 包。
package testtask

// StartTaskRequest 启动测试任务的请求 DTO。
type StartTaskRequest struct {
	Name           string    `json:"name"`
	Operator       string    `json:"operator"`
	DUTSN          string    `json:"dutSn"`
	TargetVelocity float64   `json:"targetVelocity"`
	Points         []float64 `json:"points"`
	StableEps      float64   `json:"stableEps"`
	StableKeepS    float64   `json:"stableKeepS"`
	StableTimeoutS float64   `json:"stableTimeoutS"`
	SampleWindowS  float64   `json:"sampleWindowS"`
	PassThreshold  float64   `json:"passThreshold"`
	RadiusM        float64   `json:"radiusM"`
	PIDKp          float64   `json:"pidKp"`
	PIDKi          float64   `json:"pidKi"`
	PIDKd          float64   `json:"pidKd"`
}

// StartTaskResponse 启动测试任务的响应 DTO。
type StartTaskResponse struct {
	TaskID string `json:"taskId"`
	Code   string `json:"code"`
}

// ProgressDTO 任务进度推送 DTO。
type ProgressDTO struct {
	TaskID        string  `json:"taskId"`
	Status        string  `json:"status"`
	Stage         string  `json:"stage"`
	CurrentIndex  int     `json:"currentIndex"`
	Total         int     `json:"total"`
	Percent       float64 `json:"percent"`
	Message       string  `json:"message"`
	CurrentAngle  float64 `json:"currentAngle"`
	TargetVelocity float64 `json:"targetVelocity"`
}
