package testtask

import "w497/desktop-wails/ports"

type StartTaskRequest struct {
	Name           string    `json:"name"`
	Operator       string    `json:"operator"`
	DUTSN          string    `json:"dutSn"`
	TargetVelocity float64   `json:"targetVelocity"`
	Points         []float64 `json:"points"`
	StableEps      float64   `json:"stableEps"`
	StableKeepS    float64   `json:"stableKeepS"`
	StableTimeoutS float64   `json:"stableTimeoutS"`
	SampleWindowS  float64   `json:"sampleWindowS"`
	PassThreshold  float64   `json:"passThreshold"`
	RadiusM        float64   `json:"radiusM"`
	PIDKp          float64   `json:"pidKp"`
	PIDKi          float64   `json:"pidKi"`
	PIDKd          float64   `json:"pidKd"`
}

type StartTaskResponse struct {
	TaskID string `json:"taskId"`
	Code   string `json:"code"`
}

type ProgressDTO struct {
	TaskID         string  `json:"taskId"`
	Status         string  `json:"status"`
	Stage          string  `json:"stage"`
	CurrentIndex   int     `json:"currentIndex"`
	Total          int     `json:"total"`
	Percent        float64 `json:"percent"`
	Message        string  `json:"message"`
	CurrentAngle   float64 `json:"currentAngle"`
	TargetVelocity float64 `json:"targetVelocity"`
}

type DeviceLookup interface {
	Get(id string) (ports.IDevice, bool)
}

type Deps struct {
	Tasks   ports.ITaskRepository
	Points  ports.IPointResultRepository
	Samples ports.ISampleRepository
	Events  ports.IEventLogRepository
	Devices DeviceLookup
	Bus     ports.IEventBus
	Logger  ports.ILogger
}
