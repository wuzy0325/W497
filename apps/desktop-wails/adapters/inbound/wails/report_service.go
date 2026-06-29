package wails

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/ports"
)

// HistoryQuery 历史任务查询条件（前端 → 后端）。
//
// 字段语义与 ports.TaskFilter 对齐，passed 使用三态：
//   - "" 或缺省：不过滤
//   - "true"：仅查合格
//   - "false"：仅查不合格
type HistoryQuery struct {
	Operator string `json:"operator"`
	DUTSN    string `json:"dutSn"`
	Passed   string `json:"passed"`
}

// TaskSummaryDTO 任务列表项（精简版任务信息，剔除点位）。
type TaskSummaryDTO struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Operator   string  `json:"operator"`
	DUTSN      string  `json:"dutSn"`
	Status     string  `json:"status"`
	Conclusion string  `json:"conclusion"`
	CreatedAt  string  `json:"createdAt"`
	StartAt    string  `json:"startAt,omitempty"`
	EndAt      string  `json:"endAt,omitempty"`
	PointCount int     `json:"pointCount"`
	TargetV    float64 `json:"targetVelocity"`
}

// PointResultDTO 点位结果（剔除原始 Samples，避免列表查询时数据过大）。
type PointResultDTO struct {
	PointIndex    int     `json:"pointIndex"`
	AngleDeg      float64 `json:"angleDeg"`
	DisplacementM float64 `json:"displacementM"`
	VCalcAvg      float64 `json:"vCalcAvg"`
	VDUTAvg       float64 `json:"vDUTAvg"`
	DevAbs        float64 `json:"devAbs"`
	DevRel        float64 `json:"devRel"`
	Stddev        float64 `json:"stddev"`
	SampleCount   int     `json:"sampleCount"`
	StableState   string  `json:"stableState"`
	Passed        bool    `json:"passed"`
}

// TaskDetailDTO 任务详情（含点位结果，不含原始采样）。
type TaskDetailDTO struct {
	Summary TaskSummaryDTO   `json:"summary"`
	Points  []PointResultDTO `json:"points"`
}

// ExportResultDTO 导出结果。
type ExportResultDTO struct {
	OutputPath string `json:"outputPath"`
	SizeBytes  int64  `json:"sizeBytes"`
}

// ReportService 历史记录与报表导出服务。
//
// 职责：
//   - 列表/详情查询（汇总 TaskRepository 与 PointResultRepository）
//   - 导出 Excel 报表（组装数据后委派 IReportExporter）
//
// 设计要点：
//   - 本服务位于入站适配层，仅做 DTO 转换与流程编排
//   - 实际持久化/导出全部通过 ports 接口调用
type ReportService struct {
	tasks    ports.ITaskRepository
	points   ports.IPointResultRepository
	samples  ports.ISampleRepository
	exporter ports.IReportExporter
	logger   ports.ILogger

	// 默认导出根目录（用户未指定路径时使用）
	defaultExportDir string
}

// NewReportService 构造 ReportService。
//
// defaultExportDir 为前端不传路径时使用的默认目录；为空则使用 os.UserHomeDir/W497-reports。
func NewReportService(
	tasks ports.ITaskRepository,
	points ports.IPointResultRepository,
	samples ports.ISampleRepository,
	exporter ports.IReportExporter,
	logger ports.ILogger,
	defaultExportDir string,
) *ReportService {
	return &ReportService{
		tasks:            tasks,
		points:           points,
		samples:          samples,
		exporter:         exporter,
		logger:           logger,
		defaultExportDir: defaultExportDir,
	}
}

// ListTasks 查询任务列表。
func (s *ReportService) ListTasks(q HistoryQuery) ([]TaskSummaryDTO, error) {
	filter := ports.TaskFilter{
		Operator: strings.TrimSpace(q.Operator),
		DUTSN:    strings.TrimSpace(q.DUTSN),
	}
	switch strings.ToLower(strings.TrimSpace(q.Passed)) {
	case "true", "1", "pass":
		b := true
		filter.Passed = &b
	case "false", "0", "fail":
		b := false
		filter.Passed = &b
	}

	tasks, err := s.tasks.List(context.Background(), filter)
	if err != nil {
		return nil, fmt.Errorf("查询任务列表失败: %w", err)
	}

	result := make([]TaskSummaryDTO, 0, len(tasks))
	for _, t := range tasks {
		result = append(result, toSummaryDTO(t))
	}
	return result, nil
}

