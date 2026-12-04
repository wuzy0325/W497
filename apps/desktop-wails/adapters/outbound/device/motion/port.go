// Package motion 中的 port.go 提供 MotionController 接口别名与 SimulatedController 实现。
//
// MotionController 接口定义已上移至 ports 包（ports/motion.go），
// 本文件通过类型别名保持向后兼容，b140 子包无需修改。
//
// SimulatedController 是模拟实现（内存仿真），属于适配器层实现，
// 保留在本包中，不随接口上移。
package motion

import (
	"context"
	"fmt"
	"sync"
	"time"

	"w497/desktop-wails/ports"
	apperrors "w497/desktop-wails/shared/errors"
)

// MotionController 类型别名，指向 ports 包中的接口定义。
// 所有方法签名与 ports.MotionController 完全一致。
type MotionController = ports.MotionController

// 编译时断言：B140Controller 与 SimulatedController 必须实现 MotionController 接口。
// 这些断言在对应实现文件中分别声明：
//   var _ MotionController = (*B140Controller)(nil)
//   var _ MotionController = (*SimulatedController)(nil)

// ============================================================================
// SimulatedController 模拟实现（用于开发与测试）
// ============================================================================

// SimulatedController 运动控制器的模拟实现。
//
// 用于开发与单元测试：不依赖真实硬件，所有操作在内存中完成；
// 行为简化为"瞬时移动"——调用 MoveTo/MoveBy 后位置立即更新到位，
// 因此 AxisStatus.Moving 在 mock 中始终为 false（无法观测到运动过程）。
//
// 支持脚本化故障注入（用户规则 #8 设备抽象层）：超时、错误码、慢响应、断线。
// 故障注入字段仅供测试使用，生产代码不调用 setter 方法。
type SimulatedController struct {
	// profile 控制器配置档案。
	profile MotionControllerProfile
	// mu 保护 status 与 positions 的并发访问。
	mu sync.Mutex
	// status 控制器级别状态（连接、急停、轴状态快照等）。
	status ControllerStatus
	// positions 各轴当前位置（工程单位），由 profile.Axes 中启用的轴构成键。
	positions map[AxisName]float64

	// ===== 故障注入字段（仅供测试使用） =====
	// failOnConnect 若不为空，Connect 返回此错误。
	failOnConnect error
	// failOnMoveTo 若不为空，MoveTo 返回此错误。
	failOnMoveTo error
	// moveToDelay MoveTo 调用的延迟时长（模拟慢响应）。
	moveToDelay time.Duration
	// disconnectAfter 若 > 0，第 N 次 MoveTo/Status 调用后自动断开连接（模拟断线）。
	// 注意：N 次调用成功后，第 N+1 次调用因 connected=false 返回"控制器未连接"错误。
	disconnectAfter int
	// callCount 已发生的 MoveTo/Status 调用次数（与 disconnectAfter 配合使用）。
	callCount int
}

// NewSimulatedController 构造模拟运动控制器。
//
// 入参 profile 用于初始化控制器型号、轴配置等元信息；
// 调用 Connect 后所有启用轴的位置初始化为 0。
func NewSimulatedController(profile MotionControllerProfile) *SimulatedController {
	return &SimulatedController{
		profile:   profile,
		positions: make(map[AxisName]float64),
	}
}

// ============================================================================
// 故障注入 API（仅供测试使用）
// ============================================================================

// InjectConnectError 注入 Connect 错误（传 nil 清除故障）。
//
// 用例：测试 MotionManager.Connect 在设备故障时的错误传播。
func (c *SimulatedController) InjectConnectError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failOnConnect = err
}

// InjectMoveToError 注入 MoveTo 错误（传 nil 清除故障）。
//
// 用例：测试 MoveTo 在控制器拒绝命令时的错误传播。
func (c *SimulatedController) InjectMoveToError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failOnMoveTo = err
}

// InjectSlowResponse 注入慢响应延迟（传 0 清除延迟）。
//
// 用例：测试上层在设备慢响应时的超时与取消行为。
func (c *SimulatedController) InjectSlowResponse(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.moveToDelay = d
}

