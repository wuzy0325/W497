package report

import (
	"context"
	"fmt"

	"w497/desktop-wails/ports"

	"github.com/xuri/excelize/v2"
)

type ExcelExporter struct{}

func NewExcelExporter() *ExcelExporter {
	return &ExcelExporter{}
}

func (e *ExcelExporter) ExportTask(ctx context.Context, data ports.ReportData, outputPath string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if data.Task == nil {
		return fmt.Errorf("报表任务不能为空")
	}

	file := excelize.NewFile()
	defer func() { _ = file.Close() }()
	file.SetSheetName("Sheet1", "任务信息")
	_, _ = file.NewSheet("点位结果")
	_, _ = file.NewSheet("原始采样")

	if err := writeTaskSheet(file, data); err != nil {
		return err
	}
	if err := writePointSheet(file, data); err != nil {
		return err
	}
	if err := writeSampleSheet(file, data); err != nil {
		return err
	}
	file.SetActiveSheet(0)
	if err := file.SaveAs(outputPath); err != nil {
		return fmt.Errorf("保存 Excel 报表失败: %w", err)
	}
	return nil
}

func writeTaskSheet(file *excelize.File, data ports.ReportData) error {
	task := data.Task
	rows := [][]any{
		{"字段", "值"},
		{"任务编号", task.Code},
		{"任务名称", task.Name},
		{"操作员", task.Operator},
		{"DUT SN", task.DUTSN},
		{"目标速度", task.Config.TargetVelocity},
		{"状态", string(task.Status)},
		{"结论", task.Conclusion},
		{"创建时间", task.CreatedAt.Format("2006-01-02 15:04:05")},
	}
	for idx, row := range rows {
		axis := fmt.Sprintf("A%d", idx+1)
		if err := file.SetSheetRow("任务信息", axis, &row); err != nil {
			return fmt.Errorf("写入任务信息失败: %w", err)
		}
	}
	return nil
}

func writePointSheet(file *excelize.File, data ports.ReportData) error {
	header := []any{"序号", "角度", "位移", "v_calc 平均", "v_dut 平均", "绝对偏差", "相对偏差", "标准差", "采样数", "稳态", "合格"}
	if err := file.SetSheetRow("点位结果", "A1", &header); err != nil {
		return fmt.Errorf("写入点位表头失败: %w", err)
	}
	for idx, point := range data.Points {
		row := []any{point.PointIndex, point.AngleDeg, point.DisplacementM, point.VCalcAvg, point.VDUTAvg, point.DevAbs, point.DevRel, point.Stddev, point.SampleCount, point.StableState, point.Passed}
		if err := file.SetSheetRow("点位结果", fmt.Sprintf("A%d", idx+2), &row); err != nil {
			return fmt.Errorf("写入点位结果失败: %w", err)
		}
	}
	return nil
}

func writeSampleSheet(file *excelize.File, data ports.ReportData) error {
	header := []any{"点位序号", "时间", "差压", "v_calc", "v_dut", "大气压", "温度", "湿度", "角度"}
	if err := file.SetSheetRow("原始采样", "A1", &header); err != nil {
		return fmt.Errorf("写入采样表头失败: %w", err)
	}
	rowIndex := 2
	for pointIndex, samples := range data.Samples {
		for _, sample := range samples {
			row := []any{pointIndex, sample.Timestamp.Format("2006-01-02 15:04:05.000"), sample.DeltaP, sample.VCalc, sample.VDUT, sample.EnvP, sample.EnvT, sample.EnvRH, sample.AngleDeg}
			if err := file.SetSheetRow("原始采样", fmt.Sprintf("A%d", rowIndex), &row); err != nil {
				return fmt.Errorf("写入采样数据失败: %w", err)
			}
			rowIndex++
		}
	}
	return nil
}
