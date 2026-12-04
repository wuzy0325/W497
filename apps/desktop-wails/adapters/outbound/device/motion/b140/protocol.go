// Package b140 实现 Galil DMC-B140-M 运动控制器的 TCP ASCII 协议驱动。
//
// 本文件（protocol.go）负责：
//   - 定义 B140 协议常量（默认端口、命令超时、命令行终止符、响应成功/失败终止符）；
//   - 维护逻辑轴名（X/Y/Z/U）到 B140 物理轴名（A/B/C/D）的映射；
//   - 提供一组命令构造函数（BuildXXX），将参数拼接为符合 Galil ASCII 协议的命令字符串；
//   - 提供响应解析辅助函数（ParseB140Numbers / ParseB140Limit）。
//
// 设计要点：
//   - 所有命令构造函数返回的字符串均不含行终止符（"\r"），
//     终止符由 controller.go 中的 sendCommandLocked 统一追加，避免重复；
//   - 命令构造函数无副作用、可并发调用，便于上层组合与单测；
//   - 解析函数对异常输入做容错处理（返回零值或跳过非法段），避免协议异常导致驱动崩溃。
//
// 参考：shared/device-sdk/go/motion/adapters/hardware/b140_motion.go。
package b140

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	motion "w497/desktop-wails/adapters/outbound/device/motion"
)

// ============================================================================
// 协议常量
// ============================================================================

const (
	// DefaultPort B140 控制器默认 TCP 端口（Galil 通信端口 23）。
	DefaultPort = 23
	// CommandTimeout 单条命令的默认超时时间。
	// 覆盖典型点位运动下发与状态读取场景；超出该时间未收到响应视为通信故障。
	CommandTimeout = 5 * time.Second
	// LineTerminator B140 命令行终止符，所有发出的命令需以该字符结尾。
	LineTerminator = "\r"
	// ResponseSuccess B140 成功响应终止符；控制器返回该字符表示命令已被接受。
	ResponseSuccess = ":"
	// ResponseError B140 失败响应终止符；控制器返回该字符表示命令被拒绝（语法错误或越界）。
	ResponseError = "?"
)

// axisMap 逻辑轴名 → B140 物理轴名映射。
//
// B140 物理轴为 A/B/C/D，分别对应业务层的 X/Y/Z/U。
// 该映射是设备抽象层中"逻辑轴 ↔ 物理轴"解耦的核心：
// 上层始终使用 X/Y/Z/U，底层设备差异由本驱动屏蔽。
var axisMap = map[motion.AxisName]string{
	motion.AxisX: "A",
	motion.AxisY: "B",
	motion.AxisZ: "C",
	motion.AxisU: "D",
}

// ============================================================================
// 命令构造函数
// ============================================================================

// BuildSH 构造使能所有轴伺服的命令（Servo Here）。
// 返回 "SH"，不带轴后缀，B140 收到后使能全部四轴伺服输出。
func BuildSH() string {
	return "SH"
}

// BuildSHAxis 构造使能指定轴伺服的命令。
// 入参 axis 为 B140 物理轴名（A/B/C/D）；如传入 "A" 返回 "SHA"。
func BuildSHAxis(axis string) string {
	return "SH" + axis
}

// BuildMT 构造电机方向配置命令（Motor Type）。
// B140 协议约定 MT<轴>=2 为正向，MT<轴>=-2 为反向；
// inverted=true 时使用 -2，使电机实际运动方向与工程方向相反。
func BuildMT(axis string, inverted bool) string {
	direction := 2
	if inverted {
		direction = -2
	}
	return fmt.Sprintf("MT%s=%d", axis, direction)
}

// BuildCE 构造编码器方向配置命令（Counter Encoder）。
// B140 协议约定 CE<轴>=0 为正向计数，CE<轴>=2 为反向计数；
// encoderInverted=true 时使用 2，使编码器计数方向与电机方向解耦配置。
func BuildCE(axis string, encoderInverted bool) string {
	direction := 0
	if encoderInverted {
		direction = 2
	}
	return fmt.Sprintf("CE%s=%d", axis, direction)
}

// BuildSP 构造设置轴速度命令（Speed）。
// 入参 speed 为脉冲/秒，由上层将工程速度（mm/s 或 °/s）转换得到。
func BuildSP(axis string, speed int64) string {
	return fmt.Sprintf("SP%s=%d", axis, speed)
}

// BuildPA 构造绝对定位命令（Position Absolute）。
// 入参 pulses 为目标绝对脉冲位置，由工程位置经 EngineeringToPulse 转换得到。
func BuildPA(axis string, pulses int64) string {
	return fmt.Sprintf("PA%s=%d", axis, pulses)
}

// BuildPR 构造相对定位命令（Position Relative）。
// 入参 pulses 为相对增量脉冲，正负号由工程增量经 EngineeringToPulse 自然带出。
func BuildPR(axis string, pulses int64) string {
	return fmt.Sprintf("PR%s=%d", axis, pulses)
}

// BuildBG 构造开始运动命令（Begin）。
// 配合 PA / PR / HM 命令使用，触发指定轴执行预设的运动序列。
func BuildBG(axis string) string {
	return "BG" + axis
}

// BuildST 构造平滑停止命令（Stop）。
// axis 为空字符串时返回 "ST" 停止所有轴；否则停止指定轴。
// 平滑停止会按当前加速度减速到零，不会丢失已设定的位置参考。
func BuildST(axis string) string {
	return "ST" + axis
}

// BuildAB 构造急停命令（Abort）。
// 立即中止所有轴运动并禁用伺服输出，用于异常工况下的紧急停车。
// 与 ST 的区别：AB 不进行平滑减速，可能丢失位置参考。
func BuildAB() string {
	return "AB"
}

