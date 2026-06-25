package backend

import (
	"errors"

	"w497/desktop-wails/ports"
)

// TestService 是测试编排相关的前端服务（占位）。
//
// 完整功能（StartTask/PauseTask/ResumeTask/StopTask）将在下一计划
// 「业务用例 + 测试编排 + 报表」中补全。
type TestService struct {
	logger ports.ILogger
}

// NewTestService 构造 TestService。
func NewTestService(logger ports.ILogger) *TestService {
	return &TestService{logger: logger}
}

// StartTask 启动测试任务（占位）。
func (s *TestService) StartTask(taskName string) error {
	if s.logger != nil {
		s.logger.Info("StartTask 调用 (占位)", ports.F("name", taskName))
	}
	return errors.New("StartTask 尚未实现：将在下一计划补全")
}

// StopTask 停止测试任务（占位）。
func (s *TestService) StopTask() error {
	return errors.New("StopTask 尚未实现：将在下一计划补全")
}
