package wails

import (
	"context"

	"w497/desktop-wails/application/testtask"
	"w497/desktop-wails/ports"
)

// TestService 是测试编排相关的前端服务。
type TestService struct {
	uc     *testtask.UseCase
	logger ports.ILogger
}

// NewTestService 构造 TestService。
func NewTestService(uc *testtask.UseCase, logger ports.ILogger) *TestService {
	return &TestService{uc: uc, logger: logger}
}

// StartTask 启动新的测试任务。
func (s *TestService) StartTask(req testtask.StartTaskRequest) (testtask.StartTaskResponse, error) {
	if s.logger != nil {
		s.logger.Info("StartTask 调用",
			ports.F("name", req.Name),
			ports.F("points", len(req.Points)),
		)
	}
	return s.uc.Start(context.Background(), req)
}

// StopTask 停止当前运行的测试任务。
func (s *TestService) StopTask() error {
	if s.logger != nil {
		s.logger.Info("StopTask 调用")
	}
	return s.uc.Stop()
}

// Status 返回当前任务进度。
func (s *TestService) Status() testtask.ProgressDTO {
	return s.uc.Status()
}

// PIDGainsRequest PID 在线调参请求 DTO（FR-PID-03）。
type PIDGainsRequest struct {
	Kp float64 `json:"kp"`
	Ki float64 `json:"ki"`
	Kd float64 `json:"kd"`
}

// ControlModeRequest 控制模式切换 DTO（FR-INV-04/05）。
type ControlModeRequest struct {
	Mode         string  `json:"mode"`
	ManualOutput float64 `json:"manualOutput"`
}

// SetPidGains 在线调整 PID 三项增益。
//
// 调试期前端可在任务未运行时调用；此时返回 nil 但不实际生效，
// 真正的参数会在 StartTask 时由 StartTaskRequest 注入。
func (s *TestService) SetPidGains(req PIDGainsRequest) error {
	if s.logger != nil {
		s.logger.Info("SetPidGains 调用",
			ports.F("kp", req.Kp), ports.F("ki", req.Ki), ports.F("kd", req.Kd),
		)
	}
	return s.uc.SetPidGains(req.Kp, req.Ki, req.Kd)
}

// SetControlMode 切换 PID 控制模式（auto / manual）。
func (s *TestService) SetControlMode(req ControlModeRequest) error {
	if s.logger != nil {
		s.logger.Info("SetControlMode 调用",
			ports.F("mode", req.Mode), ports.F("manualOutput", req.ManualOutput),
		)
	}
	return s.uc.SetControlMode(req.Mode, req.ManualOutput)
}
