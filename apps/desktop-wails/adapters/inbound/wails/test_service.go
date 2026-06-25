package wails

import (
	"context"

	"w497/desktop-wails/application/testtask"
	"w497/desktop-wails/ports"
)

type testUseCase interface {
	Start(req testtask.StartTaskRequest) (testtask.StartTaskResponse, error)
	Stop() error
	Status() testtask.ProgressDTO
}

type useCaseAdapter struct {
	uc *testtask.UseCase
}

func (a useCaseAdapter) Start(req testtask.StartTaskRequest) (testtask.StartTaskResponse, error) {
	return a.uc.Start(context.Background(), req)
}

func (a useCaseAdapter) Stop() error {
	return a.uc.Stop(context.Background())
}

func (a useCaseAdapter) Status() testtask.ProgressDTO {
	return a.uc.Status()
}

// TestService 是测试编排相关的前端服务。
type TestService struct {
	uc     testUseCase
	logger ports.ILogger
}

// NewTestService 构造 TestService。
func NewTestService(uc testUseCase, logger ports.ILogger) *TestService {
	return &TestService{uc: uc, logger: logger}
}

func NewTestServiceFromUseCase(uc *testtask.UseCase, logger ports.ILogger) *TestService {
	return NewTestService(useCaseAdapter{uc: uc}, logger)
}

// StartTask 启动测试任务。
func (s *TestService) StartTask(req testtask.StartTaskRequest) (testtask.StartTaskResponse, error) {
	if s.logger != nil {
		s.logger.Info("StartTask 调用", ports.F("name", req.Name))
	}
	return s.uc.Start(req)
}

// StopTask 停止测试任务。
func (s *TestService) StopTask() error {
	return s.uc.Stop()
}

// Status 返回当前测试任务状态。
func (s *TestService) Status() testtask.ProgressDTO {
	return s.uc.Status()
}
