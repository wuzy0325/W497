package report

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"
)

// makeFixtureData 构造完整的测试数据。
func makeFixtureData() ports.ReportData {
	start := time.Date(2026, 6, 28, 9, 0, 0, 0, time.UTC)
	end := start.Add(15 * time.Minute)

	task := &domaintest.Task{
		ID:         "task-001",
		Code:       "T-20260628-001",
		Name:       "Mock 自动测试",
		Operator:   "张三",
		DUTSN:      "DUT-MOCK-001",
		Status:     domaintest.TaskStatusCompleted,
		Conclusion: "pass",
		Config: domaintest.TaskConfig{
			TargetVelocity: 5.0,
			StableEps:      0.05,
			StableKeep:     3 * time.Second,
			StableTimeout:  30 * time.Second,
			SampleWindow:   10 * time.Second,
			PassThreshold:  0.1,
			RadiusM:        0.3,
			PIDKp:          3.0,
			PIDKi:          0.5,
			PIDKd:          0.1,
		},
		Points: []domaintest.Point{
			{Index: 0, AngleDeg: 0, DisplacementM: 0, Stage: domaintest.PointStageCompleted},
			{Index: 1, AngleDeg: 30, DisplacementM: 0.157, Stage: domaintest.PointStageCompleted},
		},
		CreatedAt: start,
		StartAt:   &start,
		EndAt:     &end,
	}

	pointResults := []domaintest.PointResult{
		{
			TaskID:        "task-001",
			PointIndex:    0,
			AngleDeg:      0,
			DisplacementM: 0,
			VCalcAvg:      4.98,
			VDUTAvg:       5.01,
			DevAbs:        0.03,
			DevRel:        0.006,
			Stddev:        0.02,
			SampleCount:   2,
			StableState:   "stable",
			Passed:        true,
			Samples: []domaintest.Sample{
				{Timestamp: start.Add(1 * time.Second), DeltaP: 15.1, VCalc: 4.97, VDUT: 5.0, EnvP: 101300, EnvT: 25, EnvRH: 50, AngleDeg: 0},
				{Timestamp: start.Add(2 * time.Second), DeltaP: 15.2, VCalc: 4.99, VDUT: 5.02, EnvP: 101300, EnvT: 25, EnvRH: 50, AngleDeg: 0},
			},
		},
		{
			TaskID:        "task-001",
			PointIndex:    1,
			AngleDeg:      30,
			DisplacementM: 0.157,
			VCalcAvg:      5.02,
			VDUTAvg:       4.95,
			DevAbs:        0.07,
			DevRel:        0.014,
			Stddev:        0.03,
			SampleCount:   1,
			StableState:   "stable",
			Passed:        true,
			Samples: []domaintest.Sample{
				{Timestamp: start.Add(10 * time.Second), DeltaP: 15.4, VCalc: 5.02, VDUT: 4.95, EnvP: 101300, EnvT: 25, EnvRH: 50, AngleDeg: 30},
			},
		},
	}

	return ports.ReportData{Task: task, Points: pointResults}
}

// TestExcelExporter_ExportTask_Success 验证正常导出生成的文件结构。
func TestExcelExporter_ExportTask_Success(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "report.xlsx")

	exporter := NewExcelExporter()
	err := exporter.ExportTask(context.Background(), makeFixtureData(), outPath)
	require.NoError(t, err)

	// 文件应存在且非空
	info, err := os.Stat(outPath)
	require.NoError(t, err)
	assert.Greater(t, info.Size(), int64(0), "导出文件大小应大于 0")

	// 打开校验 Sheet 与单元格内容
	f, err := excelize.OpenFile(outPath)
	require.NoError(t, err)
	defer func() {
		_ = f.Close()
	}()

	sheets := f.GetSheetList()
	assert.Contains(t, sheets, sheetSummary)
	assert.Contains(t, sheets, sheetPoints)
	assert.Contains(t, sheets, sheetSamples)
	assert.NotContains(t, sheets, "Sheet1", "默认 Sheet1 应已被删除")

	// 概要页第 1 行第 1 列必须为"字段"
	v, err := f.GetCellValue(sheetSummary, "A1")
	require.NoError(t, err)
	assert.Equal(t, "字段", v)

	// 任务 ID 应出现在概要页
	taskIDValue, err := f.GetCellValue(sheetSummary, "B2")
	require.NoError(t, err)
	assert.Equal(t, "task-001", taskIDValue)

	// 点位明细 header 校验
	header, err := f.GetCellValue(sheetPoints, "A1")
	require.NoError(t, err)
	assert.Equal(t, "序号", header)

	// 点位明细应有 2 行数据 + 1 行表头
	rows, err := f.GetRows(sheetPoints)
	require.NoError(t, err)
	assert.Len(t, rows, 3, "点位明细应包含表头 + 2 个点位")

	// 原始采样应有 3 行数据（2 + 1）+ 1 行表头
	sampleRows, err := f.GetRows(sheetSamples)
	require.NoError(t, err)
	assert.Len(t, sampleRows, 4, "原始采样应包含表头 + 3 条采样")
}

// TestExcelExporter_ExportTask_InvalidInput 验证非法入参的错误返回。
func TestExcelExporter_ExportTask_InvalidInput(t *testing.T) {
	exporter := NewExcelExporter()

	t.Run("task 为 nil", func(t *testing.T) {
		err := exporter.ExportTask(context.Background(), ports.ReportData{}, "out.xlsx")
		assert.Error(t, err)
	})

	t.Run("空路径", func(t *testing.T) {
		err := exporter.ExportTask(context.Background(), makeFixtureData(), "")
		assert.Error(t, err)
	})

	t.Run("非 xlsx 扩展名", func(t *testing.T) {
		dir := t.TempDir()
		err := exporter.ExportTask(context.Background(), makeFixtureData(), filepath.Join(dir, "out.csv"))
		assert.Error(t, err)
	})

	t.Run("ctx 已取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		dir := t.TempDir()
		err := exporter.ExportTask(ctx, makeFixtureData(), filepath.Join(dir, "out.xlsx"))
		assert.ErrorIs(t, err, context.Canceled)
	})
}

// TestExcelExporter_ImplementsInterface 静态确认实现了 ports.IReportExporter。
func TestExcelExporter_ImplementsInterface(t *testing.T) {
	var _ ports.IReportExporter = (*ExcelExporter)(nil)
}
