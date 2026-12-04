// Package ports 中的 motion.go 定义运动控制器的端口接口与共享类型。
//
// 这些类型是六边形架构中"端口"层的抽象：
//   - 上层应用（application/motion）通过 MotionController 接口操作运动控制器，
//     不依赖具体硬件实现；
//   - 下层适配器（b140、SimulatedController）实现此接口；
//   - 通过接口隔离，使得硬件替换、单元测试与多型号支持成为可能。
//
// 上移原因：application/motion/usecase.go 直接 import adapters/outbound/device/motion
// 违反了 Architecture-v1.md §1.3「application 禁止 import adapters」。
// 将这些类型和接口上移到 ports 层后，application 只需 import ports 即可。
//
// 兼容性：adapters/outbound/device/motion/ 包通过类型别名和常量重导出
// 保持向后兼容，b140 子包与测试代码无需修改。
package ports

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// ============================================================================
// 控制器类型、轴名、轴类型、位置来源枚举
// ============================================================================

// ControllerType 运动控制器型号枚举。
//
// W497 项目运动控制仅使用 B140 一种型号；SimulatedController 仅用于单元测试。
type ControllerType string

const (
	// ControllerTypeB140 B140 型运动控制器（Galil DMC-B140-M）。
	ControllerTypeB140 ControllerType = "B140-MC"
	// ControllerTypeSimulated 模拟控制器（仅用于单元测试，不暴露给前端 UI）。
	ControllerTypeSimulated ControllerType = "SIMULATED-MC"
)

// AxisName 轴名称枚举（X/Y/Z/U 四轴）。
type AxisName string

const (
	AxisX AxisName = "X" // X 轴
	AxisY AxisName = "Y" // Y 轴
	AxisZ AxisName = "Z" // Z 轴
	AxisU AxisName = "U" // U 轴（通常为旋转轴）
)

// AxisKind 轴类型枚举（直线轴 / 旋转轴）。
type AxisKind string

const (
	AxisKindLinear AxisKind = "LINEAR" // 直线轴
	AxisKindRotary AxisKind = "ROTARY" // 旋转轴
)

// PositionSource 位置来源枚举。
//
// 表示读取轴位置时使用寄存器值还是编码器值。
type PositionSource string

const (
	PositionSourceRegister PositionSource = "register" // 使用寄存器位置（脉冲累计）
	PositionSourceEncoder  PositionSource = "encoder"  // 使用编码器位置（实际反馈）
)

// ============================================================================
// AxisConfig 轴配置
// ============================================================================

// AxisConfig 单个轴的配置。
//
// 数值类参数使用指针类型，以支持 omitempty 语义：
// 当未配置时不出现在 JSON / YAML 中，便于与前端默认值合并。
type AxisConfig struct {
	Name            AxisName       `json:"name" yaml:"name"`                                      // 轴名称（X/Y/Z/U）
	Enabled         bool           `json:"enabled" yaml:"enabled"`                                // 是否启用该轴
	Kind            AxisKind       `json:"kind" yaml:"kind"`                                      // 轴类型（直线 / 旋转）
	StepsPerRev     *int           `json:"stepsPerRev,omitempty" yaml:"steps_per_rev,omitempty"`  // 每转脉冲数
	MicroSteps      *int           `json:"microSteps,omitempty" yaml:"micro_steps,omitempty"`     // 细分数
	Lead            *float64       `json:"lead,omitempty" yaml:"lead,omitempty"`                  // 丝杠螺距（mm），旋转轴可省略
	GearRatio       *float64       `json:"gearRatio,omitempty" yaml:"gear_ratio,omitempty"`       // 减速比（电机端 : 负载端）
	MaxSpeed        *float64       `json:"maxSpeed,omitempty" yaml:"max_speed,omitempty"`         // 最大速度
	MinLimit        *float64       `json:"minLimit,omitempty" yaml:"min_limit,omitempty"`         // 负向行程限位
	MaxLimit        *float64       `json:"maxLimit,omitempty" yaml:"max_limit,omitempty"`         // 正向行程限位
	Inverted        bool           `json:"inverted" yaml:"inverted"`                              // 电机方向是否反转
	EncoderInverted bool           `json:"encoderInverted" yaml:"encoder_inverted"`               // 编码器方向是否反转
	PositionSource  PositionSource `json:"positionSource" yaml:"position_source"`                 // 位置来源（寄存器 / 编码器）
	EncoderScale    *float64       `json:"encoderScale,omitempty" yaml:"encoder_scale,omitempty"` // 编码器刻度（每脉冲对应的物理量）
}

// ============================================================================
// MotionControllerProfile / AxisStatus / ControllerStatus
// ============================================================================

