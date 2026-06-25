package ports

import (
	"context"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"
)

type compileTimeTaskRepository struct{}

func (compileTimeTaskRepository) Save(context.Context, *domaintest.Task) error { return nil }
func (compileTimeTaskRepository) FindByID(context.Context, string) (*domaintest.Task, error) {
	return &domaintest.Task{}, nil
}
func (compileTimeTaskRepository) List(context.Context, TaskFilter) ([]*domaintest.Task, error) {
	return []*domaintest.Task{{ID: "task-1"}}, nil
}
func (compileTimeTaskRepository) Delete(context.Context, string) error { return nil }

type compileTimePointResultRepository struct{}

func (compileTimePointResultRepository) Save(context.Context, string, domaintest.PointResult) (int64, error) {
	return 1, nil
}
func (compileTimePointResultRepository) ListByTaskID(context.Context, string) ([]domaintest.PointResult, error) {
	return []domaintest.PointResult{{PointIndex: 1}}, nil
}

type compileTimeSampleRepository struct{}

func (compileTimeSampleRepository) SaveBatch(context.Context, int64, []domaintest.Sample) error {
	return nil
}
func (compileTimeSampleRepository) ListByPointResultID(context.Context, int64) ([]domaintest.Sample, error) {
	return []domaintest.Sample{{Timestamp: time.Now(), VCalc: 5}}, nil
}

type compileTimeEventLogRepository struct{}

func (compileTimeEventLogRepository) Save(context.Context, EventLogRecord) error { return nil }
func (compileTimeEventLogRepository) ListRecent(context.Context, int) ([]EventLogRecord, error) {
	return []EventLogRecord{{Timestamp: time.Now(), Message: "测试事件"}}, nil
}

func TestRepositoryInterfacesUseDomainTypes(t *testing.T) {
	var tasks ITaskRepository = compileTimeTaskRepository{}
	var points IPointResultRepository = compileTimePointResultRepository{}
	var samples ISampleRepository = compileTimeSampleRepository{}
	var events IEventLogRepository = compileTimeEventLogRepository{}
	ctx := context.Background()
	boolFilter := true

	domainTask := &domaintest.Task{ID: "task-1"}
	if err := tasks.Save(ctx, domainTask); err != nil {
		t.Fatal(err)
	}
	foundTask, err := tasks.FindByID(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	foundTask.Status = domaintest.TaskStatusRunning
	listedTasks, err := tasks.List(ctx, TaskFilter{Operator: "张三", DUTSN: "DUT-001", Passed: &boolFilter})
	if err != nil {
		t.Fatal(err)
	}
	_ = listedTasks[0].ID

	pointID, err := points.Save(ctx, "task-1", domaintest.PointResult{TaskID: "task-1", PointIndex: 1})
	if err != nil {
		t.Fatal(err)
	}
	listedPoints, err := points.ListByTaskID(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	_ = listedPoints[0].PointIndex

	if err := samples.SaveBatch(ctx, pointID, []domaintest.Sample{{Timestamp: time.Now(), VCalc: 5}}); err != nil {
		t.Fatal(err)
	}
	listedSamples, err := samples.ListByPointResultID(ctx, pointID)
	if err != nil {
		t.Fatal(err)
	}
	_ = listedSamples[0].VCalc

	logRecord := EventLogRecord{Timestamp: time.Now(), Source: "test", Level: "info", Message: "测试事件", DetailJSON: "{}"}
	if err := events.Save(ctx, logRecord); err != nil {
		t.Fatal(err)
	}
	listedEvents, err := events.ListRecent(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	_ = listedEvents[0].Message
}
