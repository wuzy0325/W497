// Package wails 中的 p1604_service.go 实现 P1604Service 入站适配器。
//
// P1604Service 暴露 DAQ-P-1604 压力扫描阀的 API 给前端，方法名以 `P1604` 前缀
// 命名（与前端 p1604Service.ts 调用严格对齐），覆盖以下场景：
//   - 实时 18 通道快照读取（P1604GetSnapshot：CH1~CH16 压力 + 大气压 + 大气温）
//   - 设备操作（零点校准 P1604ZeroCalibrate / 切换压力单位 P1604SetUnit）
//   - 局域网设备发现（P1604ScanDevices：UDP 广播 psi9000）
//
// 设计原则（对齐 CDPService）：
//   - DTO 与领域模型分层，JSON tag 与前端 camelCase 字段对齐；
//   - 实时快照优先走驱动缓存（不触发额外网络 IO）；mock 模式返回模拟数据兜底；
//   - 零点校准/切单位通过 IDevice.Write 统一路由到驱动 WriteOnce，mock 模式 no-op 成功。
package wails

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/adapters/outbound/device/mock"
	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// ============================================================================
// DTO 结构定义（与前端 TypeScript 类型字段对齐，camelCase JSON tag）
// ============================================================================

// P1604SnapshotDTO 压力扫描阀 18 通道实时快照 DTO。
type P1604SnapshotDTO struct {
	DeviceID  string    `json:"deviceId"` // 设备 ID
	Timestamp int64     `json:"ts"`       // 采样时间戳（Unix 毫秒）
	Unit      string    `json:"unit"`     // CH1~CH16 当前压力单位（psi/Pa/kPa/MPa/kgf/cm²）
	Values    []float64 `json:"values"`   // 长度 18：CH1~CH16 压力、CH17 大气压(Pa)、CH18 大气温(°C)
}

// P1604ScanResultDTO 局域网设备发现结果 DTO。
type P1604ScanResultDTO struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Address         string `json:"address"`
	Port            int    `json:"port"`
	MacAddress      string `json:"macAddress,omitempty"`
	SerialNumber    string `json:"serialNumber,omitempty"`
	FirmwareVersion string `json:"firmwareVersion,omitempty"`
}

// ============================================================================
// P1604Service 结构与构造函数
// ============================================================================

// P1604Service 是 Wails v3 注册到前端的压力扫描阀服务。
//
// 并发安全：所有设备查询/操作均委托给 device.Manager，Manager 内部 sync.RWMutex
// 保护设备表；协议级快照读取由驱动内部读写锁保护。
type P1604Service struct {
	mgr     *device.Manager
	scanner *p1604.Scanner

	// mockUnits 记录 mock 模式下各设备当前压力单位（mock.Driver 无硬件单位状态，
	// 由 Service 层维护，保证 mock 联调时切换单位后快照单位同步更新）。
	mockUnitMu sync.Mutex
	mockUnits  map[string]string
}

// NewP1604Service 构造 P1604Service 实例。
//
// logger 参数保留以与其他设备 Service 构造函数签名一致（当前实现未使用）。
func NewP1604Service(mgr *device.Manager, _ ports.ILogger) *P1604Service {
	return &P1604Service{
		mgr:       mgr,
		scanner:   p1604.NewScanner(),
		mockUnits: make(map[string]string),
	}
}

// mockUnit 返回 mock 模式下设备当前压力单位（未设置时回退默认 psi）。
func (s *P1604Service) mockUnit(id string) string {
	s.mockUnitMu.Lock()
	defer s.mockUnitMu.Unlock()
	if unit := s.mockUnits[id]; unit != "" {
		return unit
	}
	return p1604.DefaultUnit
}

// setMockUnit 记录 mock 模式下设备当前压力单位。
func (s *P1604Service) setMockUnit(id, unit string) {
	s.mockUnitMu.Lock()
	s.mockUnits[id] = unit
	s.mockUnitMu.Unlock()
}

// resolveBase 根据设备 ID 查找压力扫描阀对应的 BaseDevice。
func (s *P1604Service) resolveBase(id string) (*device.BaseDevice, error) {
	if s.mgr == nil {
		return nil, fmt.Errorf("p1604: 设备管理器未初始化")
	}
	dev, ok := s.mgr.Get(id)
	if !ok {
		return nil, fmt.Errorf("p1604: 设备未注册: %s", id)
	}
	if dev.Type() != ports.DeviceTypePressureScanner {
		return nil, fmt.Errorf("p1604: 设备类型不匹配: 期望 %s, 实际 %s",
			ports.DeviceTypePressureScanner, dev.Type())
	}
	base, ok := dev.(*device.BaseDevice)
	if !ok {
		return nil, fmt.Errorf("p1604: 底层设备非 BaseDevice: %T", dev)
	}
	return base, nil
}

// ============================================================================
// 快照与操作 API
// ============================================================================

