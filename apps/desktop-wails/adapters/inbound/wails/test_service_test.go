package wails

import (
	"testing"

	"w497/desktop-wails/application/testtask"

	"github.com/stretchr/testify/require"
)

type fakeTestUseCase struct {
	started  bool
	stopped  bool
	status   testtask.ProgressDTO
	lastReq  testtask.StartTaskRequest
	response testtask.StartTaskResponse
}

func (f *fakeTestUseCase) Start(req testtask.StartTaskRequest) (testtask.StartTaskResponse, error) {
	f.started = true
	f.lastReq = req
	return f.response, nil
}

func (f *fakeTestUseCase) Stop() error {
	f.stopped = true
	return nil
}

func (f *fakeTestUseCase) Status() testtask.ProgressDTO {
	return f.status
}

func TestTestService_StartStopAndStatus(t *testing.T) {
	uc := &fakeTestUseCase{response: testtask.StartTaskResponse{TaskID: "task-1", Code: "T001"}, status: testtask.ProgressDTO{TaskID: "task-1", Status: "running"}}
	service := NewTestService(uc, nil)

	resp, err := service.StartTask(testtask.StartTaskRequest{Name: "Mock", TargetVelocity: 5})
	require.NoError(t, err)
	require.True(t, uc.started)
	require.Equal(t, "Mock", uc.lastReq.Name)
	require.Equal(t, "task-1", resp.TaskID)

	require.Equal(t, "running", service.Status().Status)
	require.NoError(t, service.StopTask())
	require.True(t, uc.stopped)
}
