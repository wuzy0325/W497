package wails

import (
	"context"
	"fmt"
	"strings"
	"time"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/ports"
)

// DeviceDTO 用于向前端暴露的设备摘要信息。
type DeviceDTO struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

// MoveToRequest 绝对定位请求 DTO（与前端 testService.moveTo 对齐）。
//
// AxisID 形如 "motion-1" 或 "motion-1.axis0"；后者用 "." 后缀区分多轴控制器中的具体轴。
type MoveToRequest struct {
	AxisID   string  `json:"axisId"`
	AngleDeg float64 `json:"angleDeg"`
}

// JogRequest 点动请求 DTO（FR-MOT-03）。
//
// DeltaDeg 为相对当前角度的正负增量；由后端读取当前角度后转为绝对定位指令。
type JogRequest struct {
	AxisID   string  `json:"axisId"`
	DeltaDeg float64 `json:"deltaDeg"`
}

// DeviceService 是 Wails v3 注册到前端的服务对象。
//
// 并发安全：所有方法均通过 device.Manager 的内部锁保护；
// 单一 DeviceService 实例可被多个前端调用并发访问。
type DeviceService struct {
	mgr    *device.Manager
	bus    ports.IEventBus
	logger ports.ILogger
}

// NewDeviceService 构造 DeviceService。
//
// bus 可为 nil；若提供则在急停/复位时发布 estop.status 事件给前端。
func NewDeviceService(mgr *device.Manager, bus ports.IEventBus, logger ports.ILogger) *DeviceService {
	return &DeviceService{mgr: mgr, bus: bus, logger: logger}
}

// resolveMotion 把 "motion-1.axis0" 形式的 axisId 解析为底层设备 ID。
//
// 当前 mock 与 4 轴控制器共享同一个 motion 设备；以后接入 EtherCAT 多轴控制器时，
// 可在此处扩展按轴号分发到不同设备。
func (s *DeviceService) resolveMotion(axisID string) (ports.IDevice, error) {
	if axisID == "" {
		return nil, fmt.Errorf("axisId 不能为空")
	}
	deviceID := axisID
	if idx := strings.IndexByte(axisID, '.'); idx > 0 {
		deviceID = axisID[:idx]
	}
	d, ok := s.mgr.Get(deviceID)
	if !ok {
		return nil, fmt.Errorf("运动设备未找到: %s", deviceID)
	}
	if d.Type() != ports.DeviceTypeMotion {
		return nil, fmt.Errorf("设备 %s 非运动控制器", deviceID)
	}
	return d, nil
}

// List 返回所有已注册设备的摘要。
func (s *DeviceService) List() []DeviceDTO {
	ids := s.mgr.List()
	out := make([]DeviceDTO, 0, len(ids))
	for _, id := range ids {
		if d, ok := s.mgr.Get(id); ok {
			out = append(out, DeviceDTO{
				ID:     d.ID(),
				Type:   string(d.Type()),
				Status: string(d.Status()),
			})
		}
	}
	return out
}

// SetInverterFreq 设置变频器目标频率（手动模式使用）。
func (s *DeviceService) SetInverterFreq(id string, hz float64) error {
	d, ok := s.mgr.Get(id)
	if !ok {
		return fmt.Errorf("设备未找到: %s", id)
	}
	return d.Write(context.Background(), ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": hz},
	})
}

// MoveTo 控制运动轴绝对定位到指定角度（FR-MOT-04）。
//
// req.AxisID 支持 "motion-1" 或 "motion-1.axis0" 形式；后者将在 resolveMotion
// 中剥离 ".axisN" 后缀映射到底层设备。
// 角度必须 ≥ 0（FR-MOT-02），否则直接返回错误，不发命令。
func (s *DeviceService) MoveTo(req MoveToRequest) error {
	if req.AngleDeg < 0 {
		return fmt.Errorf("角度必须 ≥ 0°（FR-MOT-02），当前=%.2f", req.AngleDeg)
	}
	d, err := s.resolveMotion(req.AxisID)
	if err != nil {
		return err
	}
	return d.Write(context.Background(), ports.Command{
		Name:   "move_to",
		Params: map[string]float64{"angle": req.AngleDeg},
	})
}

// Jog 控制运动轴相对当前角度做增量定位（FR-MOT-03）。
//
// 实现方式：读取当前 angle → 加 delta → 校验 ≥ 0 → move_to。
// 当 Read 返回失败时回退到 delta 直接相加（依赖驱动幂等性）。
func (s *DeviceService) Jog(req JogRequest) error {
	d, err := s.resolveMotion(req.AxisID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	target := req.DeltaDeg
	if reading, readErr := d.Read(ctx); readErr == nil {
		if cur, ok := reading.Fields["angle"]; ok {
			target = cur + req.DeltaDeg
		}
	}
	if target < 0 {
		return fmt.Errorf("jog 后角度 %.2f° 违反正向约束（FR-MOT-02）", target)
	}
	return d.Write(context.Background(), ports.Command{
		Name:   "move_to",
		Params: map[string]float64{"angle": target},
	})
}

// EmergencyStop 紧急停车（FR-EXC-01）：把所有变频器频率设为 0，并广播急停状态。
func (s *DeviceService) EmergencyStop() error {
	for _, id := range s.mgr.List() {
		d, _ := s.mgr.Get(id)
		if d == nil {
			continue
		}
		if d.Type() == ports.DeviceTypeInverter {
			_ = d.Write(context.Background(), ports.Command{Name: "stop"})
		}
	}
	if s.bus != nil {
		s.bus.Publish("estop.status", map[string]any{"active": true})
	}
	if s.logger != nil {
		s.logger.Warn("触发紧急停车")
	}
	return nil
}

// ResetEmergencyStop 急停复位（FR-EXC-02）：仅广播 active=false。
//
// 设计取舍：复位不会自动恢复变频器输出；
// 复位的语义是"允许操作员重新启动任务"，由后续 StartTask 显式拉起 PID 闭环。
func (s *DeviceService) ResetEmergencyStop() error {
	if s.bus != nil {
		s.bus.Publish("estop.status", map[string]any{"active": false})
	}
	if s.logger != nil {
		s.logger.Info("急停复位")
	}
	return nil
}
