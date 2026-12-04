// Package wails 中的 motion_service.go 实现 MotionService 入站适配器。
//
// MotionService 暴露运动控制器 API 给前端，方法名以 `Motion` 前缀命名
// （与前端 motionService.ts 调用方法严格对齐），覆盖以下场景：
//   - Profile 管理（查询 / 新增更新 / 删除）；
//   - 连接管理（连接 / 断开）；
//   - 运动控制（绝对定位 / 相对定位 / 点动）；
//   - 回原点 / 停止 / 急停 / 复位 / 定义位置；
//   - 状态查询。
//
// 设计原则（对应用户规则）：
//   - 规则 5/6：使用接口与类型注解，DTO 与内部领域模型分层清晰；
//   - 规则 7：所有方法均委托给 MotionManager，Manager 内部通过 sync.RWMutex
//     保证多 goroutine 并发安全；
//   - 规则 8：通过 MotionManager 屏蔽不同型号控制器差异，对前端提供统一接口。
//
// 注意：
//   - 所有公开方法接受值类型参数（不用指针），Wails v3 反序列化要求值类型；
//   - import 时 application/motion 与 adapters/outbound/device/motion 包名相同，
//     使用 appmotion / devmotion 别名区分。
package wails

import (
	"context"
	"fmt"
	"time"

	devmotion "w497/desktop-wails/adapters/outbound/device/motion"
	appmotion "w497/desktop-wails/application/motion"
	"w497/desktop-wails/ports"
)

// ============================================================================
// SubTask 8.11: DTO 结构定义（与前端 TypeScript 类型字段对齐，camelCase JSON tag）
// ============================================================================

// MotionAxisConfigDTO 单个轴的配置 DTO（对应前端 AxisConfig）。
//
// 数值类参数使用指针类型以支持 omitempty 语义：未配置时不出现在 JSON 中，
// 便于与前端默认值合并。
type MotionAxisConfigDTO struct {
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	Kind            string   `json:"kind"`
	StepsPerRev     *int     `json:"stepsPerRev,omitempty"`
	MicroSteps      *int     `json:"microSteps,omitempty"`
	Lead            *float64 `json:"lead,omitempty"`
	GearRatio       *float64 `json:"gearRatio,omitempty"`
	MaxSpeed        *float64 `json:"maxSpeed,omitempty"`
	MinLimit        *float64 `json:"minLimit,omitempty"`
	MaxLimit        *float64 `json:"maxLimit,omitempty"`
	Inverted        bool     `json:"inverted"`
	EncoderInverted bool     `json:"encoderInverted"`
	PositionSource  string   `json:"positionSource"`
	EncoderScale    *float64 `json:"encoderScale,omitempty"`
}

// MotionControllerProfileDTO 运动控制器配置档案 DTO（对应前端 MotionControllerProfile）。
type MotionControllerProfileDTO struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Type        string                `json:"type"`
	Address     string                `json:"address"`
	Port        int                   `json:"port"`
	AutoConnect bool                  `json:"autoConnect"`
	Axes        []MotionAxisConfigDTO `json:"axes"`
}

// MotionAxisStatusDTO 单个轴的实时状态 DTO（对应前端 AxisStatus）。
type MotionAxisStatusDTO struct {
	Name           string  `json:"name"`
	Position       float64 `json:"position"`
	TargetPosition float64 `json:"targetPosition"`
	Moving         bool    `json:"moving"`
	Homed          bool    `json:"homed"`
	PosLimit       bool    `json:"posLimit"`
	NegLimit       bool    `json:"negLimit"`
	PositionError  float64 `json:"positionError"`
}

// MotionControllerStatusDTO 控制器实时状态 DTO（对应前端 MotionControllerStatus）。
type MotionControllerStatusDTO struct {
	ID               string                `json:"id"`
	Name             string                `json:"name"`
	Type             string                `json:"type"`
	Connected        bool                  `json:"connected"`
	EmergencyStopped bool                  `json:"emergencyStopped"`
	Axes             []MotionAxisStatusDTO `json:"axes"`
	LastError        string                `json:"lastError,omitempty"`
}

// ============================================================================
// SubTask 8.1 / 8.2: MotionService 结构与构造函数
// ============================================================================

// MotionService 是 Wails v3 注册到前端的运动控制器服务。
//
// 并发安全：所有方法均委托给 MotionManager，Manager 内部通过 sync.RWMutex
// 保护 controllers map 与 lastSnapshot；单一 MotionService 实例可被多个前端
// 调用并发访问。
type MotionService struct {
	mgr    *appmotion.MotionManager
	logger ports.ILogger
}

