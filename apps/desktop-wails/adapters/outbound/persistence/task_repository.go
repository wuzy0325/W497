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

// TaskRepository 测试任务仓储，基于 SQLite 实现 ports.ITaskRepository。
//
// 每条任务记录对应 task 表的一行，Points 和 PointResult 由独立的仓储管理。
type TaskRepository struct {
	db *sql.DB
}

// NewTaskRepository 创建 TaskRepository。
func NewTaskRepository(db *sql.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

// Save 插入或更新一条测试任务记录。
// 若主键冲突则执行全字段更新（UPSERT 语义）。
func (r *TaskRepository) Save(ctx context.Context, t *domaintest.Task) error {
	const query = `
		INSERT INTO task (
			id, code, name, operator, dut_sn,
			v_target, stable_eps, stable_keep_s, stable_timeout_s,
			sample_window_s, pid_kp, pid_ki, pid_kd, pass_threshold,
			env_p0, env_t0, env_rh0,
			start_at, end_at, status, conclusion, created_at
		) VALUES (
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?,
			?, ?, ?, ?, ?
		) ON CONFLICT(id) DO UPDATE SET
			code             = excluded.code,
			name             = excluded.name,
			operator         = excluded.operator,
			dut_sn           = excluded.dut_sn,
			v_target         = excluded.v_target,
			stable_eps       = excluded.stable_eps,
			stable_keep_s    = excluded.stable_keep_s,
			stable_timeout_s = excluded.stable_timeout_s,
			sample_window_s  = excluded.sample_window_s,
			pid_kp           = excluded.pid_kp,
			pid_ki           = excluded.pid_ki,
			pid_kd           = excluded.pid_kd,
			pass_threshold   = excluded.pass_threshold,
			env_p0           = excluded.env_p0,
			env_t0           = excluded.env_t0,
			env_rh0          = excluded.env_rh0,
			start_at         = excluded.start_at,
			end_at           = excluded.end_at,
			status           = excluded.status,
			conclusion       = excluded.conclusion`

	conclusion := t.Conclusion
	if conclusion == "unknown" {
		conclusion = ""
	}

	_, err := r.db.ExecContext(ctx, query,
		t.ID, t.Code, nullableStr(t.Name),
		nullableStr(t.Operator), nullableStr(t.DUTSN),
		t.Config.TargetVelocity,
		t.Config.StableEps, t.Config.StableKeep.Seconds(),
		t.Config.StableTimeout.Seconds(), t.Config.SampleWindow.Seconds(),
		t.Config.PIDKp, t.Config.PIDKi, t.Config.PIDKd,
		t.Config.PassThreshold,
		0.0, 0.0, 0.0,
		timePtrToStrPtr(t.StartAt), timePtrToStrPtr(t.EndAt),
		string(t.Status), conclusion,
		t.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("保存任务失败: %w", err)
	}
	return nil
}

// FindByID 根据主键查询任务。
// 当记录不存在时返回 sql.ErrNoRows 包装的错误。
func (r *TaskRepository) FindByID(ctx context.Context, id string) (*domaintest.Task, error) {
	const query = `
		SELECT
			id, code, name, operator, dut_sn,
			v_target, stable_eps, stable_keep_s, stable_timeout_s,
			sample_window_s, pid_kp, pid_ki, pid_kd, pass_threshold,
			start_at, end_at, status, conclusion, created_at
		FROM task WHERE id = ?`

	var (
		code, statusStr, createdAtStr string
		name, operator, dutSN         sql.NullString
		startAtStr, endAtStr          sql.NullString
		conclusionStr                 sql.NullString
		vTarget                       float64
		stableEps, stableKeepS, stableTimeoutS, sampleWindowS sql.NullFloat64
		pidKp, pidKi, pidKd, passThreshold                   sql.NullFloat64
	)

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&id, &code, &name, &operator, &dutSN,
		&vTarget, &stableEps, &stableKeepS, &stableTimeoutS,
		&sampleWindowS, &pidKp, &pidKi, &pidKd, &passThreshold,
		&startAtStr, &endAtStr, &statusStr, &conclusionStr, &createdAtStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("任务 %s 未找到: %w", id, sql.ErrNoRows)
		}
		return nil, fmt.Errorf("查询任务失败: %w", err)
	}

	createdAt, _ := time.Parse(time.RFC3339Nano, createdAtStr)

	conclusion := conclusionStr.String
	if conclusion == "" {
		conclusion = "unknown"
	}

	task := &domaintest.Task{
		ID:         id,
		Code:       code,
		Name:       name.String,
		Operator:   operator.String,
		DUTSN:      dutSN.String,
		Status:     domaintest.TaskStatus(statusStr),
		Conclusion: conclusion,
		Config: domaintest.TaskConfig{
			TargetVelocity: vTarget,
			StableEps:      stableEps.Float64,
			StableKeep:     durationFromSeconds(stableKeepS.Float64),
			StableTimeout:  durationFromSeconds(stableTimeoutS.Float64),
			SampleWindow:   durationFromSeconds(sampleWindowS.Float64),
			PIDKp:          pidKp.Float64,
			PIDKi:          pidKi.Float64,
			PIDKd:          pidKd.Float64,
			PassThreshold:  passThreshold.Float64,
		},
		CreatedAt: createdAt,
		StartAt:   strPtrToTimePtr(startAtStr),
		EndAt:     strPtrToTimePtr(endAtStr),
	}

	return task, nil
}

