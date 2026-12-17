// Package b140 实现 Galil DMC-B140-M 运动控制器的 TCP ASCII 协议驱动。
//
// 本文件（controller.go）负责：
//   - 实现 B140Controller 结构体，作为 motion.MotionController 接口的具体适配器；
//   - 维护与控制器的 TCP 长连接、按行读取响应、命令超时与取消；
//   - 将上层工程单位（mm/°）操作翻译为 B140 ASCII 命令序列；
//   - 缓存方向配置签名，避免每次运动重复下发 MT/CE 命令；
//   - 维护控制器与各轴的实时状态快照，供上层轮询。
//
// 并发模型（双锁设计）：
//   - mu sync.Mutex：保护 status 字段，所有公开方法在读写状态前先获取该锁；
//   - connMu sync.Mutex：保护 conn / reader 字段，sendCommand 内部获取该锁，
//     避免多 goroutine 同时向同一 TCP 连接写入命令造成响应错乱。
//     锁层级约定：mu 为外层锁，connMu 为内层锁，禁止反向获取，避免死锁。
//
// 设备抽象层考量：
//   - 每个 B140Controller 实例独占一条 TCP 连接，避免与其他设备互相阻塞；
//   - 通过 ctx + select 实现命令级超时与取消，单条命令异常不影响后续命令；
//   - 通过 axisMap 屏蔽逻辑轴名（X/Y/Z/U）与物理轴名（A/B/C/D）的差异。
//
// 参考：shared/device-sdk/go/motion/adapters/hardware/b140_motion.go。
package b140

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	motion "w497/desktop-wails/adapters/outbound/device/motion"
	"w497/desktop-wails/ports"
	apperrors "w497/desktop-wails/shared/errors"
)

// 编译时断言：B140Controller 必须实现 motion.MotionController 接口。
// 若接口签名变更后未同步更新实现，编译期即可发现。
var _ motion.MotionController = (*B140Controller)(nil)

// ============================================================================
// SubTask 3.2: B140Controller 结构与构造函数
// ============================================================================

// B140Controller Galil DMC-B140-M 运动控制器的具体实现。
//
// 字段说明：
//   - profile：控制器配置档案（连接信息 + 轴配置），不可变字段，仅通过 ApplyConfig 替换；
//   - mu：状态锁，保护 status 与 directionSignature 字段；
//   - connMu：连接锁，保护 conn 与 reader 字段；
//   - conn：TCP 长连接，由 Connect 建立、Disconnect 关闭；
//   - reader：基于 conn 的带缓冲读取器，按字节读取直至响应终止符；
//   - status：控制器实时状态快照，供 Status() 返回；
//   - directionSignature：方向配置签名（拼接各轴 Inverted 标志），
//     用于检测配置变化，避免重复下发 MT/CE 命令。
type B140Controller struct {
	profile            motion.MotionControllerProfile
	mu                 sync.Mutex // 状态锁：保护 status / directionSignature
	connMu             sync.Mutex // 连接锁：保护 conn / reader
	conn               net.Conn
	reader             *bufio.Reader
	status             motion.ControllerStatus
	directionSignature string
	logger             ports.ILogger // 结构化日志记录器；可为 nil，logWarn/logInfo 会做 nil 防御
}

// NewB140Controller 构造 B140 控制器实例。
//
// 入参：
//   - profile：控制器配置档案；若未指定 Port 则使用 DefaultPort；
//   - logger ：结构化日志记录器，可为 nil（nil 时日志相关方法静默跳过）。
//
// 返回：未连接状态的 B140Controller 指针；调用方需进一步调用 Connect 建立连接。
//
// 构造时不进行任何 IO 操作，便于在配置加载阶段批量创建控制器实例。
func NewB140Controller(profile motion.MotionControllerProfile, logger ports.ILogger) *B140Controller {
	// 未配置端口时回退到 B140 默认端口。
	if profile.Port == 0 {
		profile.Port = DefaultPort
	}
	status := motion.ControllerStatus{
		ID:               profile.ID,
		Name:             profile.Name,
		Type:             profile.Type,
		Connected:        false,
		EmergencyStopped: false,
		Axes:             make([]motion.AxisStatus, 0, len(profile.Axes)),
	}
	// 仅对启用轴生成状态占位项，避免上报未启用轴。
	for _, axisCfg := range profile.Axes {
		if axisCfg.Enabled {
			status.Axes = append(status.Axes, motion.AxisStatus{Name: axisCfg.Name})
		}
	}
	return &B140Controller{profile: profile, status: status, logger: logger}
}

// logWarn 安全记录 Warn 级别日志（logger 为 nil 时静默跳过）。
// 用于在并发或异常路径中输出告警，避免 nil logger 导致 panic。
func (c *B140Controller) logWarn(msg string, fields ...ports.LogField) {
	if c.logger != nil {
		c.logger.Warn(msg, fields...)
	}
}

// logInfo 安全记录 Info 级别日志（logger 为 nil 时静默跳过）。
func (c *B140Controller) logInfo(msg string, fields ...ports.LogField) {
	if c.logger != nil {
		c.logger.Info(msg, fields...)
	}
}

// ============================================================================
// SubTask 3.3: Connect
// ============================================================================

