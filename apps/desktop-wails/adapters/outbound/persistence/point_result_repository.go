package persistence

import (
	"context"
	"database/sql"
	"fmt"

	domaintest "w497/desktop-wails/core/test"
)

type PointResultRepository struct {
	db *sql.DB
}

func NewPointResultRepository(db *sql.DB) *PointResultRepository {
	return &PointResultRepository{db: db}
}

func (r *PointResultRepository) Save(ctx context.Context, taskID string, result domaintest.PointResult) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO point_result (
    task_id, idx, angle_deg, displacement_m,
    v_calc_avg, v_dut_avg, dev_abs, dev_rel,
    stddev, sample_count, stable_state, pass
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		taskID,
		result.PointIndex,
		result.AngleDeg,
		result.DisplacementM,
		result.VCalcAvg,
		result.VDUTAvg,
		result.DevAbs,
		result.DevRel,
		result.Stddev,
		result.SampleCount,
		result.StableState,
		boolInt(result.Passed),
	)
	if err != nil {
		return 0, fmt.Errorf("保存点位结果失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("读取点位结果 ID 失败: %w", err)
	}
	return id, nil
}

func (r *PointResultRepository) ListByTaskID(ctx context.Context, taskID string) ([]domaintest.PointResult, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT task_id, idx, angle_deg, displacement_m,
       v_calc_avg, v_dut_avg, dev_abs, dev_rel,
       stddev, sample_count, stable_state, pass
FROM point_result
WHERE task_id = ?
ORDER BY idx ASC
`, taskID)
	if err != nil {
		return nil, fmt.Errorf("查询点位结果失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	results := make([]domaintest.PointResult, 0)
	for rows.Next() {
		var result domaintest.PointResult
		var passed int
		if err := rows.Scan(
			&result.TaskID,
			&result.PointIndex,
			&result.AngleDeg,
			&result.DisplacementM,
			&result.VCalcAvg,
			&result.VDUTAvg,
			&result.DevAbs,
			&result.DevRel,
			&result.Stddev,
			&result.SampleCount,
			&result.StableState,
			&passed,
		); err != nil {
			return nil, fmt.Errorf("扫描点位结果失败: %w", err)
		}
		result.Passed = passed != 0
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历点位结果失败: %w", err)
	}
	return results, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
