package testtask

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/require"
)

type memoryTaskRepo struct {
	mu    sync.Mutex
	tasks map[string]*domaintest.Task
}

func newMemoryTaskRepo() *memoryTaskRepo {
	return &memoryTaskRepo{tasks: map[string]*domaintest.Task{}}
}

func (r *memoryTaskRepo) Save(_ context.Context, task *domaintest.Task) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *task
	r.tasks[task.ID] = &cp
	return nil
}

func (r *memoryTaskRepo) FindByID(_ context.Context, id string) (*domaintest.Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	task, ok := r.tasks[id]
	if !ok {
		return nil, errors.New("missing")
	}
	cp := *task
	return &cp, nil
}

func (r *memoryTaskRepo) List(context.Context, ports.TaskFilter) ([]*domaintest.Task, error) {
	return nil, nil
}

func (r *memoryTaskRepo) Delete(context.Context, string) error { return nil }

type memoryPointRepo struct {
	mu      sync.Mutex
	results []domaintest.PointResult
}

func (r *memoryPointRepo) Save(_ context.Context, taskID string, result domaintest.PointResult) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result.TaskID = taskID
	r.results = append(r.results, result)
	return int64(len(r.results)), nil
}

func (r *memoryPointRepo) ListByTaskID(_ context.Context, taskID string) ([]domaintest.PointResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domaintest.PointResult, 0)
	for _, result := range r.results {
		if result.TaskID == taskID {
			out = append(out, result)
		}
	}
	return out, nil
}

type memorySampleRepo struct {
	mu      sync.Mutex
	samples []domaintest.Sample
}

func (r *memorySampleRepo) SaveBatch(_ context.Context, _ int64, samples []domaintest.Sample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples = append(r.samples, samples...)
	return nil
}

func (r *memorySampleRepo) ListByPointResultID(context.Context, int64) ([]domaintest.Sample, error) {
	return nil, nil
}

type memoryEventRepo struct{}

func (memoryEventRepo) Save(context.Context, ports.EventLogRecord) error { return nil }
func (memoryEventRepo) ListRecent(context.Context, int) ([]ports.EventLogRecord, error) {
	return nil, nil
}

type memoryBus struct {
	mu     sync.Mutex
	events map[string][]any
}

func newMemoryBus() *memoryBus {
	return &memoryBus{events: map[string][]any{}}
}

func (b *memoryBus) Publish(topic string, payload any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events[topic] = append(b.events[topic], payload)
}

func (b *memoryBus) Subscribe(string) <-chan any    { return make(chan any) }
func (b *memoryBus) Unsubscribe(string, <-chan any) {}
func (b *memoryBus) Close() error                   { return nil }
func (b *memoryBus) count(topic string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.events[topic])
}

type fakeDeviceLookup struct {
	devices map[string]ports.IDevice
}

func (l fakeDeviceLookup) Get(id string) (ports.IDevice, bool) {
	dev, ok := l.devices[id]
	return dev, ok
}

func TestUseCase_StartCreatesTaskAndPublishesProgress(t *testing.T) {
	tasks := newMemoryTaskRepo()
	points := &memoryPointRepo{}
	samples := &memorySampleRepo{}
	bus := newMemoryBus()
	uc := NewUseCase(Deps{Tasks: tasks, Points: points, Samples: samples, Events: memoryEventRepo{}, Devices: fakeDeviceLookup{devices: newFakeDevices()}, Bus: bus})

	resp, err := uc.Start(context.Background(), StartTaskRequest{Name: "Mock", Operator: "张三", DUTSN: "DUT-001", TargetVelocity: 1, Points: []float64{0}, StableKeepS: 0.01, StableTimeoutS: 0.2, SampleWindowS: 0.03})
	require.NoError(t, err)
	require.NotEmpty(t, resp.TaskID)
	require.NotEmpty(t, resp.Code)
	require.Eventually(t, func() bool {
		status := uc.Status()
		return status.Status == string(domaintest.TaskStatusCompleted)
	}, time.Second, 10*time.Millisecond)
	require.GreaterOrEqual(t, bus.count("task.progress"), 2)
	_, err = tasks.FindByID(context.Background(), resp.TaskID)
	require.NoError(t, err)
	require.NotEmpty(t, points.results)
	require.NotEmpty(t, samples.samples)
}

func TestUseCase_StartRejectsConcurrentTask(t *testing.T) {
	uc := NewUseCase(Deps{Tasks: newMemoryTaskRepo(), Points: &memoryPointRepo{}, Samples: &memorySampleRepo{}, Events: memoryEventRepo{}, Devices: fakeDeviceLookup{devices: newFakeDevices()}, Bus: newMemoryBus()})

	_, err := uc.Start(context.Background(), StartTaskRequest{Name: "Mock", TargetVelocity: 1, Points: []float64{0}, StableKeepS: 0.2, StableTimeoutS: 0.5, SampleWindowS: 0.2})
	require.NoError(t, err)
	_, err = uc.Start(context.Background(), StartTaskRequest{Name: "Mock2", TargetVelocity: 1, Points: []float64{0}})
	require.Error(t, err)
	require.NoError(t, uc.Stop(context.Background()))
}

func TestUseCase_StopAbortsRunningTask(t *testing.T) {
	uc := NewUseCase(Deps{Tasks: newMemoryTaskRepo(), Points: &memoryPointRepo{}, Samples: &memorySampleRepo{}, Events: memoryEventRepo{}, Devices: fakeDeviceLookup{devices: newFakeDevices()}, Bus: newMemoryBus()})

	_, err := uc.Start(context.Background(), StartTaskRequest{Name: "Mock", TargetVelocity: 1, Points: []float64{0}, StableKeepS: 0.3, StableTimeoutS: 1, SampleWindowS: 0.2})
	require.NoError(t, err)
	require.NoError(t, uc.Stop(context.Background()))
	require.Eventually(t, func() bool {
		return uc.Status().Status == string(domaintest.TaskStatusAborted)
	}, time.Second, 10*time.Millisecond)
}
