package backend

import (
	"context"
	"fmt"

	"w497/desktop-wails/adapters/device"
	"w497/desktop-wails/ports"
)

// DeviceDTO 用于向前端暴露的设备摘要信息。
//
// 字段命名遵循小驼峰（与 TypeScript 习惯保持一致）。
type DeviceDTO struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

// DeviceService 是 Wails v3 注册到前端的服务对象。
//
// 前端可通过 Wails 自动生成的 TS 绑定调用本服务的公开方法。
type DeviceService struct {
	mgr    *device.Manager
	logger ports.ILogger
}

// NewDeviceService 构造 DeviceService。
func NewDeviceService(mgr *device.Manager, logger ports.ILogger) *DeviceService {
	return &DeviceService{mgr: mgr, logger: logger}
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

// MoveTo 控制运动轴绝对定位到指定角度。
func (s *DeviceService) MoveTo(id string, angleDeg float64) error {
	d, ok := s.mgr.Get(id)
	if !ok {
		return fmt.Errorf("设备未找到: %s", id)
	}
	return d.Write(context.Background(), ports.Command{
		Name:   "move_to",
		Params: map[string]float64{"angle": angleDeg},
	})
}

// EmergencyStop 紧急停车：把所有变频器频率设为 0。
func (s *DeviceService) EmergencyStop() error {
	for _, id := range s.mgr.List() {
		d, _ := s.mgr.Get(id)
		if d == nil {
			continue
		}
		if d.Type() == ports.DeviceTypeInverter {
			_ = d.Write(context.Background(), ports.Command{
				Name: "stop",
			})
		}
	}
	if s.logger != nil {
		s.logger.Warn("触发紧急停车")
	}
	return nil
}
