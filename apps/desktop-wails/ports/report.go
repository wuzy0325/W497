package ports

import (
	"context"

	domaintest "w497/desktop-wails/core/test"
)

type ReportData struct {
	Task    *domaintest.Task
	Points  []domaintest.PointResult
	Samples map[int][]domaintest.Sample
}

type IReportExporter interface {
	ExportTask(ctx context.Context, data ReportData, outputPath string) error
}
