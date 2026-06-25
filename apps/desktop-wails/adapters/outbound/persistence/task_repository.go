package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"
)

var ErrTaskNotFound = errors.New("测试任务不存在")

type TaskRepository struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

func (r *TaskRepository) Save(ctx context.Context, t *domaintest.Task) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO task (
    id, code, name, operator, dut_sn, v_target,
    stable_eps, stable_keep_s, stable_timeout_s, sample_window_s,
    pid_kp, pid_ki, pid_kd, pass_threshold,
    start_at, end_at, status, conclusion, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    code = excluded.code,
    name = excluded.name,
    operator = excluded.operator,
    dut_sn = excluded.dut_sn,
    v_target = excluded.v_target,
    stable_eps = excluded.stable_eps,
    stable_keep_s = excluded.stable_keep_s,
    stable_timeout_s = excluded.stable_timeout_s,
    sample_window_s = excluded.sample_window_s,
    pid_kp = excluded.pid_kp,
    pid_ki = excluded.pid_ki,
    pid_kd = excluded.pid_kd,
    pass_threshold = excluded.pass_threshold,
    start_at = excluded.start_at,
    end_at = excluded.end_at,
    status = excluded.status,
    conclusion = excluded.conclusion,
    created_at = excluded.created_at
`,
		t.ID,
		t.Code,
		t.Name,
		t.Operator,
		t.DUTSN,
		t.Config.TargetVelocity,
		t.Config.StableEps,
		t.Config.StableKeep.Seconds(),
		t.Config.StableTimeout.Seconds(),
		t.Config.SampleWindow.Seconds(),
		t.Config.PIDKp,
		t.Config.PIDKi,
		t.Config.PIDKd,
		t.Config.PassThreshold,
		formatOptionalTime(t.StartAt),
		formatOptionalTime(t.EndAt),
		string(t.Status),
		t.Conclusion,
		formatTime(t.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("保存测试任务失败: %w", err)
	}
	return nil
}

func (r *TaskRepository) FindByID(ctx context.Context, id string) (*domaintest.Task, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, code, name, operator, dut_sn, v_target,
       stable_eps, stable_keep_s, stable_timeout_s, sample_window_s,
       pid_kp, pid_ki, pid_kd, pass_threshold,
       start_at, end_at, status, conclusion, created_at
FROM task
WHERE id = ?
`, id)
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	return task, nil
}

func (r *TaskRepository) List(ctx context.Context, filter ports.TaskFilter) ([]*domaintest.Task, error) {
	query := `
SELECT id, code, name, operator, dut_sn, v_target,
       stable_eps, stable_keep_s, stable_timeout_s, sample_window_s,
       pid_kp, pid_ki, pid_kd, pass_threshold,
       start_at, end_at, status, conclusion, created_at
FROM task`
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if filter.Operator != "" {
		where = append(where, "operator = ?")
		args = append(args, filter.Operator)
	}
	if filter.DUTSN != "" {
		where = append(where, "dut_sn = ?")
		args = append(args, filter.DUTSN)
	}
	if filter.Passed != nil {
		if *filter.Passed {
			where = append(where, "conclusion = ?")
			args = append(args, "pass")
		} else {
			where = append(where, "conclusion = ?")
			args = append(args, "fail")
		}
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询测试任务列表失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	tasks := make([]*domaintest.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历测试任务列表失败: %w", err)
	}
	return tasks, nil
}

func (r *TaskRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM task WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("删除测试任务失败: %w", err)
	}
	return nil
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*domaintest.Task, error) {
	var task domaintest.Task
	var targetVelocity float64
	var stableEps sql.NullFloat64
	var stableKeepS sql.NullFloat64
	var stableTimeoutS sql.NullFloat64
	var sampleWindowS sql.NullFloat64
	var pidKp sql.NullFloat64
	var pidKi sql.NullFloat64
	var pidKd sql.NullFloat64
	var passThreshold sql.NullFloat64
	var startAt sql.NullString
	var endAt sql.NullString
	var createdAt string
	var status string

	if err := scanner.Scan(
		&task.ID,
		&task.Code,
		&task.Name,
		&task.Operator,
		&task.DUTSN,
		&targetVelocity,
		&stableEps,
		&stableKeepS,
		&stableTimeoutS,
		&sampleWindowS,
		&pidKp,
		&pidKi,
		&pidKd,
		&passThreshold,
		&startAt,
		&endAt,
		&status,
		&task.Conclusion,
		&createdAt,
	); err != nil {
		return nil, err
	}

	task.Status = domaintest.TaskStatus(status)
	task.Config = domaintest.ApplyDefaults(domaintest.TaskConfig{
		TargetVelocity: targetVelocity,
		StableEps:      nullFloat(stableEps),
		StableKeep:     secondsDuration(stableKeepS),
		StableTimeout:  secondsDuration(stableTimeoutS),
		SampleWindow:   secondsDuration(sampleWindowS),
		PIDKp:          nullFloat(pidKp),
		PIDKi:          nullFloat(pidKi),
		PIDKd:          nullFloat(pidKd),
		PassThreshold:  nullFloat(passThreshold),
	})

	parsedCreatedAt, err := parseTime(createdAt)
	if err != nil {
		return nil, fmt.Errorf("解析任务创建时间失败: %w", err)
	}
	task.CreatedAt = parsedCreatedAt

	if startAt.Valid && startAt.String != "" {
		parsed, err := parseTime(startAt.String)
		if err != nil {
			return nil, fmt.Errorf("解析任务开始时间失败: %w", err)
		}
		task.StartAt = &parsed
	}
	if endAt.Valid && endAt.String != "" {
		parsed, err := parseTime(endAt.String)
		if err != nil {
			return nil, fmt.Errorf("解析任务结束时间失败: %w", err)
		}
		task.EndAt = &parsed
	}
	return &task, nil
}

func nullFloat(v sql.NullFloat64) float64 {
	if !v.Valid {
		return 0
	}
	return v.Float64
}

func secondsDuration(v sql.NullFloat64) time.Duration {
	if !v.Valid {
		return 0
	}
	return time.Duration(v.Float64 * float64(time.Second))
}

func formatOptionalTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, s)
}