// NewMotionService 构造 MotionService 实例。
//
// 入参：
//   - mgr    ：MotionManager 实例（由 App.Startup 构造）；
//   - logger：日志记录器（可为 nil）。
func NewMotionService(mgr *appmotion.MotionManager, logger ports.ILogger) *MotionService {
	return &MotionService{mgr: mgr, logger: logger}
}

// ============================================================================
// context 辅助函数
// ============================================================================
//
// Wails v3 Service 方法签名约定：方法不接收 context.Context 参数
// （Wails 通过反射注册方法，参数仅由前端传入）。因此 MotionService 无法
// 直接接收前端 ctx 来支持前端取消。
//
// 替代策略：为每次 I/O 调用设置统一超时 context，避免单次故障（如网络挂起、
// 控制器死锁）阻塞前端调用线程。应用退出时由 App.Shutdown 主动断开所有
// 控制器，无需依赖 ctx 取消。
//
// 拆分两个超时档位：
//   - 短操作（5s）：状态查询 / 断开 / 停止 / 点动 / 定义位置 / 复位急停
//   - 长操作（10s）：连接 / 绝对定位 / 相对定位 / 回原点 / 急停
//     （连接涉及 TCP 握手，运动命令可能等待控制器响应，需要更长超时）

// withServiceCtx 创建带 5s 超时的 context，用于 Wails Service 短操作。
//
// 返回 ctx 与 cancel 函数；调用方必须 defer cancel() 释放资源。
func withServiceCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// withLongOpCtx 创建带 10s 超时的 context，用于 Connect/MoveTo 等 Wails Service 长操作。
//
// 返回 ctx 与 cancel 函数；调用方必须 defer cancel() 释放资源。
func withLongOpCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

// ============================================================================
// 内部转换函数：领域模型 ↔ DTO
// ============================================================================

// profileToDTO 将内部 MotionControllerProfile 转换为前端 DTO。
func profileToDTO(p devmotion.MotionControllerProfile) MotionControllerProfileDTO {
	axes := make([]MotionAxisConfigDTO, 0, len(p.Axes))
	for _, a := range p.Axes {
		axes = append(axes, MotionAxisConfigDTO{
			Name:            string(a.Name),
			Enabled:         a.Enabled,
			Kind:            string(a.Kind),
			StepsPerRev:     a.StepsPerRev,
			MicroSteps:      a.MicroSteps,
			Lead:            a.Lead,
			GearRatio:       a.GearRatio,
			MaxSpeed:        a.MaxSpeed,
			MinLimit:        a.MinLimit,
			MaxLimit:        a.MaxLimit,
			Inverted:        a.Inverted,
			EncoderInverted: a.EncoderInverted,
			PositionSource:  string(a.PositionSource),
			EncoderScale:    a.EncoderScale,
		})
	}
	return MotionControllerProfileDTO{
		ID:          p.ID,
		Name:        p.Name,
		Type:        string(p.Type),
		Address:     p.Address,
		Port:        p.Port,
		AutoConnect: p.AutoConnect,
		Axes:        axes,
	}
}

// dtoToProfile 将前端 DTO 转换为内部 MotionControllerProfile。
func dtoToProfile(dto MotionControllerProfileDTO) devmotion.MotionControllerProfile {
	axes := make([]devmotion.AxisConfig, 0, len(dto.Axes))
	for _, a := range dto.Axes {
		axes = append(axes, devmotion.AxisConfig{
			Name:            devmotion.AxisName(a.Name),
			Enabled:         a.Enabled,
			Kind:            devmotion.AxisKind(a.Kind),
			StepsPerRev:     a.StepsPerRev,
			MicroSteps:      a.MicroSteps,
			Lead:            a.Lead,
			GearRatio:       a.GearRatio,
			MaxSpeed:        a.MaxSpeed,
			MinLimit:        a.MinLimit,
			MaxLimit:        a.MaxLimit,
			Inverted:        a.Inverted,
			EncoderInverted: a.EncoderInverted,
			PositionSource:  devmotion.PositionSource(a.PositionSource),
			EncoderScale:    a.EncoderScale,
		})
	}
	return devmotion.MotionControllerProfile{
		ID:          dto.ID,
		Name:        dto.Name,
		Type:        devmotion.ControllerType(dto.Type),
		Address:     dto.Address,
		Port:        dto.Port,
		AutoConnect: dto.AutoConnect,
		Axes:        axes,
	}
}