// MotionControllerProfile 运动控制器配置档案。
//
// 一个 Profile 描述一台运动控制器的连接参数与各轴配置，
// 可持久化到配置文件（YAML），也可通过 JSON 下发给前端。
type MotionControllerProfile struct {
	ID          string         `json:"id" yaml:"id"`                    // 控制器唯一标识
	Name        string         `json:"name" yaml:"name"`                // 控制器显示名称
	Type        ControllerType `json:"type" yaml:"type"`                // 控制器型号
	Address     string         `json:"address" yaml:"address"`          // 控制器 IP 地址或主机名
	Port        int            `json:"port" yaml:"port"`                // 控制器 TCP 端口
	AutoConnect bool           `json:"autoConnect" yaml:"auto_connect"` // 是否在系统启动时自动连接
	Axes        []AxisConfig   `json:"axes" yaml:"axes"`                // 各轴配置列表
}

// AxisStatus 单个轴的实时状态。
type AxisStatus struct {
	Name           AxisName `json:"name" yaml:"name"`                      // 轴名称
	Position       float64  `json:"position" yaml:"position"`              // 当前位置（直线轴为 mm，旋转轴为 °）
	TargetPosition float64  `json:"targetPosition" yaml:"target_position"` // 目标位置
	Moving         bool     `json:"moving" yaml:"moving"`                  // 是否正在运动
	Homed          bool     `json:"homed" yaml:"homed"`                    // 是否已回原点
	PosLimit       bool     `json:"posLimit" yaml:"pos_limit"`             // 是否触发正向限位
	NegLimit       bool     `json:"negLimit" yaml:"neg_limit"`             // 是否触发负向限位
	PositionError  float64  `json:"positionError" yaml:"position_error"`   // 位置误差（目标位置 - 实际位置）
}

// ControllerStatus 控制器实时状态。
type ControllerStatus struct {
	ID               string         `json:"id" yaml:"id"`                                    // 控制器唯一标识
	Name             string         `json:"name" yaml:"name"`                                // 控制器显示名称
	Type             ControllerType `json:"type" yaml:"type"`                                // 控制器型号
	Connected        bool           `json:"connected" yaml:"connected"`                      // 是否已连接
	EmergencyStopped bool           `json:"emergencyStopped" yaml:"emergency_stopped"`       // 是否处于急停状态
	Axes             []AxisStatus   `json:"axes" yaml:"axes"`                                // 各轴实时状态列表
	LastError        string         `json:"lastError,omitempty" yaml:"last_error,omitempty"` // 最近一次错误描述
}

// ============================================================================
// AxisKind / PositionSource 的 String() 与 Parse() 方法
// ============================================================================

// String 返回 AxisKind 的字符串表示（实现 fmt.Stringer 接口）。
func (k AxisKind) String() string {
	return string(k)
}

// ParseAxisKind 将字符串解析为 AxisKind。
//
// 不区分大小写；无法识别时返回错误。
func ParseAxisKind(s string) (AxisKind, error) {
	switch strings.ToUpper(s) {
	case string(AxisKindLinear):
		return AxisKindLinear, nil
	case string(AxisKindRotary):
		return AxisKindRotary, nil
	default:
		return "", fmt.Errorf("motion: 无法识别的 AxisKind 值 %q（预期 LINEAR 或 ROTARY）", s)
	}
}

// String 返回 PositionSource 的字符串表示（实现 fmt.Stringer 接口）。
func (p PositionSource) String() string {
	return string(p)
}

// ParsePositionSource 将字符串解析为 PositionSource。
//
// 不区分大小写；无法识别时返回错误。
func ParsePositionSource(s string) (PositionSource, error) {
	switch strings.ToLower(s) {
	case string(PositionSourceRegister):
		return PositionSourceRegister, nil
	case string(PositionSourceEncoder):
		return PositionSourceEncoder, nil
	default:
		return "", fmt.Errorf("motion: 无法识别的 PositionSource 值 %q（预期 register 或 encoder）", s)
	}
}

// ============================================================================
// MotionController 端口接口
// ============================================================================

