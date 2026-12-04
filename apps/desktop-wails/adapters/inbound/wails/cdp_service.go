// Package wails 中的 cdp_service.go 实现 CDPService 入站适配器。
//
// CDPService 暴露 CDP 模块式压力校验仪的 API 给前端，方法名以 `CDP` 前缀
// 命名（与前端 cdpService.ts 调用严格对齐），覆盖以下场景：
//   - 实时测量值读取（CDPReadMeasurement）
//   - 设备操作（清零 / 取消清零 / 设置波特率）
//   - 设备信息查询（量程 / 软件版本 / 传感器类型 / 综合设备信息）
//
// 设计原则（对应用户规则）：
//   - 规则 5/6：DTO 与领域模型分层，JSON tag 与前端 camelCase 字段对齐；
//   - 规则 7：所有方法委托给 device.Manager，Manager 内部 sync.RWMutex 保证并发安全；
//   - 规则 8：通过 Manager 屏蔽不同型号校验仪差异，对前端提供统一接口。
//
// 实现说明：
//   - CDPReadMeasurement 通过 IDevice.Read → ReadOnce 路径走（与 BaseDevice 一致）；
//   - 量程/版本/传感器类型属于协议级方法，通过 BaseDevice.RawDriver() 拿到底层 *cdp.Driver；
//   - CDPGetDeviceInfo 并发调用多个协议方法以降低延迟。
package wails

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/adapters/outbound/device/cdp"
	"w497/desktop-wails/adapters/outbound/device/mock"
	"w497/desktop-wails/ports"
)

// ============================================================================
// DTO 结构定义（与前端 TypeScript 类型字段对齐，camelCase JSON tag）
// ============================================================================

// CDPMeasurementDTO 实时测量值 DTO。
type CDPMeasurementDTO struct {
	Value   float64 `json:"value"`   // 设备返回的原始数值（未做单位换算）
	Unit    string  `json:"unit"`    // 单位字符串（"KPA" / "MPA" / 其他）
	ValuePa float64 `json:"valuePa"` // 归一化为 Pa 的压力值（KPA × 1000 / MPA × 1e6）
}

// CDPRangeDTO 量程信息 DTO。
type CDPRangeDTO struct {
	MinValue   string `json:"minValue"`   // 量程最小值（含单位，如 "-2.5000KPA"）
	MaxValue   string `json:"maxValue"`   // 量程最大值（含单位，如 "2.5000KPA"）
	Unit       string `json:"unit"`       // 推断单位（KPA/MPA）
	SensorType string `json:"sensorType"` // 传感器类型（"A"=绝压 / "D"=差压 / "G"=表压）
	Accuracy   string `json:"accuracy"`  // 仪表精度（如 "4"）
}

// CDPDeviceInfoDTO 综合设备信息 DTO（并发聚合多个协议查询）。
type CDPDeviceInfoDTO struct {
	SoftwareVersion string            `json:"softwareVersion"` // 软件版本号
	SensorType      string            `json:"sensorType"`      // 传感器类型
	Accuracy        string            `json:"accuracy"`        // 仪表精度
	CalibrationDate string            `json:"calibrationDate"` // 校准日期
	BaudRate        int               `json:"baudRate"`        // 当前波特率（默认 4800）
	Errors          map[string]string `json:"errors,omitempty"` // 部分查询失败时的错误详情（key 为字段名）
}

// ============================================================================
// CDPService 结构与构造函数
// ============================================================================

// CDPService 是 Wails v3 注册到前端的 CDP 压力校验仪服务。
//
// 并发安全：所有方法均委托给 device.Manager，Manager 内部 sync.RWMutex 保护
// devices map；CDPGetDeviceInfo 内部并发调用协议方法时使用 sync.WaitGroup 收集。
type CDPService struct {
	mgr    *device.Manager
	logger ports.ILogger
}

// NewCDPService 构造 CDPService 实例。
//
// 入参：
//   - mgr    ：设备管理器实例（由 App.Startup 构造）；
//   - logger：日志记录器（可为 nil）。
func NewCDPService(mgr *device.Manager, logger ports.ILogger) *CDPService {
	return &CDPService{mgr: mgr, logger: logger}
}