// InjectDisconnectAfter 注入第 N 次调用后断开连接（传 0 清除）。
//
// 语义：N 次 MoveTo/Status 调用成功后，第 N+1 次调用因 connected=false
// 返回"控制器未连接"错误，模拟真实设备掉线场景。
// 重置时会同步清零 callCount，便于多次测试复用同一控制器实例。
func (c *SimulatedController) InjectDisconnectAfter(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.disconnectAfter = n
	c.callCount = 0
}

// maybeFailAndCount 故障注入统一入口：
//   - 检查延迟，模拟慢响应；
//   - 递增调用计数；
//   - 若达到 disconnectAfter 阈值（callCount > disconnectAfter），主动断开连接；
//   - 返回 nil（保留 error 返回值便于未来扩展为强制失败）。
//
// 调用方在方法入口调用本助手，随后自行检查 connected/failOnXxx 等状态。
// 注意：本方法不在持锁期间 sleep，避免阻塞其他 goroutine 访问控制器。
func (c *SimulatedController) maybeFailAndCount() error {
	// 第一步：读取延迟并在锁外 sleep，避免长延迟期间持锁阻塞其他方法。
	c.mu.Lock()
	delay := c.moveToDelay
	c.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	// 第二步：递增调用计数，并按阈值决定是否断开连接。
	c.mu.Lock()
	defer c.mu.Unlock()
	c.callCount++
	// 使用严格大于：disconnectAfter=N 表示 N 次成功后第 N+1 次断线，
	// 与"第 N 次调用后断开"的自然语义一致。
	if c.disconnectAfter > 0 && c.callCount > c.disconnectAfter {
		c.status.Connected = false
		c.status.LastError = "模拟断线"
	}
	return nil
}

// Connect 建立 TCP 连接并完成控制器初始化。
//
// 模拟实现：标记为已连接，并将所有启用轴的位置初始化为 0。
// 若已通过 InjectConnectError 注入错误，则直接返回注入错误。
func (c *SimulatedController) Connect(ctx context.Context) error {
	_ = ctx
	// 故障注入：若已注入 Connect 错误，直接返回（不更新连接状态）。
	c.mu.Lock()
	injected := c.failOnConnect
	c.mu.Unlock()
	if injected != nil {
		return injected
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status = ControllerStatus{
		ID:               c.profile.ID,
		Name:             c.profile.Name,
		Type:             c.profile.Type,
		Connected:        true,
		EmergencyStopped: false,
		Axes:             c.buildAxesLocked(),
	}
	for _, ax := range c.profile.Axes {
		if ax.Enabled {
			c.positions[ax.Name] = 0
		}
	}
	return nil
}

// Disconnect 停止所有轴运动并关闭 TCP 连接。
//
// 模拟实现：仅标记为未连接；不清理 positions，便于重连后保留状态。
func (c *SimulatedController) Disconnect(ctx context.Context) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.Connected = false
	for i := range c.status.Axes {
		c.status.Axes[i].Moving = false
	}
	return nil
}

