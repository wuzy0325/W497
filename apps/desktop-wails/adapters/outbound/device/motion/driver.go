// Package motion 提供运动控制器驱动（B140 控制器适配入口）。
//
// 本 driver 作为六边形架构中"适配器"层的入口，实现 device.Driver 接口，
// 根据 opts["controllerType"] 创建对应型号的 MotionController 实例：
//   - "b140" / "B140-MC"      ：Galil DMC-B140-M 控制器（TCP ASCII 协议），
//     生产路径仅此一种型号；
//   - "simulated" / "SIMULATED-MC" 或空字符串：内存模拟控制器（仅用于开发与测试）；
//   - 其他未知值                 ：回退到模拟控制器，保持兼容不报错。
//
// 上层 BaseDevice 通过 Connect/Disconnect/ReadOnce/WriteOnce 操作本驱动；
// 本驱动将调用委托给底层 MotionController，并完成 ports.Reading/Command
// 与 ControllerStatus/MotionController 方法之间的字段映射。
//
// 循环导入规避：
//
//	b140 子包依赖 motion 包的类型（MotionController 接口、MotionControllerProfile 等），
//	因此 motion 包不能直接 import b140 包。本 driver 通过 ports.B140Factory 函数变量解耦：
//	由调用方（factory.go 或测试代码）在初始化阶段通过 ports.SetB140Factory 注入。
//	ports.B140Factory 为 nil 时，controllerType=b140 会回退到 SimulatedController。
//
// 设计原则：
//   - 设备抽象层屏蔽不同型号控制器差异，提供统一接口（用户规则 8）
//   - 双锁设计（mu sync.Mutex）保护 Connect/Disconnect 互斥，避免并发连接/断开冲突（用户规则 9）
//   - 命令参数解析兼容多种数值类型，便于上层灵活调用
package motion

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"w497/desktop-wails/ports"
	apperrors "w497/desktop-wails/shared/errors"
)

// B140Factory 工厂函数已上移至 ports/motion.go，本包通过 ports.B140Factory 直接访问。