// ============================================================================
// 内部辅助：从 Manager 拿到 *cdp.Driver
// ============================================================================

// cdpResolved 是 resolveCDP 的返回结果。
//
// 区分真实驱动与 mock 驱动：mock 模式下协议级方法返回兜底默认数据，
// 而非返回 "底层驱动非 cdp.Driver" 错误。这是 spec add-cdp Task 17 SubTask 17.3
// 约定的"前端应回退到 mock 默认值"在后端直接兜底实现，可避免 Binding 日志噪声
// 并让设备信息卡片在 demo/mock 模式下展示完整内容。
type cdpResolved struct {
	drv    *cdp.Driver
	isMock bool
}

// resolveCDP 通过设备 ID 找到 IDevice 并区分底层驱动类型。
//
// 返回错误场景：
//   - 设备 ID 未注册；
//   - 设备类型不是 cdp_calibrator；
//   - 底层 driver 既不是 *cdp.Driver 也不是 *mock.Driver（异常）。
//
// 注意：mock 模式下底层 driver 为 *mock.Driver，本方法将其标记为 isMock=true，
// 上层协议级方法据此返回兜底默认数据，而非报错。
func (s *CDPService) resolveCDP(id string) (cdpResolved, error) {
	if s.mgr == nil {
		return cdpResolved{}, fmt.Errorf("cdp: 设备管理器未初始化")
	}
	dev, ok := s.mgr.Get(id)
	if !ok {
		return cdpResolved{}, fmt.Errorf("cdp: 设备未注册: %s", id)
	}
	if dev.Type() != ports.DeviceTypeCDP {
		return cdpResolved{}, fmt.Errorf("cdp: 设备类型不匹配: 期望 %s, 实际 %s",
			ports.DeviceTypeCDP, dev.Type())
	}
	base, ok := dev.(*device.BaseDevice)
	if !ok {
		return cdpResolved{}, fmt.Errorf("cdp: 底层设备非 BaseDevice: %T", dev)
	}
	// mock 模式优先判定，避免后续 *cdp.Driver 断言失败
	if _, ok := base.RawDriver().(*mock.Driver); ok {
		return cdpResolved{isMock: true}, nil
	}
	cdpDrv, ok := base.RawDriver().(*cdp.Driver)
	if !ok {
		return cdpResolved{}, fmt.Errorf("cdp: 底层驱动非 cdp.Driver: %T", base.RawDriver())
	}
	return cdpResolved{drv: cdpDrv}, nil
}

// ============================================================================
// 测量与操作 API
// ============================================================================

// CDPReadMeasurement 读取当前压力测量值。
//
// 通过 IDevice.Read → Driver.ReadOnce 路径走（统一走 BaseDevice 抽象），
// 返回 DTO 中 Value/Unit 来自 raw_value 字段，ValuePa 由 pressure 字段归一化。
func (s *CDPService) CDPReadMeasurement(id string) (CDPMeasurementDTO, error) {
	if s.mgr == nil {
		return CDPMeasurementDTO{}, fmt.Errorf("cdp: 设备管理器未初始化")
	}
	dev, ok := s.mgr.Get(id)
	if !ok {
		return CDPMeasurementDTO{}, fmt.Errorf("cdp: 设备未注册: %s", id)
	}
	if dev.Type() != ports.DeviceTypeCDP {
		return CDPMeasurementDTO{}, fmt.Errorf("cdp: 设备类型不匹配")
	}

	ctx, cancel := context.WithTimeout(context.Background(), cdp.ReadTimeout*2)
	defer cancel()

	r, err := dev.Read(ctx)
	if err != nil {
		return CDPMeasurementDTO{}, err
	}

	dto := CDPMeasurementDTO{
		Value:   r.Fields["raw_value"],
		ValuePa: r.Fields["pressure"],
	}
	switch uint64(r.Fields["unit"]) {
	case 1:
		dto.Unit = "KPA"
	case 2:
		dto.Unit = "MPA"
	default:
		dto.Unit = ""
	}
	return dto, nil
}

