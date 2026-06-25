package test

import (
	"errors"
	"math"
)

var (
	// ErrEmptySamples 表示点位结果没有采样数据可统计。
	ErrEmptySamples = errors.New("点位结果至少需要一条采样数据")
)

func BuildPointResult(taskID string, point Point, samples []Sample, stableState string, passThreshold float64) (PointResult, error) {
	if len(samples) == 0 {
		return PointResult{}, ErrEmptySamples
	}

	vCalcAvg := averageVCalc(samples)
	vDUTAvg := averageVDUT(samples)
	devAbs := math.Abs(vDUTAvg - vCalcAvg)
	devRel := 0.0
	if vCalcAvg != 0 {
		devRel = devAbs / math.Abs(vCalcAvg) * 100
	}

	copied := make([]Sample, len(samples))
	copy(copied, samples)

	return PointResult{
		TaskID:        taskID,
		PointIndex:    point.Index,
		AngleDeg:      point.AngleDeg,
		DisplacementM: point.DisplacementM,
		VCalcAvg:      vCalcAvg,
		VDUTAvg:       vDUTAvg,
		DevAbs:        devAbs,
		DevRel:        devRel,
		Stddev:        stddevVCalc(samples, vCalcAvg),
		SampleCount:   len(samples),
		StableState:   stableState,
		Passed:        devAbs <= passThreshold,
		Samples:       copied,
	}, nil
}

func averageVCalc(samples []Sample) float64 {
	sum := 0.0
	for _, sample := range samples {
		sum += sample.VCalc
	}
	return sum / float64(len(samples))
}

func averageVDUT(samples []Sample) float64 {
	sum := 0.0
	for _, sample := range samples {
		sum += sample.VDUT
	}
	return sum / float64(len(samples))
}

func stddevVCalc(samples []Sample, avg float64) float64 {
	sum := 0.0
	for _, sample := range samples {
		d := sample.VCalc - avg
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(samples)))
}