// Config 运动控制器基础连接参数（兼容旧入口）。
//
// 字段说明：
//   - Host/Port：基础连接参数，由 ParseConfig 解析得到
//   - Options  ：完整协议参数（controllerType/host/port/id/name 等），
//     保留供扩展使用；New 优先使用单独的 opts 参数
type Config struct {
	Host    string            // 控制器 IP 地址
	Port    string            // 控制器 TCP 端口
	Options map[string]string // 完整协议参数，保留全部协议字段供扩展使用
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数（保留兼容性）。
//
// host 必填；port 缺省时使用 "502"。
// 本函数仅填充 Config.Host/Port；controllerType 等其他参数由 New 在内部从 opts 读取。
// 保留此函数以维持 factory.go 现有调用契约，Task 10 将统一改造为传递完整 opts。
func ParseConfig(opts map[string]string) (Config, error) {
	host, ok := opts["host"]
	if !ok || host == "" {
		return Config{}, apperrors.New("MOTION_MISSING_HOST", "缺少 host 参数")
	}
	port, ok := opts["port"]
	if !ok || port == "" {
		port = "502"
	}
	return Config{Host: host, Port: port}, nil
}

// Driver 运动控制器驱动（B140 控制器适配入口，兼容模拟控制器用于测试）。
//
// 字段说明：
//   - cfg            ：基础连接参数（Host/Port），由 ParseConfig 解析得到
//   - opts           ：完整协议参数（controllerType/host/port/id/name 等）
//   - controllerType ：控制器类型字符串，从 opts["controllerType"] 读取，默认空（视为 simulated）
//   - logger         ：日志记录器，可为 nil
//   - controller     ：底层 MotionController 实例（B140/Simulated），由 createController 创建
//   - mu             ：保护 Connect/Disconnect 互斥，避免并发连接/断开冲突
type Driver struct {
	cfg            Config
	opts           map[string]string
	controllerType string
	logger         ports.ILogger
	controller     MotionController

	mu sync.Mutex
}

// New 构造运动控制器驱动。
//
// 入参：
//   - cfg    ：基础连接参数（Host/Port）
//   - opts   ：完整协议参数；其中 controllerType 决定底层控制器实现；为 nil 时回退到 cfg.Options
//   - logger ：日志记录器；可为 nil
//
// 返回：未连接状态的 Driver 指针；调用方需进一步调用 Connect 建立连接。
//
// controllerType 取值：
//   - "b140" / "B140-MC"      ：创建 B140Controller（需先注入 B140Factory；未注入时回退到 SimulatedController）
//   - "simulated" / "SIMULATED-MC" 或空字符串：创建 SimulatedController（仅用于开发与测试）
//   - 其他未知值                 ：回退到 SimulatedController，保持兼容不报错
func New(cfg Config, opts map[string]string, logger ports.ILogger) *Driver {
	// opts 优先；为 nil 时回退到 cfg.Options，保证两路径都可携带协议参数。
	effective := opts
	if effective == nil {
		effective = cfg.Options
	}
	ct := ""
	if effective != nil {
		ct = effective["controllerType"]
	}
	d := &Driver{
		cfg:            cfg,
		opts:           effective,
		controllerType: ct,
		logger:         logger,
	}
	d.controller = d.createController()
	return d
}

// createController 根据 controllerType 创建对应的 MotionController 实例。
//
// 路由规则：
//   - "b140" / "B140-MC"：调用 B140Factory 创建；未注册时回退到 SimulatedController
//   - 其他（含 "simulated"、"SIMULATED-MC"、空字符串、"mock"）：回退到 SimulatedController
//
// W497 项目仅使用 B140 一种型号；SimulatedController 仅用于单元测试。
// 未知 controllerType 回退到模拟控制器而非报错，保持调用方兼容性（如设备发现阶段尚未确定型号时）。
func (d *Driver) createController() MotionController {
	profile := d.buildProfile()
	if d.controllerType == "b140" || d.controllerType == "B140-MC" {
		if ports.B140Factory != nil {
			return ports.B140Factory(profile)
		}
		// B140Factory 未注册 → 记录告警并回退到模拟控制器。
		// 与 application.MotionManager.Connect 返回 MOTION_FACTORY_NOT_REGISTERED 的行为不同：
		// 驱动层保持防御性回退，避免调用方处理 nil；但通过告警让问题可见，
		// 避免生产环境 Factory 注入失败时静默降级为模拟器引发撞机风险。
		if d.logger != nil {
			d.logger.Warn("motion: B140Factory 未注册，回退到模拟控制器",
				ports.F("controllerType", d.controllerType),
			)
		}
		return NewSimulatedController(profile)
	}
	// 空字符串、"simulated"、"SIMULATED-MC"、"mock" 或未知类型 → 回退到模拟控制器
	return NewSimulatedController(profile)
}

// buildProfile 从 cfg/opts 构造 MotionControllerProfile。
//
// 用于初始化底层控制器的配置档案：
//   - ID/Name/Address/Port 来自 opts（优先）或 cfg
//   - Type 根据 controllerType 设置
//   - Axes 默认启用 X 轴（旋转轴），完整轴配置可由 ApplyConfig 后续注入
//
// 简化处理：opts 中的 axes JSON 字段暂不解析，使用默认轴配置；
// 实际生产可由 ProfileStore 加载完整 Profile 后通过 ApplyConfig 注入。
func (d *Driver) buildProfile() MotionControllerProfile {
	profile := MotionControllerProfile{
		Address: d.cfg.Host,
	}
	if d.opts != nil {
		if v := d.opts["id"]; v != "" {
			profile.ID = v
		}
		if v := d.opts["name"]; v != "" {
			profile.Name = v
		}
		if v := d.opts["host"]; v != "" {
			profile.Address = v
		}
		if v := d.opts["port"]; v != "" {
			if p, err := strconv.Atoi(v); err == nil {
				profile.Port = p
			}
		}
	}
	if profile.Port == 0 && d.cfg.Port != "" {
		if p, err := strconv.Atoi(d.cfg.Port); err == nil {
			profile.Port = p
		}
	}
	// 控制器型号
	switch d.controllerType {
	case "b140", "B140-MC":
		profile.Type = ControllerTypeB140
	default:
		profile.Type = ControllerTypeSimulated
	}
	// 默认轴配置：启用 X 轴（旋转轴），便于测试与上层调用
	profile.Axes = []AxisConfig{
		{Name: AxisX, Enabled: true, Kind: AxisKindRotary},
	}
	return profile
}

// Controller 返回底层 MotionController 实例。
//
// 导出方法用于：
//   - 上层应用通过 Driver 访问底层控制器的 GetProfile/ApplyConfig 等方法
//   - 外部测试包（package motion_test）验证 controllerType 分发是否创建了正确类型的控制器
//
// 返回 MotionController 接口类型，避免暴露底层具体实现；
// 调用方如需类型断言（如 *b140.B140Controller），需自行导入 b140 子包。
func (d *Driver) Controller() MotionController {
	return d.controller
}

// Connect 建立与运动控制器的连接。
//
// 委托给底层 controller.Connect(ctx)；通过 mu 锁保证 Connect/Disconnect 互斥。
// 实现幂等性由底层 controller 保证（B140/Simulated 均已实现）。
// 失败时记录 Warn 日志，便于排查连接异常（如 TCP 握手失败、超时等）。
func (d *Driver) Connect(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.controller == nil {
		return apperrors.New("MOTION_CTRL_NOT_INITIALIZED", "控制器未初始化")
	}
	if err := d.controller.Connect(ctx); err != nil {
		d.logWarn("motion: 设备连接失败", ports.F("err", err.Error()))
		return err
	}
	return nil
}

// Disconnect 断开与运动控制器的连接。
//
// 委托给底层 controller.Disconnect(context.Background())；
// 通过 mu 锁保证 Connect/Disconnect 互斥。
// 失败时记录 Warn 日志，便于排查断开异常（如 socket 关闭失败等）。
func (d *Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.controller == nil {
		return nil
	}
	if err := d.controller.Disconnect(context.Background()); err != nil {
		d.logWarn("motion: 设备断开失败", ports.F("err", err.Error()))
		return err
	}
	return nil
}

// logWarn 安全记录 Warn 级别日志（logger 为 nil 时静默跳过）。
//
// Driver.logger 可能在以下场景为 nil：
//   - 单元测试中直接构造 Driver 未注入 logger；
//   - 调用方不需要日志输出。
//
// 通过本辅助方法统一规避 nil 检查，避免在每个错误分支重复写
// `if d.logger != nil { d.logger.Warn(...) }`，提升可读性。
func (d *Driver) logWarn(msg string, fields ...ports.LogField) {
	if d.logger != nil {
		d.logger.Warn(msg, fields...)
	}
}

// ReadOnce 读取一帧控制器状态并映射为 ports.Reading。
//
// 流程：
//  1. 调用 controller.Status(ctx) 获取 ControllerStatus
//  2. 选择第一根启用轴作为主轴，填充 angle/target/moving/homed/posLimit/negLimit 字段
//  3. 若有多根启用轴，额外添加 axis0_angle/axis1_angle/... 字段
//  4. 设置 Timestamp=time.Now()，DeviceID=opts["id"]（如有）
//  5. 错误时填充 error=1 并返回错误
//
// 失败时记录 Warn 日志，便于排查状态轮询异常（如控制器掉线、协议解析错误等）。
func (d *Driver) ReadOnce(ctx context.Context) (ports.Reading, error) {
	if d.controller == nil {
		err := apperrors.New("MOTION_CTRL_NOT_INITIALIZED", "控制器未初始化")
		d.logWarn("motion: ReadOnce 失败", ports.F("err", err.Error()))
		return ports.Reading{
			Timestamp: time.Now(),
			Fields:    map[string]float64{"error": 1},
		}, err
	}
	status, err := d.controller.Status(ctx)
	if err != nil {
		d.logWarn("motion: ReadOnce 失败", ports.F("err", err.Error()))
		return ports.Reading{
			Timestamp: time.Now(),
			Fields:    map[string]float64{"error": 1},
		}, err
	}
	fields := make(map[string]float64, 8)
	// 选择第一根启用轴作为主轴，填充常用字段。
	// ControllerStatus.Axes 仅包含 Enabled=true 的轴（由底层实现保证）。
	if len(status.Axes) > 0 {
		primary := status.Axes[0]
		fields["angle"] = primary.Position
		fields["target"] = primary.TargetPosition
		fields["moving"] = boolToFloat(primary.Moving)
		fields["homed"] = boolToFloat(primary.Homed)
		fields["posLimit"] = boolToFloat(primary.PosLimit)
		fields["negLimit"] = boolToFloat(primary.NegLimit)
	}
	// 多根启用轴时额外添加 axis0_angle / axis1_angle / ... 字段，便于上层完整观测。
	if len(status.Axes) > 1 {
		for i, ax := range status.Axes {
			fields[fmt.Sprintf("axis%d_angle", i)] = ax.Position
		}
	}
	reading := ports.Reading{
		Timestamp: time.Now(),
		Fields:    fields,
	}
	if d.opts != nil {
		reading.DeviceID = d.opts["id"]
	}
	return reading, nil
}

// WriteOnce 下发写命令到运动控制器。
//
// 根据 cmd.Name 路由到底层 controller 对应方法：
//   - "move_to"         ：MoveTo(axis, position)
//   - "move_by"          ：MoveBy(axis, delta)
//   - "jog"              ：Jog(axis, velocity)
//   - "home"             ：Home(axis)
//   - "stop"             ：Stop(axis)（axis 可为空，表示停止所有轴）
//   - "estop"            ：EmergencyStop
//   - "reset_estop"      ：ResetEmergencyStop
//   - "define_position"  ：DefinePosition(axis, position)
//
// axis 参数编码（因 ports.Command.Params 为 map[string]float64，无法存字符串）：
//   - 1=X, 2=Y, 3=Z, 4=U
//   - 0 或缺省=第一根启用轴（stop 命令中为空字符串，表示所有轴）
//
// position/delta/velocity 参数为 float64，直接从 cmd.Params 读取。
// 未知命令返回 apperrors.New("MOTION_UNKNOWN_CMD", ...) 并记录 Warn 日志，
// 便于排查上层调用方与驱动之间的命令名约定不一致问题。
func (d *Driver) WriteOnce(ctx context.Context, cmd ports.Command) error {
	if d.controller == nil {
		return apperrors.New("MOTION_CTRL_NOT_INITIALIZED", "控制器未初始化")
	}
	switch cmd.Name {
	case "move_to":
		axis := d.resolveAxis(cmd.Params["axis"])
		position := cmd.Params["position"]
		return d.controller.MoveTo(ctx, axis, position)
	case "move_by":
		axis := d.resolveAxis(cmd.Params["axis"])
		delta := cmd.Params["delta"]
		return d.controller.MoveBy(ctx, axis, delta)
	case "jog":
		axis := d.resolveAxis(cmd.Params["axis"])
		velocity := cmd.Params["velocity"]
		return d.controller.Jog(ctx, axis, velocity)
	case "home":
		axis := d.resolveAxis(cmd.Params["axis"])
		return d.controller.Home(ctx, axis)
	case "stop":
		axis := d.resolveAxisOptional(cmd.Params["axis"])
		return d.controller.Stop(ctx, axis)
	case "estop":
		return d.controller.EmergencyStop(ctx)
	case "reset_estop":
		return d.controller.ResetEmergencyStop(ctx)
	case "define_position":
		axis := d.resolveAxis(cmd.Params["axis"])
		position := cmd.Params["position"]
		return d.controller.DefinePosition(ctx, axis, position)
	default:
		// 未知命令：通常是上层调用方与驱动的命令名约定不一致，
		// 记录 Warn 日志便于在测试或生产环境快速定位问题。
		d.logWarn("motion: 未知命令", ports.F("cmd", cmd.Name))
		return apperrors.New("MOTION_UNKNOWN_CMD", "未知的写命令 "+cmd.Name)
	}
}

// resolveAxis 将命令参数中的 axis 数值映射为 AxisName。
//
// 编码约定：1=X, 2=Y, 3=Z, 4=U；0 或缺省=第一根启用轴。
// 用于 move_to/move_by/jog/home/define_position 等需要明确目标轴的命令。
func (d *Driver) resolveAxis(v float64) AxisName {
	switch int(v) {
	case 1:
		return AxisX
	case 2:
		return AxisY
	case 3:
		return AxisZ
	case 4:
		return AxisU
	default:
		return d.firstEnabledAxis()
	}
}

// resolveAxisOptional 与 resolveAxis 类似，但 0/缺省返回空字符串（表示"所有轴"）。
//
// 用于 stop 命令：axis 为空时停止所有轴（与 MotionController.Stop 语义对齐）。
func (d *Driver) resolveAxisOptional(v float64) AxisName {
	switch int(v) {
	case 1:
		return AxisX
	case 2:
		return AxisY
	case 3:
		return AxisZ
	case 4:
		return AxisU
	default:
		return "" // 空字符串表示"所有轴"
	}
}

// firstEnabledAxis 返回 profile 中第一根启用轴的名称。
//
// 若无启用轴，回退到 AxisX（避免调用方处理空值导致后续命令失败）。
func (d *Driver) firstEnabledAxis() AxisName {
	if d.controller != nil {
		profile := d.controller.GetProfile()
		for _, ax := range profile.Axes {
			if ax.Enabled {
				return ax.Name
			}
		}
	}
	return AxisX
}

// boolToFloat 将 bool 映射为 float64（true→1, false→0）。
//
// 用于 ports.Reading.Fields 中的布尔状态字段（moving/homed/posLimit/negLimit）。
func boolToFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