// Status 读取控制器与各轴的实时状态。
//
// 返回 ControllerStatus 的深拷贝，避免外部修改影响内部状态。
// 故障注入：通过 maybeFailAndCount 计入调用次数与慢响应延迟，
// 若 disconnectAfter 阈值触发则 connected=false，本方法仍返回状态副本（不返回错误）。
func (c *SimulatedController) Status(ctx context.Context) (ControllerStatus, error) {
	_ = ctx
	// 故障注入：递增调用计数，可能触发断线。
	if err := c.maybeFailAndCount(); err != nil {
		return ControllerStatus{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// 基于 positions 重建各轴状态，确保返回最新位置。
	c.status.Axes = c.buildAxesLocked()
	// 返回副本：拷贝 Axes 切片，避免外部修改内部状态。
	out := c.status
	out.Axes = append([]AxisStatus(nil), c.status.Axes...)
	return out, nil
}

// MoveTo 绝对定位：将指定轴移动到目标位置。
//
// 模拟实现：限位校验通过后立即更新位置（瞬时移动）。
// Moving 标记在同一锁内先置 true 再置 false，模拟瞬时运动过程（不可观测）。
// 故障注入：先经 maybeFailAndCount（慢响应 + 断线计数），
// 再检查 failOnMoveTo 注入错误，最后执行原有逻辑（含 connected 校验）。
func (c *SimulatedController) MoveTo(ctx context.Context, axis AxisName, position float64) error {
	_ = ctx
	// 故障注入：慢响应延迟 + 调用计数 + 可能触发断线。
	if err := c.maybeFailAndCount(); err != nil {
		return err
	}
	// 故障注入：若已注入 MoveTo 错误，直接返回。
	c.mu.Lock()
	injected := c.failOnMoveTo
	c.mu.Unlock()
	if injected != nil {
		return injected
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.status.Connected {
		return apperrors.New("MOTION_SIM_NOT_CONNECTED", "控制器未连接")
	}
	if c.status.EmergencyStopped {
		return apperrors.New("MOTION_SIM_EMERGENCY_STOPPED", "控制器处于急停状态")
	}
	cfg, ok := c.findAxisLocked(axis)
	if !ok {
		return apperrors.New("MOTION_SIM_AXIS_INVALID", fmt.Sprintf("未知轴 %q", axis))
	}
	if cfg.MinLimit != nil && position < *cfg.MinLimit {
		return apperrors.New("MOTION_SIM_LIMIT_EXCEEDED", fmt.Sprintf("轴 %q 目标位置 %v 低于负向限位 %v", axis, position, *cfg.MinLimit))
	}
	if cfg.MaxLimit != nil && position > *cfg.MaxLimit {
		return apperrors.New("MOTION_SIM_LIMIT_EXCEEDED", fmt.Sprintf("轴 %q 目标位置 %v 超过正向限位 %v", axis, position, *cfg.MaxLimit))
	}
	// 模拟瞬时移动：先标记 Moving=true，立即复位（同锁内不可观测）。
	c.positions[axis] = position
	return nil
}

// MoveBy 相对定位：将指定轴增量移动 delta。
//
// 模拟实现：在当前位置基础上叠加 delta，并执行限位校验。
// 故障注入：通过 maybeFailAndCount 计入调用次数与慢响应延迟（与 MoveTo 共享计数器）。
func (c *SimulatedController) MoveBy(ctx context.Context, axis AxisName, delta float64) error {
	_ = ctx
	// 故障注入：慢响应延迟 + 调用计数 + 可能触发断线。
	if err := c.maybeFailAndCount(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.status.Connected {
		return apperrors.New("MOTION_SIM_NOT_CONNECTED", "控制器未连接")
	}
	if c.status.EmergencyStopped {
		return apperrors.New("MOTION_SIM_EMERGENCY_STOPPED", "控制器处于急停状态")
	}
	cfg, ok := c.findAxisLocked(axis)
	if !ok {
		return apperrors.New("MOTION_SIM_AXIS_INVALID", fmt.Sprintf("未知轴 %q", axis))
	}
	target := c.positions[axis] + delta
	if cfg.MinLimit != nil && target < *cfg.MinLimit {
		return apperrors.New("MOTION_SIM_LIMIT_EXCEEDED", fmt.Sprintf("轴 %q 目标位置 %v 低于负向限位 %v", axis, target, *cfg.MinLimit))
	}
	if cfg.MaxLimit != nil && target > *cfg.MaxLimit {
		return apperrors.New("MOTION_SIM_LIMIT_EXCEEDED", fmt.Sprintf("轴 %q 目标位置 %v 超过正向限位 %v", axis, target, *cfg.MaxLimit))
	}
	c.positions[axis] = target
	return nil
}

// Jog 点动：以指定速度移动轴。
//
// 模拟实现：按 velocity 符号移动 1 个工程单位；
// velocity > 0 正向移动，velocity < 0 反向移动，velocity == 0 不移动（视为停止）。
func (c *SimulatedController) Jog(ctx context.Context, axis AxisName, velocity float64) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.status.Connected {
		return apperrors.New("MOTION_SIM_NOT_CONNECTED", "控制器未连接")
	}
	if c.status.EmergencyStopped {
		return apperrors.New("MOTION_SIM_EMERGENCY_STOPPED", "控制器处于急停状态")
	}
	if _, ok := c.findAxisLocked(axis); !ok {
		return apperrors.New("MOTION_SIM_AXIS_INVALID", fmt.Sprintf("未知轴 %q", axis))
	}
	if velocity > 0 {
		c.positions[axis] += 1
	} else if velocity < 0 {
		c.positions[axis] -= 1
	}
	return nil
}

// Home 回零：执行控制器的回零序列。
//
// 模拟实现：将指定轴位置归零。
func (c *SimulatedController) Home(ctx context.Context, axis AxisName) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.status.Connected {
		return apperrors.New("MOTION_SIM_NOT_CONNECTED", "控制器未连接")
	}
	if c.status.EmergencyStopped {
		return apperrors.New("MOTION_SIM_EMERGENCY_STOPPED", "控制器处于急停状态")
	}
	if _, ok := c.findAxisLocked(axis); !ok {
		return apperrors.New("MOTION_SIM_AXIS_INVALID", fmt.Sprintf("未知轴 %q", axis))
	}
	c.positions[axis] = 0
	return nil
}

// Stop 停止指定轴运动；axis 为空字符串时停止所有轴。
//
// 模拟实现：由于运动为瞬时完成，Moving 始终为 false，此处仅做语义实现。
func (c *SimulatedController) Stop(ctx context.Context, axis AxisName) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.status.Axes {
		if axis == "" || c.status.Axes[i].Name == axis {
			c.status.Axes[i].Moving = false
		}
	}
	return nil
}

// EmergencyStop 急停：立即中止所有轴运动并禁用伺服。
//
// 模拟实现：标记 EmergencyStopped=true，所有轴 Moving=false。
func (c *SimulatedController) EmergencyStop(ctx context.Context) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.EmergencyStopped = true
	for i := range c.status.Axes {
		c.status.Axes[i].Moving = false
	}
	return nil
}