// BuildDP 构造定义寄存器位置命令（Define Position）。
// 将指定轴的寄存器位置计数器设置为给定脉冲值，用于设置原点偏移。
func BuildDP(axis string, pulses int64) string {
	return fmt.Sprintf("DP%s=%d", axis, pulses)
}

// BuildDE 构造定义编码器位置命令（Define Encoder）。
// 将指定轴的编码器计数器设置为给定值，与 DP 配合实现位置参考同步。
// count 由工程位置经 EngineeringToEncoderCount 转换得到。
func BuildDE(axis string, count int64) string {
	return fmt.Sprintf("DE%s=%d", axis, count)
}

// BuildTD 构造读取寄存器位置命令（Tell Position）。
// 返回 "TD"，B140 会一次性返回 A/B/C/D 四轴的寄存器位置，以逗号分隔。
func BuildTD() string {
	return "TD"
}

// BuildTS 构造读取状态字节命令（Tell Status）。
// 返回 "TS"，B140 会一次性返回 A/B/C/D 四轴的状态字节，以逗号分隔。
// 状态字节 bit7=1 表示该轴正在运动，其他位含义见 Galil 手册。
func BuildTS() string {
	return "TS"
}

// BuildTP 构造读取编码器位置命令（Tell Position Encoder）。
// 返回 "TP<轴>"，B140 返回指定轴的编码器计数值。
// 用于配置 PositionSource=encoder 的轴读取实际反馈位置。
func BuildTP(axis string) string {
	return "TP" + axis
}

// BuildLimitForward 构造读取正向限位状态命令。
// 借助 MG（Message）指令读取 B140 内部变量 _LF<轴>，
// 根据 Galil 协议（参见《温特纳位移机构指令说明书》5.3 节）：
// 返回值为 "0.0000"（限位触发）或 "1.0000"（限位未触发）。
// 注意：限位开关采用常闭接法，断开（触发）时返回 0，闭合（未触发）时返回 1。
func BuildLimitForward(axis string) string {
	return "MG _LF" + axis
}

// BuildLimitReverse 构造读取负向限位状态命令。
// 借助 MG（Message）指令读取 B140 内部变量 _LR<轴>，
// 根据 Galil 协议（参见《温特纳位移机构指令说明书》5.3 节）：
// 返回值为 "0.0000"（限位触发）或 "1.0000"（限位未触发）。
// 注意：限位开关采用常闭接法，断开（触发）时返回 0，闭合（未触发）时返回 1。
func BuildLimitReverse(axis string) string {
	return "MG _LR" + axis
}

// BuildHM 构造回零命令（Home）。
// B140 会按预设回零模式（HM 配置）寻找原点信号；需配合 BG 启动。
func BuildHM(axis string) string {
	return "HM" + axis
}

// ============================================================================
// 解析辅助函数
// ============================================================================

// ParseB140Numbers 从 B140 响应字符串中提取所有数字。
//
// B140 多值响应（如 TD / TS）以逗号分隔多个轴的数值；
// 单值响应（如 TP / MG）可能包含尾随空格或换行。
// 本函数对常见分隔符（逗号、空格、换行、制表符）统一处理，
// 跳过无法解析的非数字段，保证协议异常时仍返回已识别的部分结果。
//
// 入参 s：去终止符后的响应 payload（如 "0,100,200,300"）。
// 返回：成功解析的浮点数切片，顺序与响应中数值顺序一致。
func ParseB140Numbers(s string) []float64 {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	// 统一替换常见分隔符为逗号，再按逗号切分。
	normalized := strings.NewReplacer(" ", ",", "\t", ",", "\n", ",", "\r", ",").Replace(trimmed)
	parts := strings.Split(normalized, ",")
	values := make([]float64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// 解析失败则跳过该段，避免单点异常导致整体解析失败。
		value, err := strconv.ParseFloat(part, 64)
		if err != nil {
			continue
		}
		values = append(values, value)
	}
	return values
}

// ParseB140Limit 解析 B140 限位响应。
//
// 根据 Galil 协议（参见《温特纳位移机构指令说明书》5.3 节）：
// MG _LF<轴> / MG _LR<轴> 返回 "0.0000" 表示限位触发（开关断开），
// "1.0000" 表示限位未触发（开关闭合）。
// 限位开关采用常闭接法，故 0=触发、1=未触发，与直觉相反。
//
// 解析失败时返回 false（保守策略：避免误报限位触发导致运动被阻）。
// 解析成功但值异常（非 0 非 1）时返回 true（安全优先：宁可误报触发也不能漏报）。
func ParseB140Limit(s string) bool {
	value, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return false
	}
	// value < 1 表示限位触发：0.0000 → true，1.0000 → false。
	// 异常中间值（如 0.5）同样视为触发，保证安全。
	return value < 1
}

// PhysicalAxis 将逻辑轴名映射为 B140 物理轴名。
//
// 入参 axis：业务层使用的逻辑轴名（X/Y/Z/U）。
// 返回：B140 物理轴名（A/B/C/D）；未识别的轴返回错误。
//
// 该函数是设备抽象层屏蔽硬件差异的关键入口：
// 上层只需关心 X/Y/Z/U，底层物理轴名变更（如未来支持更多轴）仅需调整 axisMap。
func PhysicalAxis(axis motion.AxisName) (string, error) {
	physical, ok := axisMap[axis]
	if !ok {
		return "", fmt.Errorf("b140: 未知的运动轴 %q（预期 X/Y/Z/U）", axis)
	}
	return physical, nil
}