// statusToDTO 将内部 ControllerStatus 转换为前端 DTO。
func statusToDTO(s devmotion.ControllerStatus) MotionControllerStatusDTO {
	axes := make([]MotionAxisStatusDTO, 0, len(s.Axes))
	for _, a := range s.Axes {
		axes = append(axes, MotionAxisStatusDTO{
			Name:           string(a.Name),
			Position:       a.Position,
			TargetPosition: a.TargetPosition,
			Moving:         a.Moving,
			Homed:          a.Homed,
			PosLimit:       a.PosLimit,
			NegLimit:       a.NegLimit,
			PositionError:  a.PositionError,
		})
	}
	return MotionControllerStatusDTO{
		ID:               s.ID,
		Name:             s.Name,
		Type:             string(s.Type),
		Connected:        s.Connected,
		EmergencyStopped: s.EmergencyStopped,
		Axes:             axes,
		LastError:        s.LastError,
	}
}

// ============================================================================
// SubTask 8.3 / 8.4 / 8.5: Profile 管理
// ============================================================================

// MotionListProfiles 列出全部运动控制器配置档案。
//
// 返回所有已持久化的 Profile 列表（DTO 形式）；若无任何配置则返回空切片。
func (s *MotionService) MotionListProfiles() []MotionControllerProfileDTO {
	if s.mgr == nil {
		return []MotionControllerProfileDTO{}
	}
	profiles := s.mgr.GetProfiles()
	out := make([]MotionControllerProfileDTO, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, profileToDTO(p))
	}
	return out
}

// MotionUpsertProfile 新增或更新运动控制器配置档案。
//
// 若 profile.ID 在后端已存在则更新，否则新增。
// 同时会同步配置到已连接的 controller（通过 ApplyConfig）。
func (s *MotionService) MotionUpsertProfile(profile MotionControllerProfileDTO) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	return s.mgr.UpsertProfile(dtoToProfile(profile))
}

// MotionDeleteProfile 删除指定 ID 的运动控制器配置档案。
//
// 若该 ID 对应的 controller 已连接，会先断开连接再删除 Profile。
func (s *MotionService) MotionDeleteProfile(id string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	return s.mgr.DeleteProfile(id)
}

// ============================================================================
// SubTask 8.6: 连接管理
// ============================================================================

// MotionConnect 连接指定 ID 的运动控制器。
//
// 使用 10s 超时 context 调用 MotionManager.Connect。
// Wails v3 Service 方法不接收 ctx 参数，此处通过 withLongOpCtx 设置超时，
// 避免控制器异常时前端调用长时间阻塞；应用退出时 Shutdown 会主动断开。
func (s *MotionService) MotionConnect(id string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withLongOpCtx()
	defer cancel()
	return s.mgr.Connect(ctx, id)
}

// MotionDisconnect 断开指定 ID 的运动控制器连接。
//
// 注意：Disconnect 不删除 controller 实例，保留在 map 中以便后续重连。
// 使用 5s 超时 context，避免断开过程挂起阻塞前端。
func (s *MotionService) MotionDisconnect(id string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withServiceCtx()
	defer cancel()
	return s.mgr.Disconnect(ctx, id)
}

// ============================================================================
// SubTask 8.7: 运动控制（绝对定位 / 相对定位 / 点动）
// ============================================================================

// MotionMoveTo 控制指定轴移动到绝对目标位置。
//
// 入参：
//   - id       ：控制器唯一标识；
//   - axis     ：轴名称（"X"/"Y"/"Z"/"U"），由后端转为 motion.AxisName；
//   - position ：目标位置（直线轴为 mm，旋转轴为 °）。
//
// 使用 10s 超时 context：运动命令需等待控制器应答，超时档位与 Connect 一致。
func (s *MotionService) MotionMoveTo(id string, axis string, position float64) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withLongOpCtx()
	defer cancel()
	return s.mgr.MoveTo(ctx, id, devmotion.AxisName(axis), position)
}

