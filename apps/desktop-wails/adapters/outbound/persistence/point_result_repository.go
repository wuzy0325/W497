package persistence

import (
	"context"
	"database/sql"
	"fmt"

	domaintest "w497/desktop-wails/core/test"
)

// PointResultRepository 点位结果仓储，基于 SQLite 实现 ports.IPointResultRepository。
//
// 每条记录对应 point_result 表的一行，原始采样数据由 SampleRepository 管理。
type PointResultRepository struct {
	db *sql.DB
}

// NewPointResultRepository 创建 PointResultRepository。
func NewPointResultRepository(db *sql.DB) *PointResultRepository {
	return &PointResultRepository{db: db}
}

// Save 插入一条点位结果记录并返回自增 ID。
func (r *PointResultRepository) Save(ctx context.Context, taskID string, result domaintest.PointResult) (int64, error) {
	const query = `
		INSERT INTO point_result (
			task_id, idx, angle_deg, displacement_m,
			v_calc_avg, v_dut_avg, dev_abs, dev_rel,
			stddev, sample_count, stable_state, pass
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	var passVal int64
	if result.Passed {
		passVal = 1
	}

	stableState := result.StableState
	if stableState == "" {
		stableState = "unknown"
	}

	res, err := r.db.ExecContext(ctx, query,
		taskID, result.PointIndex, result.AngleDeg, result.DisplacementM,
		result.VCalcAvg, result.VDUTAvg, result.DevAbs, result.DevRel,
		result.Stddev, result.SampleCount, stableState, passVal,
	)
	if err != nil {
		return 0, fmt.Errorf("保存点位结果失败: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("获取点位结果自增 ID 失败: %w", err)
	}
	return id, nil
}

// ListByTaskID 查询指定任务的所有点位结果，按 idx 升序返回。
func (r *PointResultRepository) ListByTaskID(ctx context.Context, taskID string) ([]domaintest.PointResult, error) {
	const query = `
		SELECT
			id, task_id, idx, angle_deg, displacement_m,
			v_calc_avg, v_dut_avg, dev_abs, dev_rel,
			stddev, sample_count, stable_state, pass
		FROM point_result
		WHERE task_id = ?
		ORDER BY idx ASC`

	rows, err := r.db.QueryContext(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("查询点位结果列表失败: %w", err)
	}
	defer rows.Close()

	var results []domaintest.PointResult
	for rows.Next() {
		var (
			dbID                                                              int64
			taskIDVal                                                         string
			idx                                                               int
			angleDeg, displacementM, vCalcAvg, vDutAvg, devAbs, devRel, stddev float64
			sampleCount                                                       int
			stableState                                                       string
			passVal                                                           sql.NullInt64
		)

		err := rows.Scan(
			&dbID, &taskIDVal, &idx, &angleDeg, &displacementM,
			&vCalcAvg, &vDutAvg, &devAbs, &devRel,
			&stddev, &sampleCount, &stableState, &passVal,
		)
		if err != nil {
			return nil, fmt.Errorf("扫描点位结果行失败: %w", err)
		}

		passed := passVal.Valid && passVal.Int64 == 1

		results = append(results, domaintest.PointResult{
			TaskID:        taskIDVal,
			PointIndex:    idx,
			AngleDeg:      angleDeg,
			DisplacementM: displacementM,
			VCalcAvg:      vCalcAvg,
			VDUTAvg:       vDutAvg,
			DevAbs:        devAbs,
			DevRel:        devRel,
			Stddev:        stddev,
			SampleCount:   sampleCount,
			StableState:   stableState,
			Passed:        passed,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历点位结果行失败: %w", err)
	}

	if results == nil {
		results = []domaintest.PointResult{}
	}
	return results, nil
}