// ResetEmergencyStop 解除急停：恢复伺服使能并重应用方向配置。
//
// 模拟实现：标记 EmergencyStopped=false。
func (c *SimulatedController) ResetEmergencyStop(ctx context.Context) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.EmergencyStopped = false
	return nil
}

// DefinePosition 定义当前位置为指定值（设置原点偏移）。
//
// 模拟实现：直接将 positions[axis] 设置为指定值，不改变物理位置。
func (c *SimulatedController) DefinePosition(ctx context.Context, axis AxisName, position float64) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.findAxisLocked(axis); !ok {
		return apperrors.New("MOTION_SIM_AXIS_INVALID", fmt.Sprintf("未知轴 %q", axis))
	}
	c.positions[axis] = position
	return nil
}

// GetProfile 返回控制器的配置档案。
func (c *SimulatedController) GetProfile() MotionControllerProfile {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.profile
}

// ApplyConfig 应用新的配置档案。
//
// 模拟实现：仅更新内部 profile（简化为不断开重连）；
// 真实实现通常需要先 Disconnect 再 Connect 以使新配置生效。
func (c *SimulatedController) ApplyConfig(ctx context.Context, profile MotionControllerProfile) error {
	_ = ctx
	c.mu.Lock()
	defer c.mu.Unlock()
	c.profile = profile
	return nil
}

// findAxisLocked 在 profile.Axes 中查找指定轴配置（调用方须持锁）。
func (c *SimulatedController) findAxisLocked(axis AxisName) (AxisConfig, bool) {
	for _, ax := range c.profile.Axes {
		if ax.Name == axis {
			return ax, true
		}
	}
	return AxisConfig{}, false
}

// buildAxesLocked 基于 positions 与 profile.Axes 构建各轴实时状态（调用方须持锁）。
//
// 仅包含 Enabled=true 的轴；位置取自 positions，其余字段为默认值（mock 中不可观测运动）。
func (c *SimulatedController) buildAxesLocked() []AxisStatus {
	axes := make([]AxisStatus, 0, len(c.profile.Axes))
	for _, cfg := range c.profile.Axes {
		if !cfg.Enabled {
			continue
		}
		pos := c.positions[cfg.Name]
		axes = append(axes, AxisStatus{
			Name:           cfg.Name,
			Position:       pos,
			TargetPosition: pos,
			Moving:         false,
			Homed:          false,
			PosLimit:       false,
			NegLimit:       false,
			PositionError:  0,
		})
	}
	return axes
}

// 编译时断言：SimulatedController 实现 MotionController 接口。
var _ MotionController = (*SimulatedController)(nil)