// Package report 提供测试报表的导出适配器实现。
//
// 当前实现 Excel 导出（基于 github.com/xuri/excelize/v2），输出三张 Sheet：
//   - 任务概要：任务基础信息与配置参数
//   - 点位明细：每个测试点位的统计结果
//   - 原始采样：每个点位的完整原始采样时间序列
//
// 本适配器位于六边形架构的出站适配层，仅实现 ports.IReportExporter 接口，
// 不依赖数据库或具体存储。调用方需先组装好完整 ReportData 再传入。
package report

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/xuri/excelize/v2"

	"w497/desktop-wails/ports"
)

// Sheet 名称常量，对齐 SRS §3.9 规范。
const (
	sheetSummary = "任务概要"
	sheetPoints  = "点位明细"
	sheetSamples = "原始采样"
)

// ExcelExporter 基于 excelize 的报表导出器。
//
// 设计要点：
//   - 不持有 DB/IO 句柄，每次 ExportTask 独立创建并关闭 *excelize.File
//   - 不对入参做 I/O 查询，所有数据通过 ReportData 完整传入
//   - 输出路径由调用方提供，若父目录不存在由 excelize 在 SaveAs 阶段抛错
type ExcelExporter struct{}

// NewExcelExporter 创建 Excel 报表导出器。
func NewExcelExporter() *ExcelExporter {
	return &ExcelExporter{}
}

// ExportTask 将任务数据导出为 Excel 文件。
//
// 实现说明：
//   - outputPath 应包含 .xlsx 扩展名
//   - 即使 ctx 被取消，文件也可能已经部分写入；调用方应在必要时清理
func (e *ExcelExporter) ExportTask(ctx context.Context, data ports.ReportData, outputPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if data.Task == nil {
		return fmt.Errorf("report: ReportData.Task 不能为空")
	}
	if outputPath == "" {
		return fmt.Errorf("report: outputPath 不能为空")
	}
	if ext := filepath.Ext(outputPath); ext != ".xlsx" {
		return fmt.Errorf("report: 仅支持 .xlsx 扩展名，当前为 %q", ext)
	}

	f := excelize.NewFile()
	defer func() {
		// 关闭释放底层资源；忽略关闭错误，主流程错误优先返回
		_ = f.Close()
	}()

	// excelize 默认包含一个名为 "Sheet1" 的工作表，使用完毕后移除。
	const defaultSheet = "Sheet1"

	if err := e.writeSummarySheet(f, data); err != nil {
		return fmt.Errorf("写入任务概要失败: %w", err)
	}
	if err := e.writePointsSheet(f, data); err != nil {
		return fmt.Errorf("写入点位明细失败: %w", err)
	}
	if err := e.writeSamplesSheet(f, data); err != nil {
		return fmt.Errorf("写入原始采样失败: %w", err)
	}

	// 设置默认激活 Sheet 为任务概要
	idx, err := f.GetSheetIndex(sheetSummary)
	if err == nil && idx >= 0 {
		f.SetActiveSheet(idx)
	}

	// 删除模板默认 Sheet（在所有自定义 Sheet 建立完后再删，避免空文件）
	if _, err := f.GetSheetIndex(defaultSheet); err == nil {
		_ = f.DeleteSheet(defaultSheet)
	}

	if err := f.SaveAs(outputPath); err != nil {
		return fmt.Errorf("保存 Excel 文件失败: %w", err)
	}
	return nil
}

// writeSummarySheet 写入任务概要 Sheet。
func (e *ExcelExporter) writeSummarySheet(f *excelize.File, data ports.ReportData) error {
	if _, err := f.NewSheet(sheetSummary); err != nil {
		return err
	}
	t := data.Task

	rows := [][]any{
		{"字段", "值"},
		{"任务 ID", t.ID},
		{"任务编号", t.Code},
		{"任务名称", t.Name},
		{"操作员", t.Operator},
		{"DUT 序列号", t.DUTSN},
		{"状态", string(t.Status)},
		{"结论", t.Conclusion},
		{"创建时间", formatTime(&t.CreatedAt)},
		{"开始时间", formatTime(t.StartAt)},
		{"结束时间", formatTime(t.EndAt)},
		{"目标风速 (m/s)", t.Config.TargetVelocity},
		{"稳态阈值 ε (m/s)", t.Config.StableEps},
		{"稳态保持 (s)", t.Config.StableKeep.Seconds()},
		{"稳态超时 (s)", t.Config.StableTimeout.Seconds()},
		{"采样窗口 (s)", t.Config.SampleWindow.Seconds()},
		{"合格阈值 (m/s)", t.Config.PassThreshold},
		{"旋转半径 (m)", t.Config.RadiusM},
		{"PID Kp", t.Config.PIDKp},
		{"PID Ki", t.Config.PIDKi},
		{"PID Kd", t.Config.PIDKd},
		{"点位总数", len(t.Points)},
	}
	return writeRows(f, sheetSummary, rows)
}

// writePointsSheet 写入点位明细 Sheet。
func (e *ExcelExporter) writePointsSheet(f *excelize.File, data ports.ReportData) error {
	if _, err := f.NewSheet(sheetPoints); err != nil {
		return err
	}

	header := []any{
		"序号", "角度 (°)", "弧长位移 (m)",
		"VCalc 均值 (m/s)", "VDUT 均值 (m/s)",
		"绝对偏差 (m/s)", "相对偏差", "标准差 (m/s)",
		"采样数", "稳态状态", "是否合格",
	}
	rows := [][]any{header}
	for _, p := range data.Points {
		rows = append(rows, []any{
			p.PointIndex,
			p.AngleDeg,
			p.DisplacementM,
			p.VCalcAvg,
			p.VDUTAvg,
			p.DevAbs,
			p.DevRel,
			p.Stddev,
			p.SampleCount,
			p.StableState,
			boolToYesNo(p.Passed),
		})
	}
	return writeRows(f, sheetPoints, rows)
}

// writeSamplesSheet 写入原始采样 Sheet。
func (e *ExcelExporter) writeSamplesSheet(f *excelize.File, data ports.ReportData) error {
	if _, err := f.NewSheet(sheetSamples); err != nil {
		return err
	}

	header := []any{
		"点位序号", "角度 (°)", "采样时间",
		"差压 (Pa)", "VCalc (m/s)", "VDUT (m/s)",
		"环境压力 (Pa)", "环境温度 (°C)", "环境湿度 (%RH)",
	}
	rows := [][]any{header}
	for _, p := range data.Points {
		for _, s := range p.Samples {
			rows = append(rows, []any{
				p.PointIndex,
				p.AngleDeg,
				formatTime(&s.Timestamp),
				s.DeltaP,
				s.VCalc,
				s.VDUT,
				s.EnvP,
				s.EnvT,
				s.EnvRH,
			})
		}
	}
	return writeRows(f, sheetSamples, rows)
}

// writeRows 批量写入二维数据到指定 Sheet，从 A1 起。
func writeRows(f *excelize.File, sheet string, rows [][]any) error {
	for i, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return err
		}
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			return err
		}
	}
	return nil
}

// formatTime 将时间格式化为统一字符串；nil 返回空字符串。
func formatTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05.000")
}

// boolToYesNo 将布尔值转换为人类可读的中文标签。
func boolToYesNo(b bool) string {
	if b {
		return "合格"
	}
	return "不合格"
}
