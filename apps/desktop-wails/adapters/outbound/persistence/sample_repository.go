package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	domaintest "w497/desktop-wails/core/test"
)

// SampleRepository 原始采样数据仓储，基于 SQLite 实现 ports.ISampleRepository。
//
// 每条记录对应 sample_raw 表的一行，通过 point_id 外键关联到 point_result。
type SampleRepository struct {
	db *sql.DB
}

// NewSampleRepository 创建 SampleRepository。
func NewSampleRepository(db *sql.DB) *SampleRepository {
	return &SampleRepository{db: db}
}

// SaveBatch 在单个事务中批量保存采样数据。
func (r *SampleRepository) SaveBatch(ctx context.Context, pointResultID int64, samples []domaintest.Sample) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const query = `
		INSERT INTO sample_raw (point_id, ts, delta_p, v_calc, v_dut, env_p, env_t, env_rh, angle_deg)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("预编译采样插入语句失败: %w", err)
	}
	defer stmt.Close()

	for _, s := range samples {
		_, err := stmt.ExecContext(ctx,
			pointResultID,
			s.Timestamp.Format("2006-01-02T15:04:05.000Z07:00"),
			s.DeltaP, s.VCalc, s.VDUT,
			s.EnvP, s.EnvT, s.EnvRH, s.AngleDeg,
		)
		if err != nil {
			return fmt.Errorf("批量插入采样数据失败: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交采样事务失败: %w", err)
	}
	return nil
}

// ListByPointResultID 查询指定点位结果的所有采样数据，按 ts 升序返回。
func (r *SampleRepository) ListByPointResultID(ctx context.Context, pointResultID int64) ([]domaintest.Sample, error) {
	const query = `
		SELECT ts, delta_p, v_calc, v_dut, env_p, env_t, env_rh, angle_deg
		FROM sample_raw
		WHERE point_id = ?
		ORDER BY ts ASC`

	rows, err := r.db.QueryContext(ctx, query, pointResultID)
	if err != nil {
		return nil, fmt.Errorf("查询采样数据列表失败: %w", err)
	}
	defer rows.Close()

	var samples []domaintest.Sample
	for rows.Next() {
		var (
			tsStr                                                       string
			deltaP, vCalc, vDut, envP, envT, envRH, angleDeg           sql.NullFloat64
		)

		err := rows.Scan(&tsStr, &deltaP, &vCalc, &vDut, &envP, &envT, &envRH, &angleDeg)
		if err != nil {
			return nil, fmt.Errorf("扫描采样数据行失败: %w", err)
		}

		ts, _ := parseTimestamp(tsStr)

		samples = append(samples, domaintest.Sample{
			Timestamp: ts,
			DeltaP:    deltaP.Float64,
			VCalc:     vCalc.Float64,
			VDUT:      vDut.Float64,
			EnvP:      envP.Float64,
			EnvT:      envT.Float64,
			EnvRH:     envRH.Float64,
			AngleDeg:  angleDeg.Float64,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历采样数据行失败: %w", err)
	}

	if samples == nil {
		samples = []domaintest.Sample{}
	}
	return samples, nil
}

// parseTimestamp 解析时间字符串，优先使用 ISO8601 带毫秒格式，失败时回退到不带毫秒的格式。
func parseTimestamp(s string) (time.Time, error) {
	ts, err := time.Parse("2006-01-02T15:04:05.000Z07:00", s)
	if err != nil {
		ts, err = time.Parse("2006-01-02T15:04:05Z07:00", s)
	}
	return ts, err
}