// MotionMoveBy 控制指定轴相对当前位置移动指定增量。
//
// 入参：
//   - id    ：控制器唯一标识；
//   - axis  ：轴名称（"X"/"Y"/"Z"/"U"）；
//   - delta ：位移增量（直线轴为 mm，旋转轴为 °，可正可负）。
//
// 使用 10s 超时 context：运动命令需等待控制器应答，超时档位与 MoveTo 一致。
func (s *MotionService) MotionMoveBy(id string, axis string, delta float64) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withLongOpCtx()
	defer cancel()
	return s.mgr.MoveBy(ctx, id, devmotion.AxisName(axis), delta)
}

// MotionJog 以指定速度点动（Jog）指定轴。
//
// 入参：
//   - id       ：控制器唯一标识；
//   - axis     ：轴名称（"X"/"Y"/"Z"/"U"）；
//   - velocity ：目标速度（直线轴为 mm/s，旋转轴为 °/s，可正可负）。
//
// 使用 5s 超时 context：Jog 仅下发速度命令即返回，属于短操作。
func (s *MotionService) MotionJog(id string, axis string, velocity float64) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withServiceCtx()
	defer cancel()
	return s.mgr.Jog(ctx, id, devmotion.AxisName(axis), velocity)
}

// ============================================================================
// SubTask 8.8: 回原点 / 停止
// ============================================================================

// MotionHome 控制指定轴执行回原点（Home）操作。
//
// 使用 10s 超时 context：回原点过程较长，超时档位与 MoveTo 一致。
func (s *MotionService) MotionHome(id string, axis string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withLongOpCtx()
	defer cancel()
	return s.mgr.Home(ctx, id, devmotion.AxisName(axis))
}

// MotionStop 停止指定轴运动。
//
// 当 axis 传入空字符串时，由后端 controller 解释为停止全部轴。
// 使用 5s 超时 context：Stop 仅下发停止命令即返回，属于短操作。
func (s *MotionService) MotionStop(id string, axis string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withServiceCtx()
	defer cancel()
	return s.mgr.Stop(ctx, id, devmotion.AxisName(axis))
}

// ============================================================================
// SubTask 8.9: 急停 / 复位 / 定义位置
// ============================================================================

// MotionEmergencyStop 触发指定控制器的急停（Emergency Stop）。
//
// 急停后控制器进入急停状态，需调用 MotionResetEmergencyStop 复位后方可继续运动。
// 使用 10s 超时 context：急停为安全关键操作，需确保命令有机会送达控制器。
func (s *MotionService) MotionEmergencyStop(id string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withLongOpCtx()
	defer cancel()
	return s.mgr.EmergencyStop(ctx, id)
}

// MotionResetEmergencyStop 复位指定控制器的急停状态。
//
// 复位后恢复伺服使能并重新应用方向配置。
// 使用 5s 超时 context：复位操作仅下发命令即返回，属于短操作。
func (s *MotionService) MotionResetEmergencyStop(id string) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withServiceCtx()
	defer cancel()
	return s.mgr.ResetEmergencyStop(ctx, id)
}

// MotionDefinePosition 定义指定轴的当前位置为给定值（设置坐标原点偏置）。
//
// 入参：
//   - id       ：控制器唯一标识；
//   - axis     ：轴名称（"X"/"Y"/"Z"/"U"）；
//   - position ：要设定的当前位置值（直线轴为 mm，旋转轴为 °）。
//
// 使用 5s 超时 context：DefinePosition 仅下发偏置命令即返回，属于短操作。
func (s *MotionService) MotionDefinePosition(id string, axis string, position float64) error {
	if s.mgr == nil {
		return fmt.Errorf("motion: MotionManager 未初始化")
	}
	ctx, cancel := withServiceCtx()
	defer cancel()
	return s.mgr.DefinePosition(ctx, id, devmotion.AxisName(axis), position)
}

// ============================================================================
// SubTask 8.10: 状态查询
// ============================================================================

// MotionGetStatus 查询全部运动控制器的实时状态。
//
// 返回所有已注册控制器（无论是否已连接）的状态列表；
// 前端可据此刷新 UI 上的连接指示与各轴位置。
// 使用 5s 超时 context：状态查询属于短操作，避免单台控制器卡死阻塞整体刷新。
func (s *MotionService) MotionGetStatus() []MotionControllerStatusDTO {
	if s.mgr == nil {
		return []MotionControllerStatusDTO{}
	}
	ctx, cancel := withServiceCtx()
	defer cancel()
	statuses := s.mgr.StatusAll(ctx)
	out := make([]MotionControllerStatusDTO, 0, len(statuses))
	for _, st := range statuses {
		out = append(out, statusToDTO(st))
	}
	return out
}