// Connect 建立 TCP 连接并完成控制器初始化。
//
// 流程：
//  1. 通过 mu + 已连接检查防止重复连接；
//  2. net.DialTimeout 拨号（5 秒超时），失败时记录 LastError 并返回；
//  3. 创建 bufio.Reader，便于按字节读取响应终止符；
//  4. 发送 SH 使能伺服；
//  5. 遍历每根启用轴：根据 Inverted 发送 MT<轴>=±2，根据 EncoderInverted 发送 CE<轴>=0/2；
//  6. 缓存方向配置签名，后续命令无需重复下发 MT/CE；
//  7. 更新 status.Connected = true。
//
// 任一初始化命令失败均触发 connectCleanup：关闭连接、清空 reader、记录错误。
func (c *B140Controller) Connect(ctx context.Context) error {
	c.mu.Lock()
	if c.status.Connected {
		c.mu.Unlock()
		return nil
	}
	// 锁内快照 profile，避免拨号期间被 ApplyConfig 并发修改 profile 后造成配置与连接错配。
	profileSnapshot := c.profile
	// 使用 net.JoinHostPort 而非 fmt.Sprintf，正确处理 IPv6 地址（需用方括号包裹）。
	address := net.JoinHostPort(profileSnapshot.Address, strconv.Itoa(profileSnapshot.Port))
	c.mu.Unlock()

	// TCP 拨号；连接超时由 net.DialTimeout 控制，与命令超时解耦。
	conn, err := net.DialTimeout("tcp", address, CommandTimeout)
	if err != nil {
		c.mu.Lock()
		c.status.LastError = err.Error()
		c.mu.Unlock()
		c.logWarn("b140: TCP 连接失败", ports.F("addr", address), ports.F("err", err.Error()))
		// 错误码 B140_CONNECT_FAIL：TCP 拨号失败，包装底层网络错误便于排障。
		return apperrors.New("B140_CONNECT_FAIL", "TCP 连接失败 "+address).Wrap(err)
	}

	c.mu.Lock()
	// 并发 Connect 防御：若另一 goroutine 已完成连接，丢弃本次连接。
	if c.status.Connected {
		c.mu.Unlock()
		_ = conn.Close()
		return nil
	}
	// ApplyConfig 并发防御：若拨号期间 profile 已变更（Address/Port 变化），
	// 放弃本次连接返回 nil，让 ApplyConfig 流程接管重连，避免使用过期配置初始化。
	if c.profile.Address != profileSnapshot.Address || c.profile.Port != profileSnapshot.Port {
		c.mu.Unlock()
		_ = conn.Close()
		return nil
	}
	c.connMu.Lock()
	c.conn = conn
	c.reader = bufio.NewReader(conn)
	c.connMu.Unlock()
	// 重置方向签名，强制在初始化阶段重新下发 MT/CE。
	c.directionSignature = ""
	// 后续初始化命令使用 profileSnapshot 而非 c.profile，避免与并发 ApplyConfig 竞态。
	axes := profileSnapshot.Axes
	c.mu.Unlock()

	// 发送 SH 使能所有轴伺服。
	if _, err := c.sendCommand(ctx, BuildSH()); err != nil {
		return c.connectCleanup(conn, err)
	}

	// 遍历每根启用轴，下发方向配置命令。
	for _, axisCfg := range axes {
		if !axisCfg.Enabled {
			continue
		}
		physical, err := PhysicalAxis(axisCfg.Name)
		if err != nil {
			return c.connectCleanup(conn, err)
		}
		// MT 电机方向：inverted=true 使用 -2，否则 2。
		if _, err := c.sendCommand(ctx, BuildMT(physical, axisCfg.Inverted)); err != nil {
			return c.connectCleanup(conn, err)
		}
		// CE 编码器方向：encoderInverted=true 使用 2，否则 0。
		// 注意：与参考实现不同，CE 由 EncoderInverted 独立配置，不与 Inverted 耦合。
		if _, err := c.sendCommand(ctx, BuildCE(physical, axisCfg.EncoderInverted)); err != nil {
			return c.connectCleanup(conn, err)
		}
	}

	c.mu.Lock()
	// 缓存方向配置签名，后续命令检测到签名一致则跳过 MT/CE 下发。
	c.directionSignature = c.directionConfigSignatureLocked()
	c.status.Connected = true
	c.status.EmergencyStopped = false
	c.status.LastError = ""
	c.mu.Unlock()
	return nil
}

// connectCleanup 在 Connect 流程中发生错误时统一清理资源。
//
// 关闭传入的 conn、清空内部 conn/reader、记录错误信息，
// 并重置方向签名以便下次 Connect 重新下发。
func (c *B140Controller) connectCleanup(conn net.Conn, err error) error {
	c.connMu.Lock()
	_ = conn.Close()
	if c.conn == conn {
		c.conn = nil
		c.reader = nil
	}
	c.connMu.Unlock()

	c.mu.Lock()
	c.directionSignature = ""
	c.status.LastError = err.Error()
	c.mu.Unlock()
	return err
}

// ============================================================================
// SubTask 3.4: Disconnect
// ============================================================================

// Disconnect 停止所有轴运动并关闭 TCP 连接。
//
// 流程：
//  1. 若已连接，发送 ST 停止所有轴运动（忽略响应错误，避免连接异常时阻塞断开）；
//  2. 关闭 conn，清空 reader；
//  3. 更新 status.Connected = false，所有轴 Moving 归零；
//  4. 重置方向签名，下次 Connect 时重新下发方向配置。
func (c *B140Controller) Disconnect(ctx context.Context) error {
	c.mu.Lock()
	connected := c.status.Connected
	// 锁内读取 profile.ID 快照，避免日志输出时与并发 ApplyConfig 竞态读 c.profile。
	profileID := c.profile.ID
	c.mu.Unlock()

	// 已连接时先尝试发送 ST，平滑停止所有轴运动。
	if connected {
		_, _ = c.sendCommand(ctx, BuildST(""))
	}

	c.connMu.Lock()
	var err error
	if c.conn != nil {
		err = c.conn.Close()
		c.conn = nil
		c.reader = nil
	}
	c.connMu.Unlock()

	c.mu.Lock()
	c.status.Connected = false
	c.directionSignature = ""
	if err != nil {
		c.status.LastError = err.Error()
	} else {
		// 正常断开后清空旧的控制器错误，避免 UI 残留过期的控制器错误告警。
		c.status.LastError = ""
	}
	// 清空所有轴的运动标志，避免残留状态误导上层。
	for i := range c.status.Axes {
		c.status.Axes[i].Moving = false
	}
	c.mu.Unlock()
	c.logInfo("b140: 控制器已断开", ports.F("id", profileID))
	return err
}

// ============================================================================
// SubTask 3.5: MoveTo（绝对定位）
// ============================================================================