// CDPZeroClear 执行清零操作。
func (s *CDPService) CDPZeroClear(id string) error {
	return s.writeCommand(id, ports.Command{Name: "zero_clear"})
}

// CDPCancelZero 取消清零偏移量。
func (s *CDPService) CDPCancelZero(id string) error {
	return s.writeCommand(id, ports.Command{Name: "cancel_zero"})
}

// CDPSetBaudRate 设置设备波特率。
//
// 允许值：4800 / 9600 / 19200 / 38400 / 115200。
// 注意：更改后需重新创建客户端连接才能以新波特率通信。
func (s *CDPService) CDPSetBaudRate(id string, baud int) error {
	return s.writeCommand(id, ports.Command{
		Name:   "set_baud_rate",
		Params: map[string]float64{"baud": float64(baud)},
	})
}

// writeCommand 通过 IDevice.Write 路由命令到驱动 WriteOnce。
func (s *CDPService) writeCommand(id string, cmd ports.Command) error {
	if s.mgr == nil {
		return fmt.Errorf("cdp: 设备管理器未初始化")
	}
	dev, ok := s.mgr.Get(id)
	if !ok {
		return fmt.Errorf("cdp: 设备未注册: %s", id)
	}
	if dev.Type() != ports.DeviceTypeCDP {
		return fmt.Errorf("cdp: 设备类型不匹配")
	}

	ctx, cancel := context.WithTimeout(context.Background(), cdp.ReadTimeout*2)
	defer cancel()
	return dev.Write(ctx, cmd)
}

// ============================================================================
// 协议级查询 API（需通过 *cdp.Driver 调用底层 Client）
// ============================================================================

// CDPReadRange 读取量程信息。
//
// mock 模式下返回兜底默认值（0~200 kPa），不再报错，避免 Binding 日志噪声。
func (s *CDPService) CDPReadRange(id string) (CDPRangeDTO, error) {
	r, err := s.resolveCDP(id)
	if err != nil {
		return CDPRangeDTO{}, err
	}
	if r.isMock {
		return mockCDPRange(), nil
	}
	c := r.drv.Client()
	if c == nil {
		return CDPRangeDTO{}, fmt.Errorf("cdp: 设备未连接")
	}

	minVal, maxVal, sensType, accuracy, err := c.ReadRange()
	if err != nil {
		return CDPRangeDTO{}, err
	}

	return CDPRangeDTO{
		MinValue:   minVal,
		MaxValue:   maxVal,
		Unit:       inferUnit(maxVal),
		SensorType: sensType,
		Accuracy:   accuracy,
	}, nil
}

// CDPReadSoftwareVersion 读取软件版本号。
func (s *CDPService) CDPReadSoftwareVersion(id string) (string, error) {
	r, err := s.resolveCDP(id)
	if err != nil {
		return "", err
	}
	if r.isMock {
		return mockCDPSoftwareVersion(), nil
	}
	c := r.drv.Client()
	if c == nil {
		return "", fmt.Errorf("cdp: 设备未连接")
	}
	return c.ReadSoftwareVersion()
}

// CDPReadSensorType 读取传感器类型（"A"/"D"/"G"）。
func (s *CDPService) CDPReadSensorType(id string) (string, error) {
	r, err := s.resolveCDP(id)
	if err != nil {
		return "", err
	}
	if r.isMock {
		return mockCDPSensorType(), nil
	}
	c := r.drv.Client()
	if c == nil {
		return "", fmt.Errorf("cdp: 设备未连接")
	}
	return c.ReadSensorType()
}

