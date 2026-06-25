package persistence

import (
	"context"
	"database/sql"
	"fmt"

	domaintest "w497/desktop-wails/core/test"
)

type SampleRepository struct {
	db *sql.DB
}

func NewSampleRepository(db *sql.DB) *SampleRepository {
	return &SampleRepository{db: db}
}

func (r *SampleRepository) SaveBatch(ctx context.Context, pointResultID int64, samples []domaintest.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开始保存采样事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO sample_raw (
    point_id, ts, delta_p, v_calc, v_dut,
    env_p, env_t, env_rh, angle_deg
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`)
	if err != nil {
		return fmt.Errorf("准备保存采样语句失败: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for _, sample := range samples {
		if _, err := stmt.ExecContext(ctx,
			pointResultID,
			formatTime(sample.Timestamp),
			sample.DeltaP,
			sample.VCalc,
			sample.VDUT,
			sample.EnvP,
			sample.EnvT,
			sample.EnvRH,
			sample.AngleDeg,
		); err != nil {
			return fmt.Errorf("保存采样数据失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交采样事务失败: %w", err)
	}
	return nil
}

func (r *SampleRepository) ListByPointResultID(ctx context.Context, pointResultID int64) ([]domaintest.Sample, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT ts, delta_p, v_calc, v_dut, env_p, env_t, env_rh, angle_deg
FROM sample_raw
WHERE point_id = ?
ORDER BY ts ASC
`, pointResultID)
	if err != nil {
		return nil, fmt.Errorf("查询采样数据失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	samples := make([]domaintest.Sample, 0)
	for rows.Next() {
		var sample domaintest.Sample
		var ts string
		if err := rows.Scan(
			&ts,
			&sample.DeltaP,
			&sample.VCalc,
			&sample.VDUT,
			&sample.EnvP,
			&sample.EnvT,
			&sample.EnvRH,
			&sample.AngleDeg,
		); err != nil {
			return nil, fmt.Errorf("扫描采样数据失败: %w", err)
		}
		parsed, err := parseTime(ts)
		if err != nil {
			return nil, fmt.Errorf("解析采样时间失败: %w", err)
		}
		sample.Timestamp = parsed
		samples = append(samples, sample)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历采样数据失败: %w", err)
	}
	return samples, nil
}