// MoveTo 将指定轴移动到绝对工程位置。
//
// 流程：
//  1. 校验连接与急停状态，查找轴配置并映射物理轴；
//  2. 限位校验：若 MinLimit/MaxLimit 不为 nil 且 position 超出范围，返回错误；
//  3. 取轴配置 MaxSpeed（未配置则回退到默认值 10），转换为脉冲速度；
//  4. 工程位置 → 脉冲位置：EngineeringToPulse(cfg, position)；
//  5. 依次发送 SP<轴>=<速度> → PA<轴>=<脉冲> → BG<轴>。
//
// 整个流程在 c.mu 锁内执行，避免与并发 Status 请求竞争状态。
func (c *B140Controller) MoveTo(ctx context.Context, axis motion.AxisName, position float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	axisCfg, physical, err := c.prepareAxisCommandLocked(ctx, axis)
	if err != nil {
		return err
	}
	// 限位校验。
	if err := validateB140Target(axisCfg, position); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	pulses := motion.EngineeringToPulse(axisCfg, position)
	// 速度：使用轴配置 MaxSpeed（未配置则用默认值 10）。
	if err := c.applyAxisSpeedLocked(ctx, axisCfg, physical); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildPA(physical, pulses)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildBG(physical)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	// 缓存目标位置，便于 Status 上报。
	for i := range c.status.Axes {
		if c.status.Axes[i].Name == axis {
			c.status.Axes[i].TargetPosition = position
			break
		}
	}
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.6: MoveBy（相对定位）
// ============================================================================

// MoveBy 将指定轴相对当前位置移动 delta 工程单位。
//
// 流程：
//  1. 校验连接与急停状态，查找轴配置并映射物理轴；
//  2. 读取当前寄存器位置，转换为工程值，得到目标位置 current+delta；
//  3. 限位校验：目标位置不得超出 MinLimit/MaxLimit，且不能撞向已触发的限位；
//  4. 工程增量 → 脉冲增量：EngineeringToPulse(cfg, delta)；
//  5. 依次发送 SP<轴>=<速度> → PR<轴>=<Δ脉冲> → BG<轴>。
func (c *B140Controller) MoveBy(ctx context.Context, axis motion.AxisName, delta float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	axisCfg, physical, err := c.prepareAxisCommandLocked(ctx, axis)
	if err != nil {
		return err
	}
	// 读取当前位置以便限位校验。
	current, err := c.readAxisPositionLocked(ctx, axisCfg, physical)
	if err != nil {
		c.status.LastError = err.Error()
		return err
	}
	// 限位校验（含限位触发检测）。
	if err := c.validateB140RelativeMoveLocked(axis, delta, current+delta); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	deltaPulses := motion.EngineeringToPulse(axisCfg, delta)
	if deltaPulses == 0 {
		return nil
	}
	if err := c.applyAxisSpeedLocked(ctx, axisCfg, physical); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildPR(physical, deltaPulses)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildBG(physical)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	for i := range c.status.Axes {
		if c.status.Axes[i].Name == axis {
			c.status.Axes[i].TargetPosition = current + delta
			break
		}
	}
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.7: Jog（点动）
// ============================================================================

// Jog 以给定速度点动指定轴；velocity 符号决定方向。
//
// B140 无原生点动指令，本实现采用"小步进 + 高速度"近似：
//  1. 速度取 |velocity|，并裁剪到轴最大速度；velocity=0 时使用最大速度；
//  2. 步进量为 ±1 工程单位（velocity>0 取 +1，velocity<0 取 -1）；
//  3. 限位校验：目标位置不得超出 MinLimit/MaxLimit，且不能撞向已触发的限位；
//  4. 依次发送 SP<轴>=<速度> → PR<轴>=±1 脉冲 → BG<轴>。
//
// 上层通过高频调用 Jog 实现连续点动效果；每次调用移动 1 工程单位。
func (c *B140Controller) Jog(ctx context.Context, axis motion.AxisName, velocity float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	axisCfg, physical, err := c.prepareAxisCommandLocked(ctx, axis)
	if err != nil {
		return err
	}
	maxSpeed := valueOrFloat(axisCfg.MaxSpeed, 10)
	jogSpeed := math.Abs(velocity)
	if jogSpeed > maxSpeed {
		jogSpeed = maxSpeed
	}
	if jogSpeed == 0 {
		jogSpeed = maxSpeed
	}
	pulseSpeed := motion.EngineeringToPulse(axisCfg, jogSpeed)

	// 步进量 ±1 工程单位。
	step := 1.0
	if velocity < 0 {
		step = -1
	}
	current, err := c.readAxisPositionLocked(ctx, axisCfg, physical)
	if err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if err := c.validateB140RelativeMoveLocked(axis, step, current+step); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	stepPulses := motion.EngineeringToPulse(axisCfg, step)

	if _, err := c.sendCommand(ctx, BuildSP(physical, pulseSpeed)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildPR(physical, stepPulses)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildBG(physical)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.8: Home（回零）
// ============================================================================

// Home 触发指定轴执行回零序列。
//
// 流程：
//  1. 校验连接与急停状态，查找轴配置并映射物理轴；
//  2. 发送 HM<轴> 设置回零模式；
//  3. 发送 BG<轴> 启动回零运动。
//
// 回零具体行为（速度、方向、原点信号）由 B140 内部配置决定；
// 本驱动仅负责触发，不参与回零过程监控。
func (c *B140Controller) Home(ctx context.Context, axis motion.AxisName) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, physical, err := c.prepareAxisCommandLocked(ctx, axis)
	if err != nil {
		return err
	}
	if _, err := c.sendCommand(ctx, BuildHM(physical)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildBG(physical)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.9: Stop（平滑停止）
// ============================================================================

// Stop 平滑停止指定轴运动；axis 为空时停止所有轴。
//
// 与 EmergencyStop 的区别：
//   - Stop 按 SP/AC 配置的加速度平滑减速，保留位置参考；
//   - EmergencyStop 立即断开伺服输出，可能丢失位置参考。
func (c *B140Controller) Stop(ctx context.Context, axis motion.AxisName) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.checkConnectedLocked(); err != nil {
		return err
	}
	cmd := BuildST("")
	if axis != "" {
		physical, err := PhysicalAxis(axis)
		if err != nil {
			return err
		}
		if _, ok := c.axisConfigLocked(axis); !ok {
			// 错误码 B140_AXIS_INVALID：Stop 接收到未配置的轴名。
			return apperrors.New("B140_AXIS_INVALID", "未知运动轴 "+string(axis))
		}
		cmd = BuildST(physical)
	}
	if _, err := c.sendCommand(ctx, cmd); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	// 同步更新本地状态：被停止的轴 Moving=false。
	for i := range c.status.Axes {
		if axis == "" || c.status.Axes[i].Name == axis {
			c.status.Axes[i].Moving = false
		}
	}
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.10: EmergencyStop（急停）
// ============================================================================

// EmergencyStop 立即中止所有轴运动并禁用伺服输出。
//
// 发送 AB 命令后，所有轴 Moving=false，控制器进入急停状态；
// 必须调用 ResetEmergencyStop 才能恢复后续运动命令。
func (c *B140Controller) EmergencyStop(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.checkConnectedLocked(); err != nil {
		return err
	}
	if _, err := c.sendCommand(ctx, BuildAB()); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	c.status.EmergencyStopped = true
	// 急停后所有轴均停止运动。
	for i := range c.status.Axes {
		c.status.Axes[i].Moving = false
	}
	// 急停不清空 LastError，保留急停前的告警上下文便于排障。
	return nil
}

// ============================================================================
// SubTask 3.11: ResetEmergencyStop（解除急停）
// ============================================================================

// ResetEmergencyStop 解除急停状态，恢复伺服使能并重应用方向配置。
//
// 流程：
//  1. 发送 SH 重新使能伺服；
//  2. 重置方向签名 → ensureDirectionConfiguredLocked 重新下发 MT/CE；
//  3. 更新 status.EmergencyStopped = false。
//
// 急停后 B140 会清除 MT/CE 配置，因此必须重新下发，否则方向配置丢失。
func (c *B140Controller) ResetEmergencyStop(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.checkConnectedLocked(); err != nil {
		return err
	}
	if _, err := c.sendCommand(ctx, BuildSH()); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	// 重置方向签名，强制重新下发 MT/CE。
	c.directionSignature = ""
	if err := c.ensureDirectionConfiguredLocked(ctx); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	c.status.EmergencyStopped = false
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.12: DefinePosition（定义位置）
// ============================================================================

// DefinePosition 将指定轴的当前位置定义为给定工程值。
//
// 同时设置寄存器位置（DP）与编码器位置（DE）：
//   - 寄存器位置脉冲 = EngineeringToPulse(cfg, position)；
//   - 编码器计数 = EngineeringToEncoderCount(cfg, position)（基于 EncoderScale）。
//
// 用于：
//   - 回零后将原点设为 0；
//   - 机械装配后校准轴起始位置；
//   - 编码器与寄存器同步。
func (c *B140Controller) DefinePosition(ctx context.Context, axis motion.AxisName, position float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	axisCfg, physical, err := c.prepareAxisCommandLocked(ctx, axis)
	if err != nil {
		return err
	}
	pulses := motion.EngineeringToPulse(axisCfg, position)
	encoderCount := motion.EngineeringToEncoderCount(axisCfg, position)
	if _, err := c.sendCommand(ctx, BuildDP(physical, pulses)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	if _, err := c.sendCommand(ctx, BuildDE(physical, encoderCount)); err != nil {
		c.status.LastError = err.Error()
		return err
	}
	// 同步本地位置缓存。
	for i := range c.status.Axes {
		if c.status.Axes[i].Name == axis {
			c.status.Axes[i].Position = position
			c.status.Axes[i].TargetPosition = position
			break
		}
	}
	c.status.LastError = ""
	return nil
}

// ============================================================================
// SubTask 3.13: Status（读取状态）
// ============================================================================

// Status 读取控制器与各轴的实时状态。
//
// 流程：
//  1. 校验连接、应用方向配置（若签名变化）；
//  2. 发送 TD 读取所有轴寄存器位置 → 解析 4 个数字（A/B/C/D）；
//  3. 发送 TS 读取所有轴状态字节 → 解析每个轴的状态（bit7=运动中）；
//  4. 对每根启用轴：
//     - 发送 MG _LF<轴> 与 MG _LR<轴> 读限位；
//     - 若 PositionSource=encoder，发送 TP<轴> 读编码器位置并用 EncoderCountToEngineering 转换；
//     - 否则使用 PulseToEngineering 转换寄存器位置；
//  5. 填充 AxisStatus：Position / TargetPosition / Moving / Homed / PosLimit / NegLimit / PositionError；
//  6. Homed 判定：IsHomed(position, cfg) 且无限位触发；
//  7. 返回 ControllerStatus 深拷贝快照。
//
// 状态读取期间不持有 mu 锁（仅在收集快照与最后写回 status 时获取），避免长时间占用锁阻塞其他命令。
// 方向配置下发（MT/CE）在锁外执行，避免阻塞 EmergencyStop / Stop / MoveTo 等关键操作。
func (c *B140Controller) Status(ctx context.Context) (motion.ControllerStatus, error) {
	c.mu.Lock()
	if err := c.checkConnectedLocked(); err != nil {
		// 未连接是控制器的正常状态，不是状态读取失败：
		// 返回 Connected=false 的快照且不返回错误，供状态轮询正常上报「未连接」，
		// 避免上层把断开后的控制器当作异常并复用旧的 Connected=true 快照。
		status := c.copyStatusLocked()
		status.Connected = false
		for i := range status.Axes {
			status.Axes[i].Moving = false
		}
		c.mu.Unlock()
		return status, nil
	}
	// 收集轴配置与状态快照，避免长时间持锁。
	axisConfigs := make(map[motion.AxisName]motion.AxisConfig, len(c.status.Axes))
	for _, a := range c.status.Axes {
		if cfg, ok := c.axisConfigLocked(a.Name); ok {
			axisConfigs[a.Name] = cfg
		}
	}
	axesSnapshot := make([]motion.AxisStatus, len(c.status.Axes))
	copy(axesSnapshot, c.status.Axes)
	c.mu.Unlock()

	// 锁外应用方向配置（若签名变化）。
	// 不在锁内下发 MT/CE，避免阻塞 EmergencyStop 等关键操作最坏 40s。
	if err := c.ensureDirectionConfigured(ctx); err != nil {
		return c.statusError(err)
	}

	// 读取所有轴寄存器位置。
	tdPayload, err := c.sendCommand(ctx, BuildTD())
	if err != nil {
		return c.statusError(err)
	}
	registerPositions := ParseB140Numbers(tdPayload)

	// 读取所有轴状态字节。
	tsPayload, err := c.sendCommand(ctx, BuildTS())
	if err != nil {
		return c.statusError(err)
	}
	statusBytes := ParseB140Numbers(tsPayload)

	// 收集各轴实时状态。
	type axisResult struct {
		position float64
		moving   bool
		homed    bool
		posLimit bool
		negLimit bool
	}
	results := make(map[motion.AxisName]axisResult)

	for _, axisSnapshot := range axesSnapshot {
		axisCfg, ok := axisConfigs[axisSnapshot.Name]
		if !ok {
			continue
		}
		physical, err := PhysicalAxis(axisSnapshot.Name)
		if err != nil {
			continue
		}
		axisIndex := physicalAxisIndex(physical)

		// 默认使用寄存器位置；若配置 encoder 则用编码器位置覆盖。
		registerPulse := int64(0)
		if axisIndex >= 0 && axisIndex < len(registerPositions) {
			registerPulse = int64(math.Round(registerPositions[axisIndex]))
		}
		position := motion.PulseToEngineering(axisCfg, registerPulse)

		if axisCfg.PositionSource == motion.PositionSourceEncoder {
			payload, encErr := c.sendCommand(ctx, BuildTP(physical))
			if encErr == nil {
				encoderCount, parseErr := strconv.ParseFloat(strings.TrimSpace(payload), 64)
				if parseErr == nil {
					position = motion.EncoderCountToEngineering(axisCfg, int64(math.Round(encoderCount)))
				}
			}
		}

		// 读取正向 / 负向限位。
		forwardPayload, fwErr := c.sendCommand(ctx, BuildLimitForward(physical))
		if fwErr != nil {
			continue
		}
		reversePayload, rvErr := c.sendCommand(ctx, BuildLimitReverse(physical))
		if rvErr != nil {
			continue
		}

		// 状态字节 bit7=1 表示该轴正在运动。
		var statusByte float64
		if axisIndex >= 0 && axisIndex < len(statusBytes) {
			statusByte = statusBytes[axisIndex]
		}
		moving := int(statusByte)&0x80 != 0

		posLimit := ParseB140Limit(forwardPayload)
		negLimit := ParseB140Limit(reversePayload)
		// Homed 判定：位置在原点容差内，且无限位触发（避免限位附近误判）。
		homed := motion.IsHomed(position, axisCfg) && !posLimit && !negLimit

		results[axisSnapshot.Name] = axisResult{
			position: position,
			moving:   moving,
			homed:    homed,
			posLimit: posLimit,
			negLimit: negLimit,
		}
	}

	// 写回状态。
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.status.Axes {
		if r, ok := results[c.status.Axes[i].Name]; ok {
			c.status.Axes[i].Position = r.position
			c.status.Axes[i].Moving = r.moving
			c.status.Axes[i].Homed = r.homed
			c.status.Axes[i].PosLimit = r.posLimit
			c.status.Axes[i].NegLimit = r.negLimit
			c.status.Axes[i].PositionError = c.status.Axes[i].TargetPosition - r.position
		}
	}
	c.status.LastError = ""
	return c.copyStatusLocked(), nil
}

// ============================================================================
// SubTask 3.14: sendCommand（命令收发）
// ============================================================================

// sendCommand 向控制器发送命令并读取响应。
//
// 流程：
//  1. 在 connMu 锁内写入 "cmd\r"；
//  2. 启动 goroutine 按字节读取响应，直到遇到 ':'（成功）或 '?'（失败）终止符；
//  3. select 等待三种结果：ctx 取消、读取完成、超时；
//  4. 响应含 '?' 返回错误；响应含 ':' 返回去终止符后的 payload。
//
// 注意：本方法仅获取 connMu（内层锁），调用方无需持有 c.mu（外层锁）。
// 命令超时由 time.NewTimer(CommandTimeout) 保证，超时后重建 reader 避免协议失步。
func (c *B140Controller) sendCommand(ctx context.Context, cmd string) (string, error) {
	c.connMu.Lock()
	defer c.connMu.Unlock()

	if c.conn == nil || c.reader == nil {
		// 错误码 B140_NOT_CONNECTED：sendCommand 在未连接状态下被调用。
		return "", apperrors.New("B140_NOT_CONNECTED", "控制器未连接")
	}

	// 选取命令 deadline：min(CommandTimeout, ctx.Deadline())。
	deadline := time.Now().Add(CommandTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	// 通过 conn.SetDeadline 同时控制读写超时，作为 select 超时的兜底。
	if err := c.conn.SetDeadline(deadline); err != nil {
		return "", err
	}

	type result struct {
		payload string
		err     error
	}
	done := make(chan result, 1)

	conn := c.conn
	reader := c.reader
	go func() {
		// 写入命令 + 行终止符。
		if _, wErr := conn.Write([]byte(cmd + LineTerminator)); wErr != nil {
			done <- result{err: wErr}
			return
		}
		// 按字节读取，直到遇到 ':' 或 '?' 终止符。
		var payload strings.Builder
		for {
			b, rErr := reader.ReadByte()
			if rErr != nil {
				done <- result{err: rErr}
				return
			}
			switch b {
			case ResponseSuccess[0]: // ':'
				done <- result{payload: strings.TrimSpace(payload.String())}
				return
			case ResponseError[0]: // '?'
				payloadStr := strings.TrimSpace(payload.String())
				// 命令被控制器拒绝（语法错误/越限等），记录告警便于排障。
				c.logWarn("b140: 命令被拒绝", ports.F("cmd", cmd), ports.F("payload", payloadStr))
				// 错误码 B140_CMD_REJECTED：控制器返回 '?' 终止符；LevelWarn 表示可恢复的软拒绝。
				done <- result{err: apperrors.New("B140_CMD_REJECTED", "命令 "+cmd+" 被拒绝: "+payloadStr).WithLevel(apperrors.LevelWarn)}
				return
			default:
				payload.WriteByte(b)
			}
		}
	}()

	// 使用 time.NewTimer 避免 time.After 造成的计时器泄漏。
	timer := time.NewTimer(CommandTimeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		// ctx 取消时强制 ReadByte 立即失败，避免等待 CommandTimeout 超时才退出。
		// 必须在持 connMu 期间调用 SetDeadline，确保 c.conn 不会被并发重建。
		if c.conn != nil {
			_ = c.conn.SetDeadline(time.Now())
		}
		// 排空 done 通道，避免读 goroutine 泄漏。
		<-done
		return "", ctx.Err()
	case r := <-done:
		return r.payload, r.err
	case <-timer.C:
		// 等待读 goroutine 退出（conn.SetDeadline 已触发 ReadByte 返回错误）。
		// 必须排空 done 通道，否则旧 goroutine 持有旧 reader 引用继续读同一 TCP 字节流，
		// 与下次 sendCommand 重建的新 reader 形成并发读取，导致响应数据错乱、协议失步。
		<-done
		// 命令超时：重建 reader 丢弃缓冲区中可能残留的旧响应字节，
		// 避免后续命令因读到残留数据而误判响应终止符。
		if c.conn != nil {
			c.reader = bufio.NewReader(c.conn)
		}
		c.logWarn("b140: 命令超时", ports.F("cmd", cmd))
		// 错误码 B140_CMD_TIMEOUT：命令在 CommandTimeout 内未收到响应。
		return "", apperrors.New("B140_CMD_TIMEOUT", "命令超时 "+cmd)
	}
}

// ============================================================================
// 辅助方法
// ============================================================================

// GetProfile 返回控制器的配置档案。
//
// 返回 profile 的值拷贝；调用方修改不会影响控制器内部状态。
func (c *B140Controller) GetProfile() motion.MotionControllerProfile {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.profile
}

// ApplyConfig 应用新的配置档案。
//
// 流程：先 Disconnect 旧连接 → 更新 profile → 重新 Connect。
// 这样可以确保新配置（地址、端口、轴方向等）完全生效。
func (c *B140Controller) ApplyConfig(ctx context.Context, profile motion.MotionControllerProfile) error {
	// 先断开旧连接，避免新旧配置混杂。
	if err := c.Disconnect(ctx); err != nil {
		// 错误码 B140_DISCONNECT_FAIL：应用新配置前断开旧连接失败，包装底层错误。
		return apperrors.New("B140_DISCONNECT_FAIL", "应用配置前断开失败").Wrap(err)
	}
	c.mu.Lock()
	if profile.Port == 0 {
		profile.Port = DefaultPort
	}
	c.profile = profile
	c.rebuildStatusAxesLocked()
	c.directionSignature = ""
	c.mu.Unlock()
	// 重新建立连接并应用新配置。
	return c.Connect(ctx)
}

// prepareAxisCommandLocked 是 MoveTo/MoveBy/Jog/Home/DefinePosition 的共用前置步骤。
//
// 完成：
//  1. 校验已连接且未急停；
//  2. 应用方向配置（若签名变化）；
//  3. 查找轴配置；
//  4. 映射物理轴名。
//
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) prepareAxisCommandLocked(ctx context.Context, axis motion.AxisName) (motion.AxisConfig, string, error) {
	if err := c.checkReadyLocked(); err != nil {
		return motion.AxisConfig{}, "", err
	}
	if err := c.ensureDirectionConfiguredLocked(ctx); err != nil {
		c.status.LastError = err.Error()
		return motion.AxisConfig{}, "", err
	}
	axisCfg, ok := c.axisConfigLocked(axis)
	if !ok {
		// 错误码 B140_AXIS_INVALID：prepareAxisCommandLocked 收到未配置的轴名。
		return motion.AxisConfig{}, "", apperrors.New("B140_AXIS_INVALID", "未知运动轴 "+string(axis))
	}
	physical, err := PhysicalAxis(axis)
	if err != nil {
		return motion.AxisConfig{}, "", err
	}
	return axisCfg, physical, nil
}

// checkConnectedLocked 校验控制器已建立连接。
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) checkConnectedLocked() error {
	c.connMu.Lock()
	connOk := c.conn != nil && c.reader != nil
	c.connMu.Unlock()
	if !connOk || !c.status.Connected {
		// 错误码 B140_NOT_CONNECTED：checkConnectedLocked 在未连接状态下返回错误。
		return apperrors.New("B140_NOT_CONNECTED", "控制器未连接")
	}
	return nil
}

// checkReadyLocked 校验控制器已连接且未处于急停状态。
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) checkReadyLocked() error {
	if err := c.checkConnectedLocked(); err != nil {
		return err
	}
	if c.status.EmergencyStopped {
		// 错误码 B140_EMERGENCY_STOPPED：控制器处于急停状态，需调用 ResetEmergencyStop 恢复。
		return apperrors.New("B140_EMERGENCY_STOPPED", "控制器处于急停状态")
	}
	return nil
}

// ensureDirectionConfiguredLocked 在方向签名变化时重新下发 MT/CE 命令。
//
// 设计动机：B140 的 MT/CE 配置在断电或急停后会丢失；
// 通过签名比对避免每次命令都重复下发，同时在必要时自动恢复。
//
// 调用方须已持有 c.mu 锁。
//
// 注意：本方法在持锁状态下下发命令，仅适用于 prepareAxisCommandLocked / ResetEmergencyStop
// 等需要原子性的低频路径。Status 等高频路径应使用无锁版本 ensureDirectionConfigured，
// 避免阻塞 EmergencyStop 等关键操作。
func (c *B140Controller) ensureDirectionConfiguredLocked(ctx context.Context) error {
	signature := c.directionConfigSignatureLocked()
	if c.directionSignature == signature {
		return nil
	}
	for _, axisCfg := range c.profile.Axes {
		if !axisCfg.Enabled {
			continue
		}
		physical, err := PhysicalAxis(axisCfg.Name)
		if err != nil {
			return err
		}
		if _, err := c.sendCommand(ctx, BuildMT(physical, axisCfg.Inverted)); err != nil {
			return err
		}
		if _, err := c.sendCommand(ctx, BuildCE(physical, axisCfg.EncoderInverted)); err != nil {
			return err
		}
	}
	c.directionSignature = signature
	return nil
}

// ensureDirectionConfigured 在方向签名变化时重新下发 MT/CE 命令（不要求调用方持锁）。
//
// 与 ensureDirectionConfiguredLocked 的区别：
//   - 本方法在锁外下发命令，避免长时间占用 mu 锁阻塞 EmergencyStop / Stop / MoveTo
//     等关键操作（4 轴满载最坏 40s）；
//   - 流程：锁内取签名与轴配置快照 → 锁外下发命令 → 锁内回写签名。
//
// 竞态说明：锁外下发期间 ApplyConfig 可能改变 profile，导致基于旧签名下发一半。
// 下次 Status 会检测到新签名与回写的旧签名不同，重新下发，最终一致。
func (c *B140Controller) ensureDirectionConfigured(ctx context.Context) error {
	c.mu.Lock()
	signature := c.directionConfigSignatureLocked()
	if c.directionSignature == signature {
		c.mu.Unlock()
		return nil
	}
	// 锁内收集需要下发的轴配置快照
	axes := make([]motion.AxisConfig, 0, len(c.profile.Axes))
	for _, axisCfg := range c.profile.Axes {
		if axisCfg.Enabled {
			axes = append(axes, axisCfg)
		}
	}
	c.mu.Unlock()

	// 锁外下发命令（sendCommand 通过 connMu 保护，不依赖 c.mu）
	for _, axisCfg := range axes {
		physical, err := PhysicalAxis(axisCfg.Name)
		if err != nil {
			return err
		}
		if _, err := c.sendCommand(ctx, BuildMT(physical, axisCfg.Inverted)); err != nil {
			return err
		}
		if _, err := c.sendCommand(ctx, BuildCE(physical, axisCfg.EncoderInverted)); err != nil {
			return err
		}
	}

	// 锁内回写签名
	c.mu.Lock()
	c.directionSignature = signature
	c.mu.Unlock()
	return nil
}

// directionConfigSignatureLocked 计算方向配置签名。
//
// 签名由所有启用轴的 "轴名:Inverted,EncoderInverted" 拼接而成，
// 任一轴方向配置变化都会导致签名变化，触发 ensureDirectionConfiguredLocked 重新下发。
//
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) directionConfigSignatureLocked() string {
	parts := make([]string, 0, len(c.profile.Axes))
	for _, axisCfg := range c.profile.Axes {
		if axisCfg.Enabled {
			parts = append(parts, fmt.Sprintf("%s:%t,%t", axisCfg.Name, axisCfg.Inverted, axisCfg.EncoderInverted))
		}
	}
	return strings.Join(parts, "|")
}

// axisConfigLocked 在 profile.Axes 中查找指定轴配置。
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) axisConfigLocked(axis motion.AxisName) (motion.AxisConfig, bool) {
	for _, axisCfg := range c.profile.Axes {
		if axisCfg.Enabled && axisCfg.Name == axis {
			return axisCfg, true
		}
	}
	return motion.AxisConfig{}, false
}

// applyAxisSpeedLocked 下发轴速度命令。
//
// 速度优先取轴配置 MaxSpeed，未配置或非法时回退到默认值 10。
// 转换为脉冲速度后通过 SP 命令下发。
//
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) applyAxisSpeedLocked(ctx context.Context, axisCfg motion.AxisConfig, physical string) error {
	maxSpeed := valueOrFloat(axisCfg.MaxSpeed, 10)
	if maxSpeed <= 0 || math.IsNaN(maxSpeed) || math.IsInf(maxSpeed, 0) {
		maxSpeed = 10
	}
	pulseSpeed := motion.EngineeringToPulse(axisCfg, maxSpeed)
	if pulseSpeed <= 0 {
		pulseSpeed = 1
	}
	_, err := c.sendCommand(ctx, BuildSP(physical, pulseSpeed))
	return err
}

// readAxisPositionLocked 读取单轴当前位置（工程单位）。
//
// 根据 PositionSource 选择读取寄存器位置（TD）或编码器位置（TP）：
//   - register：发送 TD 一次拿到四轴位置，按 axisIndex 取本轴值；
//   - encoder：发送 TP<轴> 仅取本轴编码器位置。
//
// 读到的位置会同步到本地 status.Axes，便于限位校验时引用最新位置。
//
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) readAxisPositionLocked(ctx context.Context, axisCfg motion.AxisConfig, physical string) (float64, error) {
	axisIndex := physicalAxisIndex(physical)

	var position float64
	if axisCfg.PositionSource == motion.PositionSourceEncoder {
		payload, err := c.sendCommand(ctx, BuildTP(physical))
		if err != nil {
			return 0, err
		}
		encoderCount, err := strconv.ParseFloat(strings.TrimSpace(payload), 64)
		if err != nil {
			return 0, err
		}
		position = motion.EncoderCountToEngineering(axisCfg, int64(math.Round(encoderCount)))
	} else {
		payload, err := c.sendCommand(ctx, BuildTD())
		if err != nil {
			return 0, err
		}
		registerPositions := ParseB140Numbers(payload)
		if axisIndex >= 0 && axisIndex < len(registerPositions) {
			position = motion.PulseToEngineering(axisCfg, int64(math.Round(registerPositions[axisIndex])))
		}
	}

	// 同步到本地状态缓存。
	for i := range c.status.Axes {
		if c.status.Axes[i].Name == axisCfg.Name {
			c.status.Axes[i].Position = position
			return position, nil
		}
	}
	return 0, apperrors.New("B140_AXIS_INVALID", "未知运动轴 "+string(axisCfg.Name))
}

// validateB140RelativeMoveLocked 校验相对运动是否合法。
//
// 在 validateB140Target 基础上额外检查限位触发：
//   - delta > 0 且已触发正向限位 → 拒绝；
//   - delta < 0 且已触发负向限位 → 拒绝。
//
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) validateB140RelativeMoveLocked(axis motion.AxisName, delta float64, target float64) error {
	axisCfg, ok := c.axisConfigLocked(axis)
	if !ok {
		// 错误码 B140_AXIS_INVALID：相对运动校验时轴名未在 profile 中配置。
		return apperrors.New("B140_AXIS_INVALID", "未知运动轴 "+string(axis))
	}
	if err := validateB140Target(axisCfg, target); err != nil {
		return err
	}
	for _, axisStatus := range c.status.Axes {
		if axisStatus.Name != axis {
			continue
		}
		if delta > 0 && axisStatus.PosLimit {
			// 错误码 B140_POS_LIMIT_TRIGGERED：正向限位已触发，禁止继续正向运动。
			return apperrors.New("B140_POS_LIMIT_TRIGGERED", "轴 "+string(axis)+" 正向限位已触发")
		}
		if delta < 0 && axisStatus.NegLimit {
			// 错误码 B140_NEG_LIMIT_TRIGGERED：负向限位已触发，禁止继续负向运动。
			return apperrors.New("B140_NEG_LIMIT_TRIGGERED", "轴 "+string(axis)+" 负向限位已触发")
		}
		return nil
	}
	// 错误码 B140_AXIS_INVALID：状态快照中找不到该轴，profile 与 status 不同步。
	return apperrors.New("B140_AXIS_INVALID", "未知运动轴 "+string(axis))
}