// List 根据过滤条件查询任务列表，返回按创建时间降序排列的结果。
func (r *TaskRepository) List(ctx context.Context, filter ports.TaskFilter) ([]*domaintest.Task, error) {
	var (
		conditions []string
		args       []any
	)

	if filter.Operator != "" {
		conditions = append(conditions, "operator = ?")
		args = append(args, filter.Operator)
	}
	if filter.DUTSN != "" {
		conditions = append(conditions, "dut_sn = ?")
		args = append(args, filter.DUTSN)
	}
	if filter.Passed != nil {
		if *filter.Passed {
			conditions = append(conditions, "conclusion = 'pass'")
		} else {
			conditions = append(conditions, "conclusion = 'fail'")
		}
	}

	query := `
		SELECT
			id, code, name, operator, dut_sn,
			v_target, stable_eps, stable_keep_s, stable_timeout_s,
			sample_window_s, pid_kp, pid_ki, pid_kd, pass_threshold,
			start_at, end_at, status, conclusion, created_at
		FROM task`

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询任务列表失败: %w", err)
	}
	defer rows.Close()

	var tasks []*domaintest.Task
	for rows.Next() {
		var (
			id, code, statusStr, createdAtStr string
			name, operator, dutSN             sql.NullString
			startAtStr, endAtStr              sql.NullString
			conclusionStr                     sql.NullString
			vTarget                           float64
			stableEps, stableKeepS, stableTimeoutS, sampleWindowS sql.NullFloat64
			pidKp, pidKi, pidKd, passThreshold                   sql.NullFloat64
		)

		err := rows.Scan(
			&id, &code, &name, &operator, &dutSN,
			&vTarget, &stableEps, &stableKeepS, &stableTimeoutS,
			&sampleWindowS, &pidKp, &pidKi, &pidKd, &passThreshold,
			&startAtStr, &endAtStr, &statusStr, &conclusionStr, &createdAtStr,
		)
		if err != nil {
			return nil, fmt.Errorf("扫描任务行失败: %w", err)
		}

		createdAt, _ := time.Parse(time.RFC3339Nano, createdAtStr)

		conclusion := conclusionStr.String
		if conclusion == "" {
			conclusion = "unknown"
		}

		task := &domaintest.Task{
			ID:         id,
			Code:       code,
			Name:       name.String,
			Operator:   operator.String,
			DUTSN:      dutSN.String,
			Status:     domaintest.TaskStatus(statusStr),
			Conclusion: conclusion,
			Config: domaintest.TaskConfig{
				TargetVelocity: vTarget,
				StableEps:      stableEps.Float64,
				StableKeep:     durationFromSeconds(stableKeepS.Float64),
				StableTimeout:  durationFromSeconds(stableTimeoutS.Float64),
				SampleWindow:   durationFromSeconds(sampleWindowS.Float64),
				PIDKp:          pidKp.Float64,
				PIDKi:          pidKi.Float64,
				PIDKd:          pidKd.Float64,
				PassThreshold:  passThreshold.Float64,
			},
			CreatedAt: createdAt,
			StartAt:   strPtrToTimePtr(startAtStr),
			EndAt:     strPtrToTimePtr(endAtStr),
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历任务行失败: %w", err)
	}

	if tasks == nil {
		tasks = []*domaintest.Task{}
	}
	return tasks, nil
}

// Delete 根据主键删除任务。
func (r *TaskRepository) Delete(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM task WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("删除任务失败: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("任务 %s 未找到: %w", id, sql.ErrNoRows)
	}
	return nil
}

// --- 辅助函数 ---

// timePtrToStrPtr 将 *time.Time 转换为 *string（RFC3339Nano 格式），
// 用于将可空时间字段写入数据库。
func timePtrToStrPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339Nano)
	return &s
}

// strPtrToTimePtr 将数据库中读出的可空时间字符串还原为 *time.Time。
func strPtrToTimePtr(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s.String)
	if err != nil {
		return nil
	}
	return &t
}

// nullableStr 将非空字符串转为 *string，空字符串转为 nil，
// 以便存入数据库时写为 NULL。
func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// durationFromSeconds 将秒数（float64）转换为 time.Duration。
func durationFromSeconds(s float64) time.Duration {
	return time.Duration(s * float64(time.Second))
}
