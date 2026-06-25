package report

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestExcelExporter_ExportTask(t *testing.T) {
	now := time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC)
	task, err := domaintest.NewTask("task-1", "T001", "报表测试", "张三", "DUT-001", domaintest.TaskConfig{TargetVelocity: 5}, []float64{0}, now)
	require.NoError(t, err)
	output := filepath.Join(t.TempDir(), "task.xlsx")

	exporter := NewExcelExporter()
	err = exporter.ExportTask(context.Background(), ports.ReportData{
		Task:    task,
		Points:  []domaintest.PointResult{{TaskID: "task-1", PointIndex: 0, AngleDeg: 0, VCalcAvg: 5, VDUTAvg: 5.1, Passed: true}},
		Samples: map[int][]domaintest.Sample{0: {{Timestamp: now, VCalc: 5, VDUT: 5.1}}},
	}, output)
	require.NoError(t, err)

	file, err := excelize.OpenFile(output)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	require.Contains(t, file.GetSheetList(), "任务信息")
	require.Contains(t, file.GetSheetList(), "点位结果")
	require.Contains(t, file.GetSheetList(), "原始采样")
	cell, err := file.GetCellValue("任务信息", "B2")
	require.NoError(t, err)
	require.Equal(t, "T001", cell)
}