// MotionController 运动控制器端口接口。
//
// 所有控制器实现（B140、Simulated）都必须实现此接口。
// 上层应用通过此接口操作运动控制器，与具体硬件解耦。
//
// 所有方法均接收 context.Context，以便上层控制超时与取消；
// 所有方法实现应为并发安全：同一控制器的不同方法可能从不同 goroutine 被调用，
// 因此每个控制器实例内部状态应通过互斥锁（sync.Mutex）保护。
type MotionController interface {
	// Connect 建立 TCP 连接并完成控制器初始化（使能伺服、应用方向配置）。
	Connect(ctx context.Context) error
	// Disconnect 停止所有轴运动并关闭 TCP 连接。
	Disconnect(ctx context.Context) error
	// Status 读取控制器与各轴的实时状态。
	Status(ctx context.Context) (ControllerStatus, error)
	// MoveTo 绝对定位：将指定轴移动到目标位置（工程单位）。
	MoveTo(ctx context.Context, axis AxisName, position float64) error
	// MoveBy 相对定位：将指定轴增量移动 delta（工程单位）。
	MoveBy(ctx context.Context, axis AxisName, delta float64) error
	// Jog 点动：以指定速度移动轴（速度符号决定方向）。
	Jog(ctx context.Context, axis AxisName, velocity float64) error
	// Home 回零：执行控制器的回零序列。
	Home(ctx context.Context, axis AxisName) error
	// Stop 停止指定轴运动；axis 为空时停止所有轴。
	Stop(ctx context.Context, axis AxisName) error
	// EmergencyStop 急停：立即中止所有轴运动并禁用伺服。
	EmergencyStop(ctx context.Context) error
	// ResetEmergencyStop 解除急停：恢复伺服使能并重应用方向配置。
	ResetEmergencyStop(ctx context.Context) error
	// DefinePosition 定义当前位置为指定值（设置原点偏移）。
	DefinePosition(ctx context.Context, axis AxisName, position float64) error
	// GetProfile 返回控制器的配置档案。
	GetProfile() MotionControllerProfile
	// ApplyConfig 应用新的配置档案；通常需要先 Disconnect 再 Connect。
	ApplyConfig(ctx context.Context, profile MotionControllerProfile) error
}

// ============================================================================
// B140Factory — 工厂函数变量（依赖注入解耦）
// ============================================================================

// B140Factory 创建 B140 控制器的工厂函数变量。
//
// 设计动机：motion 适配器包不能直接 import b140 子包（会形成循环导入：
// motion → b140 → motion），因此通过函数变量解耦。调用方在初始化阶段注入：
//
//	ports.SetB140Factory(func(p ports.MotionControllerProfile) ports.MotionController {
//	    return b140.NewB140Controller(p, logger)
//	})
//
// 为 nil 时，controllerType=b140 会回退到 SimulatedController，保持兼容不报错。
var B140Factory func(profile MotionControllerProfile) MotionController

// b140FactoryOnce 保证 B140Factory 仅被注入一次，避免并发赋值竞态。
var b140FactoryOnce sync.Once

// SetB140Factory 线程安全地注入 B140 工厂函数。
//
// 使用 sync.Once 保证多次调用安全（仅第一次生效），后续调用静默忽略。
func SetB140Factory(fn func(profile MotionControllerProfile) MotionController) {
	b140FactoryOnce.Do(func() {
		B140Factory = fn
	})
}

// ============================================================================
// ProfileStore 端口接口（持久化 Profile 到 YAML 文件）
// ============================================================================

// ProfileStore 运动控制器 Profile 的持久化存储端口接口。
//
// 适配器层（adapters/outbound/device/motion.ProfileStore）实现此接口，
// 将 Profile 持久化到 YAML 文件。应用层通过此接口操作 Profile 存储，
// 与具体存储方式（文件路径、序列化格式）解耦。
type ProfileStore interface {
	// Load 从持久化介质加载 Profile 列表到内存。
	Load() error
	// List 返回所有 Profile，按 ID 升序排序（返回切片副本）。
	List() []MotionControllerProfile
	// Get 按 ID 查找 Profile；找到返回 (profile, true)，未找到返回 (零值, false)。
	Get(id string) (MotionControllerProfile, bool)
	// Upsert 插入或更新 Profile，并自动持久化。
	Upsert(profile MotionControllerProfile) error
	// Delete 按 ID 删除 Profile，并自动持久化；id 不存在时返回错误。
	Delete(id string) error
	// Path 返回持久化存储的文件路径（用于日志、调试、外部配置管理）。
	Path() string
}

// ============================================================================
// NewSimulated — 模拟控制器工厂函数变量（依赖注入解耦）
// ============================================================================

// NewSimulated 创建模拟控制器的工厂函数变量。
//
// 设计动机：与 B140Factory 相同，application 层通过工厂变量创建模拟控制器，
// 不直接 import adapters 层的 NewSimulatedController 构造函数。
// 适配器初始化阶段注入（如 factory.go 的 NewFactory）：
//
//	ports.SetNewSimulated(func(p ports.MotionControllerProfile) ports.MotionController {
//	    return motion.NewSimulatedController(p)
//	})
//
// 为 nil 时，application 层创建 SimulatedController 会返回工厂未注册错误。
var NewSimulated func(profile MotionControllerProfile) MotionController

// newSimulatedOnce 保证 NewSimulated 仅被注入一次，避免并发赋值竞态。
var newSimulatedOnce sync.Once

// SetNewSimulated 线程安全地注入 NewSimulated 工厂函数。
//
// 使用 sync.Once 保证多次调用安全（仅第一次生效），后续调用静默忽略。
// 这与 SetB140Factory 保持一致的注入模式，避免并发竞态。
func SetNewSimulated(fn func(profile MotionControllerProfile) MotionController) {
	newSimulatedOnce.Do(func() {
		NewSimulated = fn
	})
}