// GetTaskDetail 查询任务详情（含点位结果）。
func (s *ReportService) GetTaskDetail(taskID string) (TaskDetailDTO, error) {
	if strings.TrimSpace(taskID) == "" {
		return TaskDetailDTO{}, fmt.Errorf("taskID 不能为空")
	}
	ctx := context.Background()
	task, err := s.tasks.FindByID(ctx, taskID)
	if err != nil {
		return TaskDetailDTO{}, fmt.Errorf("查询任务失败: %w", err)
	}
	pts, err := s.points.ListByTaskID(ctx, taskID)
	if err != nil {
		return TaskDetailDTO{}, fmt.Errorf("查询点位结果失败: %w", err)
	}
	dtoPoints := make([]PointResultDTO, 0, len(pts))
	for _, p := range pts {
		dtoPoints = append(dtoPoints, toPointDTO(p))
	}
	return TaskDetailDTO{
		Summary: toSummaryDTO(task),
		Points:  dtoPoints,
	}, nil
}

// ExportTask 导出指定任务为 Excel 文件。
//
// outputPath 可为空：留空时使用 defaultExportDir/<taskCode>.xlsx。
// 自动创建父目录。
func (s *ReportService) ExportTask(taskID string, outputPath string) (ExportResultDTO, error) {
	if s.logger != nil {
		s.logger.Info("ExportTask 调用",
			ports.F("taskID", taskID),
			ports.F("outputPath", outputPath),
		)
	}
	if strings.TrimSpace(taskID) == "" {
		return ExportResultDTO{}, fmt.Errorf("taskID 不能为空")
	}

	ctx := context.Background()
	task, err := s.tasks.FindByID(ctx, taskID)
	if err != nil {
		return ExportResultDTO{}, fmt.Errorf("查询任务失败: %w", err)
	}
	pts, err := s.points.ListByTaskID(ctx, taskID)
	if err != nil {
		return ExportResultDTO{}, fmt.Errorf("查询点位结果失败: %w", err)
	}

	// 为每个点位填充原始采样
	for i := range pts {
		// 当前 ports.IPointResultRepository 未返回内部主键，无法关联 sample 表；
		// 当 SampleRepository 提供按 (taskID, pointIndex) 查询前，先以空采样导出，
		// 保证主流程可用且 Excel 仍包含完整点位明细。
		pts[i].Samples = nil
	}

	finalPath, err := s.resolveOutputPath(task, outputPath)
	if err != nil {
		return ExportResultDTO{}, err
	}
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
		return ExportResultDTO{}, fmt.Errorf("创建导出目录失败: %w", err)
	}

	if err := s.exporter.ExportTask(ctx, ports.ReportData{Task: task, Points: pts}, finalPath); err != nil {
		return ExportResultDTO{}, err
	}

	info, err := os.Stat(finalPath)
	if err != nil {
		return ExportResultDTO{}, fmt.Errorf("读取导出文件失败: %w", err)
	}
	return ExportResultDTO{OutputPath: finalPath, SizeBytes: info.Size()}, nil
}

// resolveOutputPath 计算最终导出路径。
func (s *ReportService) resolveOutputPath(task *domaintest.Task, requested string) (string, error) {
	if strings.TrimSpace(requested) != "" {
		if filepath.Ext(requested) != ".xlsx" {
			return "", fmt.Errorf("仅支持 .xlsx 扩展名，当前为 %q", filepath.Ext(requested))
		}
		return requested, nil
	}
	dir := s.defaultExportDir
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, "W497-reports")
	}
	stem := task.Code
	if stem == "" {
		stem = task.ID
	}
	if stem == "" {
		stem = fmt.Sprintf("report-%d", time.Now().Unix())
	}
	return filepath.Join(dir, stem+".xlsx"), nil
}

// toSummaryDTO 领域 Task → 列表 DTO。
func toSummaryDTO(t *domaintest.Task) TaskSummaryDTO {
	dto := TaskSummaryDTO{
		ID:         t.ID,
		Code:       t.Code,
		Name:       t.Name,
		Operator:   t.Operator,
		DUTSN:      t.DUTSN,
		Status:     string(t.Status),
		Conclusion: t.Conclusion,
		CreatedAt:  formatNullableTime(&t.CreatedAt),
		PointCount: len(t.Points),
		TargetV:    t.Config.TargetVelocity,
	}
	if t.StartAt != nil {
		dto.StartAt = formatNullableTime(t.StartAt)
	}
	if t.EndAt != nil {
		dto.EndAt = formatNullableTime(t.EndAt)
	}
	return dto
}

// toPointDTO 领域 PointResult → DTO。
func toPointDTO(p domaintest.PointResult) PointResultDTO {
	return PointResultDTO{
		PointIndex:    p.PointIndex,
		AngleDeg:      p.AngleDeg,
		DisplacementM: p.DisplacementM,
		VCalcAvg:      p.VCalcAvg,
		VDUTAvg:       p.VDUTAvg,
		DevAbs:        p.DevAbs,
		DevRel:        p.DevRel,
		Stddev:        p.Stddev,
		SampleCount:   p.SampleCount,
		StableState:   p.StableState,
		Passed:        p.Passed,
	}
}

// formatNullableTime 时间格式化（统一为 RFC3339）。
func formatNullableTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