// rebuildStatusAxesLocked 根据 profile.Axes 重建 status.Axes。
//
// 保留已有轴状态（Position/Moving 等），仅同步启用轴列表；
// 用于 ApplyConfig 后保持状态连续性。
//
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) rebuildStatusAxesLocked() {
	existing := make(map[motion.AxisName]motion.AxisStatus, len(c.status.Axes))
	for _, axisStatus := range c.status.Axes {
		existing[axisStatus.Name] = axisStatus
	}
	axes := make([]motion.AxisStatus, 0, len(c.profile.Axes))
	for _, axisCfg := range c.profile.Axes {
		if !axisCfg.Enabled {
			continue
		}
		axisStatus := existing[axisCfg.Name]
		axisStatus.Name = axisCfg.Name
		axes = append(axes, axisStatus)
	}
	c.status.Axes = axes
}

// statusError 记录错误、将控制器标记为未连接并返回当前状态快照。
// 用于 Status 流程中发生通信错误时返回部分状态。
//
// TCP 断连/命令超时等错误意味着当前连接已不可信：更新 Connected=false、
// 清空方向签名并关闭底层连接，满足「控制器掉线 → connected=false + lastError」要求。
func (c *B140Controller) statusError(err error) (motion.ControllerStatus, error) {
	c.mu.Lock()
	c.status.LastError = err.Error()
	c.status.Connected = false
	c.directionSignature = ""
	for i := range c.status.Axes {
		c.status.Axes[i].Moving = false
	}
	status := c.copyStatusLocked()
	c.mu.Unlock()

	c.connMu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
		c.reader = nil
	}
	c.connMu.Unlock()
	return status, err
}

