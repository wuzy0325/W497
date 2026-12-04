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
	Driver string `json:"driver"` // 驱动名，供 UI 区分真实/模拟设备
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

	// taskStopper 由 app 装配时注入 UseCase.Stop，用于急停时同时停掉 PID 与任务。
	// 仅在启动期赋值，之后只读。
	taskStopper func() error
}

// NewDeviceService 构造 DeviceService。
//
// bus 可为 nil；若提供则在急停/复位时发布 estop.status 事件给前端。
func NewDeviceService(mgr *device.Manager, bus ports.IEventBus, logger ports.ILogger) *DeviceService {
	return &DeviceService{mgr: mgr, bus: bus, logger: logger}
}

// SetTaskStopper 注入急停时的任务/PID 停止回调（由 app 装配阶段调用）。
func (s *DeviceService) SetTaskStopper(fn func() error) {
	s.taskStopper = fn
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
				Driver: s.mgr.DriverOf(id),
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

// EmergencyStop 软件急停（FR-EXC-01）。
//
// 联动三件事：停止 PID 与任务、停变频器、急停运动轴；随后广播急停态。
//
// 安全语义：
//   - 急停态先广播（安全优先）：即使设备写入失败，UI 也必须立刻进入急停态；
//   - 下发失败不静默吞掉，聚合后返回，让调用方知道"请求已发但设备未确认"；
//   - 现场是否有真实停机/急停反馈需以 PLC 或设备面板为准——当前点表没有运行与急停状态点。
func (s *DeviceService) EmergencyStop() error {
	ctx := context.Background()
	var failures []string

	if s.taskStopper != nil {
		if err := s.taskStopper(); err != nil && !strings.Contains(err.Error(), "没有运行中的任务") {
			failures = append(failures, "停止任务: "+err.Error())
		}
	}

	for _, id := range s.mgr.List() {
		d, _ := s.mgr.Get(id)
		if d == nil {
			continue
		}
		switch d.Type() {
		case ports.DeviceTypeInverter:
			if err := d.Write(ctx, ports.Command{Name: "stop"}); err != nil {
				failures = append(failures, fmt.Sprintf("变频器 %s 停止: %v", id, err))
			}
		case ports.DeviceTypeMotion:
			if err := d.Write(ctx, ports.Command{Name: "estop"}); err != nil {
				failures = append(failures, fmt.Sprintf("运动控制器 %s 急停: %v", id, err))
			}
		}
	}

	if s.bus != nil {
		s.bus.Publish("estop.status", map[string]any{"active": true})
	}
	if s.logger != nil {
		s.logger.Warn("触发软件急停", ports.F("failures", strings.Join(failures, "; ")))
	}
	if len(failures) > 0 {
		return fmt.Errorf("急停请求已下发，但部分设备未确认: %s", strings.Join(failures, "; "))
	}
	return nil
}

// ResetEmergencyStop 急停复位（FR-EXC-02）：仅解除软件急停锁，广播 active=false。
//
// 刻意不做两件事：
//   - 不自动恢复变频器输出或 PID（由后续 StartTask 显式拉起）；
//   - 不下发 PLC 故障复位（40004）——故障复位由 ResetFault 独立承担，
//     避免"解急停"和"复位故障"被混为一谈。
func (s *DeviceService) ResetEmergencyStop() error {
	if s.bus != nil {
		s.bus.Publish("estop.status", map[string]any{"active": false})
	}
	if s.logger != nil {
		s.logger.Info("急停复位")
	}
	return nil
}

// ResetFault 对指定变频器下发故障复位（40004 写 1）。
// 与急停解锁相互独立：可单独复位故障，不会解除急停，也不会恢复输出。
func (s *DeviceService) ResetFault(id string) error {
	d, ok := s.mgr.Get(id)
	if !ok {
		return fmt.Errorf("设备未找到: %s", id)
	}
	if d.Type() != ports.DeviceTypeInverter {
		return fmt.Errorf("设备 %s 非变频器", id)
	}
	return d.Write(context.Background(), ports.Command{Name: "reset"})
}
