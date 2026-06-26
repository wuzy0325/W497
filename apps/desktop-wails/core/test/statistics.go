package test

import (
	"fmt"
	"math"
	"time"
)

// Displacement 计算给定角度在指定半径下的弧长位移。
//
// 公式：s = r × θ（弧度），其中 θ° = θ × π / 180。
func Displacement(angleDeg, radiusM float64) float64 {
	return radiusM * angleDeg * math.Pi / 180.0
}

// ApplyDefaults 为 TaskConfig 中零值的字段填充默认参数。
//
// 当调用方未传特定字段时使用该函数补充默认值。
// 已显式设置的字段保持不变。
func ApplyDefaults(cfg TaskConfig) TaskConfig {
	if cfg.StableEps <= 0 {
		cfg.StableEps = 0.05
	}
	if cfg.StableKeep <= 0 {
		cfg.StableKeep = 3 * time.Second
	}
	if cfg.StableTimeout <= 0 {
		cfg.StableTimeout = 30 * time.Second
	}
	if cfg.SampleWindow <= 0 {
		cfg.SampleWindow = 10 * time.Second
	}
	if cfg.PassThreshold <= 0 {
		cfg.PassThreshold = 0.1
	}
	if cfg.RadiusM <= 0 {
		cfg.RadiusM = 0.3
	}
	return cfg
}

// BuildPointResult 从采样数据构建点位计算结果。
//
// 参数：
//   - taskID：所属任务 ID
//   - point：点位信息
//   - samples：采样数据列表（至少 1 个）
//   - stableState：稳态状态（"stable"/"timeout"/"error"）
//   - passThreshold：合格判定阈值（m/s）
//
// 统计指标：
//   - VCalcAvg / VDUTAvg：算术平均
//   - DevAbs：|v_dut_avg - v_calc_avg|
//   - DevRel：dev_abs / v_calc_avg（分母为 0 时返回 0）
//   - Stddev：总体标准差（N 而非 N-1）
//   - Passed：dev_abs <= passThreshold
func BuildPointResult(taskID string, point Point, samples []Sample, stableState string, passThreshold float64) (PointResult, error) {
	if len(samples) == 0 {
		return PointResult{}, fmt.Errorf("采样数据为空")
	}

	n := float64(len(samples))
	var sumVCalc, sumVDUT float64
	for _, s := range samples {
		sumVCalc += s.VCalc
		sumVDUT += s.VDUT
	}
	avgVCalc := sumVCalc / n
	avgVDUT := sumVDUT / n

	// 标准差
	var sqSum float64
	for _, s := range samples {
		d := s.VCalc - avgVCalc
		sqSum += d * d
	}
	stddev := math.Sqrt(sqSum / n)

	// 偏差
	devAbs := math.Abs(avgVDUT - avgVCalc)
	devRel := 0.0
	if avgVCalc != 0 {
		devRel = devAbs / avgVCalc
	}

	passed := devAbs <= passThreshold

	sampleCopy := make([]Sample, len(samples))
	copy(sampleCopy, samples)

	return PointResult{
		TaskID:        taskID,
		PointIndex:    point.Index,
		AngleDeg:      point.AngleDeg,
		DisplacementM: point.DisplacementM,
		VCalcAvg:      avgVCalc,
		VDUTAvg:       avgVDUT,
		DevAbs:        devAbs,
		DevRel:        devRel,
		Stddev:        stddev,
		SampleCount:   len(samples),
		StableState:   stableState,
		Passed:        passed,
		Samples:       sampleCopy,
	}, nil
}
