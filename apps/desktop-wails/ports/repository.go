package ports

import "context"

// TaskFilter 任务查询过滤器。
type TaskFilter struct {
	Operator string // 测试人
	DUTSN    string // 被测设备 SN
	Passed   *bool  // 是否合格（nil 表示不过滤）
}

// ITaskRepository 测试任务仓储接口。
//
// 当 core/test 聚合根实现完成后，any 将被替换为具体类型。
// 当前以 any 占位是为了让设备/PID 任务可以先行落地，避免循环依赖。
type ITaskRepository interface {
	Save(ctx context.Context, t any) error
	FindByID(ctx context.Context, id string) (any, error)
	List(ctx context.Context, filter TaskFilter) ([]any, error)
	Delete(ctx context.Context, id string) error
}