// copyStatusLocked 返回 status 的深拷贝。
// 调用方须已持有 c.mu 锁。
func (c *B140Controller) copyStatusLocked() motion.ControllerStatus {
	status := c.status
	status.Axes = append([]motion.AxisStatus(nil), c.status.Axes...)
	return status
}

// ============================================================================
// 包级辅助函数
// ============================================================================

// validateB140Target 校验目标工程位置是否在轴限位范围内。
// MinLimit/MaxLimit 为 nil 时不校验对应方向。
func validateB140Target(axisCfg motion.AxisConfig, target float64) error {
	if math.IsNaN(target) || math.IsInf(target, 0) {
		// 错误码 B140_TARGET_INVALID：目标位置为 NaN/Inf，无法运动。
		return apperrors.New("B140_TARGET_INVALID", fmt.Sprintf("轴 %s 目标位置非法 %v", axisCfg.Name, target))
	}
	if axisCfg.MinLimit != nil && target < *axisCfg.MinLimit {
		// 错误码 B140_LIMIT_EXCEEDED：目标位置低于负向限位。
		return apperrors.New("B140_LIMIT_EXCEEDED", fmt.Sprintf("轴 %s 目标位置 %.4f 超出负向限位 %.4f", axisCfg.Name, target, *axisCfg.MinLimit))
	}
	if axisCfg.MaxLimit != nil && target > *axisCfg.MaxLimit {
		// 错误码 B140_LIMIT_EXCEEDED：目标位置超过正向限位。
		return apperrors.New("B140_LIMIT_EXCEEDED", fmt.Sprintf("轴 %s 目标位置 %.4f 超出正向限位 %.4f", axisCfg.Name, target, *axisCfg.MaxLimit))
	}
	return nil
}

// valueOrFloat 返回指针指向的值；指针为 nil 时返回 fallback。
// 用于 AxisConfig 中 *float64 字段的 nil 安全访问。
func valueOrFloat(p *float64, fallback float64) float64 {
	if p == nil {
		return fallback
	}
	return *p
}

// physicalAxisIndex 返回物理轴名在 "ABCD" 序列中的下标（A→0, B→1, C→2, D→3）。
//
// 用于 TD/TS 等多轴响应中按轴下标取值；未知物理轴返回 -1，调用方据此做边界保护。
func physicalAxisIndex(physical string) int {
	switch physical {
	case "A":
		return 0
	case "B":
		return 1
	case "C":
		return 2
	case "D":
		return 3
	default:
		return -1
	}
}