// P1604GetSnapshot 读取最新 18 通道快照。
//
// 真实驱动：直接读取驱动后台 readLoop 缓存的最新数据帧（不触发额外网络 IO）；
// 尚未收到首帧时返回错误，前端轮询下一拍自动恢复。
// mock 驱动：读取 mock.ReadOnce 模拟读数并组装为同样的 18 通道快照（单位固定 psi）。
func (s *P1604Service) P1604GetSnapshot(id string) (P1604SnapshotDTO, error) {
	base, err := s.resolveBase(id)
	if err != nil {
		return P1604SnapshotDTO{}, err
	}

	if _, isMock := base.RawDriver().(*mock.Driver); isMock {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		reading, err := base.Read(ctx)
		if err != nil {
			return P1604SnapshotDTO{}, fmt.Errorf("p1604: 读取模拟快照失败: %w", err)
		}
		unit := s.mockUnit(id)
		values := p1604.ValuesFromFields(reading.Fields)
		// mock 读数基准单位为 psi（系数 1.0）：切换单位后按 EU 系数换算压力通道，
		// 使 mock 模式下单位切换不仅是标签变化（CH17 大气压/CH18 大气温不参与换算）。
		if factor, ok := p1604.CoefficientForUnit(unit); ok && unit != p1604.DefaultUnit {
			for i := 0; i < p1604.NumPressureChannels; i++ {
				values[i] *= factor
			}
		}
		ts := reading.Timestamp
		if ts.IsZero() {
			ts = time.Now()
		}
		return P1604SnapshotDTO{
			DeviceID:  id,
			Timestamp: ts.UnixMilli(),
			Unit:      unit,
			Values:    values,
		}, nil
	}

	drv, ok := base.RawDriver().(*p1604.Driver)
	if !ok {
		return P1604SnapshotDTO{}, fmt.Errorf("p1604: 底层驱动非 p1604.Driver: %T", base.RawDriver())
	}
	snapshot, ok := drv.Snapshot()
	if !ok {
		return P1604SnapshotDTO{}, fmt.Errorf("p1604: 设备 %s 尚未收到数据帧", id)
	}
	return P1604SnapshotDTO{
		DeviceID:  id,
		Timestamp: snapshot.Timestamp.UnixMilli(),
		Unit:      snapshot.Unit,
		Values:    snapshot.Values,
	}, nil
}

// P1604ZeroCalibrate 对全部 16 路压力通道执行零点校准（h 命令）。
//
// 注意：执行前被测通道必须处于零压状态，否则当前压力会被写成零点；
// h 仅更新设备内存零点系数（不写入非易失存储，行为对齐 WISPA）。
func (s *P1604Service) P1604ZeroCalibrate(id string) error {
	base, err := s.resolveBase(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := base.Write(ctx, ports.Command{Name: "zero_calibrate"}); err != nil {
		return fmt.Errorf("p1604: 零点校准失败: %w", err)
	}
	return nil
}

// P1604SetUnit 切换设备压力单位（写入 EU 系数 v01101）。
//
// 成功后设备后续数据流返回的压力值即按新单位换算，驱动缓存快照的 Unit 同步更新。
func (s *P1604Service) P1604SetUnit(id string, unit string) error {
	canonical, ok := p1604.NormalizeUnit(unit)
	if !ok {
		return fmt.Errorf("p1604: 不支持的压力单位 %q（支持: %s）",
			unit, strings.Join(p1604.SupportedUnits(), "/"))
	}
	coeff, ok := p1604.CoefficientForUnit(canonical)
	if !ok {
		return fmt.Errorf("p1604: 不支持的压力单位 %q", unit)
	}
	base, err := s.resolveBase(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := base.Write(ctx, ports.Command{
		Name:   "set_unit",
		Params: map[string]float64{"coefficient": coeff},
	}); err != nil {
		return fmt.Errorf("p1604: 切换压力单位 %s 失败: %w", canonical, err)
	}
	if _, isMock := base.RawDriver().(*mock.Driver); isMock {
		s.setMockUnit(id, canonical)
	}
	return nil
}

// P1604ScanDevices 通过 UDP 广播 psi9000 发现局域网内的 DAQ-P-1604 设备。
//
// 默认等待 3 秒收集响应（额外 500ms 余量用于收尾）；无设备响应时返回空列表和 nil 错误。
func (s *P1604Service) P1604ScanDevices() ([]P1604ScanResultDTO, error) {
	ctx, cancel := context.WithTimeout(context.Background(), p1604.DefaultScanTimeout+500*time.Millisecond)
	defer cancel()
	results, err := s.scanner.Discover(ctx, p1604.DefaultScanTimeout)
	if err != nil {
		return nil, err
	}
	out := make([]P1604ScanResultDTO, 0, len(results))
	for _, r := range results {
		out = append(out, P1604ScanResultDTO{
			ID:              r.ID,
			Name:            r.Name,
			Address:         r.Address,
			Port:            r.Port,
			MacAddress:      r.MacAddress,
			SerialNumber:    r.SerialNumber,
			FirmwareVersion: r.FirmwareVersion,
		})
	}
	return out, nil
}