// CDPGetDeviceInfo 并发查询多个协议字段，合并为综合设备信息 DTO。
//
// 内部并发执行以降低总延迟（单次查询约 2s，串行需 8s，并发仅 2s）。
// 任一查询失败时该字段为空但其他字段仍填充，便于部分故障容错。
//
// mock 模式下直接返回兜底默认数据，避免日志噪声。
func (s *CDPService) CDPGetDeviceInfo(id string) (CDPDeviceInfoDTO, error) {
	r, err := s.resolveCDP(id)
	if err != nil {
		return CDPDeviceInfoDTO{}, err
	}
	if r.isMock {
		return mockCDPDeviceInfo(), nil
	}
	c := r.drv.Client()
	if c == nil {
		return CDPDeviceInfoDTO{}, fmt.Errorf("cdp: 设备未连接")
	}

	var (
		wg sync.WaitGroup

		ver  string
		st   string
		acc  string
		date string

		verErr, stErr, accErr, dateErr error
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		ver, verErr = c.ReadSoftwareVersion()
	}()
	go func() {
		defer wg.Done()
		st, stErr = c.ReadSensorType()
	}()
	go func() {
		defer wg.Done()
		acc, accErr = c.ReadAccuracy()
	}()
	go func() {
		defer wg.Done()
		date, dateErr = c.ReadCalibrationDate()
	}()
	wg.Wait()

	// 任一成功即视为部分成功；全部失败才返回错误。
// 部分查询失败时，Errors 字段记录具体失败原因，前端可据此区分"真实空值"与"查询失败"。
	if verErr != nil && stErr != nil && accErr != nil && dateErr != nil {
		return CDPDeviceInfoDTO{}, fmt.Errorf("cdp: 全部设备信息查询失败: ver=%v st=%v acc=%v date=%v",
			verErr, stErr, accErr, dateErr)
	}

	dto := CDPDeviceInfoDTO{
		SoftwareVersion: ver,
		SensorType:      st,
		Accuracy:        acc,
		CalibrationDate: date,
		BaudRate:         cdp.DefaultBaudRate, // 当前连接波特率（与 NewClient 配置一致）
	}

	// 收集部分失败的错误信息，便于前端展示
	errors := make(map[string]string)
	if verErr != nil {
		errors["softwareVersion"] = verErr.Error()
	}
	if stErr != nil {
		errors["sensorType"] = stErr.Error()
	}
	if accErr != nil {
		errors["accuracy"] = accErr.Error()
	}
	if dateErr != nil {
		errors["calibrationDate"] = dateErr.Error()
	}
	if len(errors) > 0 {
		dto.Errors = errors
	}

	return dto, nil
}

// ============================================================================
// mock 模式兜底数据
//
// 当 CDP 设备以 mock 驱动运行（无真实压力校验仪硬件，或 CDPAutoConnect=false）
// 时，协议级查询方法返回以下默认值，而非 "底层驱动非 cdp.Driver" 错误。
// 数值与 mock 驱动读数（101.325 kPa 标准大气压）及代码注释约定（0~200 kPa）一致。
// ============================================================================

// mockCDPRange 返回 mock 模式下量程兜底数据。
func mockCDPRange() CDPRangeDTO {
	return CDPRangeDTO{
		MinValue:   "0.0000KPA",
		MaxValue:   "200.0000KPA",
		Unit:       "KPA",
		SensorType: "G",
		Accuracy:   "0.05%FS",
	}
}

// mockCDPSoftwareVersion 返回 mock 模式下软件版本兜底字符串。
func mockCDPSoftwareVersion() string {
	return "MOCK-v1.0"
}

// mockCDPSensorType 返回 mock 模式下传感器类型兜底（表压 G）。
func mockCDPSensorType() string {
	return "G"
}

// mockCDPDeviceInfo 返回 mock 模式下综合设备信息兜底。
func mockCDPDeviceInfo() CDPDeviceInfoDTO {
	return CDPDeviceInfoDTO{
		SoftwareVersion: mockCDPSoftwareVersion(),
		SensorType:      mockCDPSensorType(),
		Accuracy:        "0.05%FS",
		CalibrationDate: "2026-01-01",
		BaudRate:        cdp.DefaultBaudRate,
	}
}

// inferUnit 从量程字符串中推断单位（KPA / MPA）。
//
// 设备返回的 maxVal 形如 "   2.5000KPA"，无独立单位字段。
// 使用 TrimSpace + HasSuffix 判断，避免末尾空格或大小写差异漏判。
func inferUnit(maxVal string) string {
	s := strings.TrimSpace(maxVal)
	upper := strings.ToUpper(s)
	switch {
	case strings.HasSuffix(upper, "KPA"):
		return "KPA"
	case strings.HasSuffix(upper, "MPA"):
		return "MPA"
	default:
		return ""
	}
}
