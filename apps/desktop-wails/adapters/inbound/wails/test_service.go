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
