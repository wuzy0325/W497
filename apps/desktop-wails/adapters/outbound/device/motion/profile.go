// Package motion 中的 profile.go 提供运动控制器类型别名与常量重导出。
//
// 所有核心类型定义已上移至 ports 包（ports/motion.go），
// 本文件通过类型别名和常量重导出保持向后兼容。
// b140 子包、driver_test.go 等外部引用无需修改。
// 新增代码应直接引用 ports 包的类型（ports.MotionControllerProfile 等）。
//
// String() 方法定义在 ports/motion.go 中，通过类型别名自动继承可用。
// ParseAxisKind / ParsePositionSource 定义在 ports/motion.go 中。
package motion

import "w497/desktop-wails/ports"

// ============================================================================
// 类型别名（兼容层）
// ============================================================================

type ControllerType = ports.ControllerType
type AxisName = ports.AxisName
type AxisKind = ports.AxisKind
type PositionSource = ports.PositionSource
type AxisConfig = ports.AxisConfig
type MotionControllerProfile = ports.MotionControllerProfile
type AxisStatus = ports.AxisStatus
type ControllerStatus = ports.ControllerStatus

// ControllerType 常量
const (
	ControllerTypeB140      = ports.ControllerTypeB140
	ControllerTypeSimulated = ports.ControllerTypeSimulated
)

// AxisName 常量
const (
	AxisX = ports.AxisX
	AxisY = ports.AxisY
	AxisZ = ports.AxisZ
	AxisU = ports.AxisU
)

// AxisKind 常量
const (
	AxisKindLinear = ports.AxisKindLinear
	AxisKindRotary = ports.AxisKindRotary
)

// PositionSource 常量
const (
	PositionSourceRegister = ports.PositionSourceRegister
	PositionSourceEncoder  = ports.PositionSourceEncoder
)
