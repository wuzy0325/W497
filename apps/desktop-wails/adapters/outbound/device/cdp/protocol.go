// Package cdp 实现 CDP 模块式压力校验仪的串口通信协议。
//
// 通信参数（文档 2.1）：4800 8N2，指令以 0x00 结尾。
// 指令格式：A:R/W:CMD:参数...\x00
// 响应格式：A:F/E:CMD:数据...\x00
//
// 子包结构：
//   - protocol.go ：协议常量、错误码表、CDPError、构造/解析工具
//   - client.go   ：基于 go.bug.st/serial 的串口客户端实现
//   - driver.go   ：实现 device.Driver 接口，对接 BaseDevice
//
// 设计原则（用户规则 4/5/6/8）：
//   - 协议层与 IO 层解耦：buildCommand/parseResponse 为纯函数，便于单测
//   - 错误码集中映射，新增指令不改错误表
//   - normalizeAddress 屏蔽前导零差异（设备返回 "1"，用户配 "001"）
package cdp

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// 协议常量（文档 2.1 通信设置）。
const (
	// DefaultBaudRate 默认波特率 4800。
	DefaultBaudRate = 4800
	// DefaultAddress 默认模块串口地址。
	DefaultAddress = "001"
	// Terminator 指令/响应结束符（0x00）。
	Terminator byte = 0x00
	// DefaultDataBits 默认数据位 8。
	DefaultDataBits = 8
	// DefaultStopBits 默认停止位 2（8N2）。
	DefaultStopBits = 2
)

// ReadTimeout 等待响应的超时时间。
//
// 用 var 而非 const 是为了让测试用例能在不修改源码的前提下临时缩短超时窗口，
// 加速超时路径测试（默认 2s 太慢）。生产代码不应在运行时修改此变量。
var ReadTimeout = 2 * time.Second

// 错误码常量（便于代码引用，避免散落字符串字面量）。
const (
	ErrParamTooLong          = "1015" // 参数超长
	ErrAddressOutOfRange     = "1025" // 串口地址超范围 001~127
	ErrParamInvalid          = "1007" // 参数不正确
	ErrNotInZeroRange        = "1030" // 数据不在清零范围
	ErrRangeInvalid          = "1006" // 量程非法
	ErrUnitInvalid           = "1005" // 单位不合法
	ErrSkipLevel             = "1001" // 越级操作
	ErrLinearPointsTooMany   = "1013" // 线性点总数超范围
	ErrWorkMode              = "1014" // 工作模式错误
	ErrCmdUnavailable        = "1018" // 当前指令不可用或参数非法
	ErrPressureUnitName      = "1023" // 压力单位名称错误
	ErrPressureUnitNotSel    = "1024" // 不可选的压力单位
	ErrFramVerifyFail        = "1031" // 擦除铁电验证错
	ErrCannotZeroInAbsolute   = "1040" // 绝压模式下不进行清零操作
)

// errorMap 设备错误码 → 中文描述（文档 2.5 错误码说明）。
//
// 设备返回的 E 状态响应会携带 4 位错误码，本表用于将其翻译为可读消息。
// 未知错误码统一回退为 "未知错误"。
var errorMap = map[string]string{
	ErrParamTooLong:        "参数超长",
	ErrAddressOutOfRange:   "串口地址超范围001~127",
	ErrParamInvalid:        "参数不正确",
	ErrNotInZeroRange:      "数据不在清零范围",
	ErrRangeInvalid:        "量程非法",
	ErrUnitInvalid:         "单位不合法",
	ErrSkipLevel:           "越级操作",
	ErrLinearPointsTooMany: "线性点总数超范围",
	ErrWorkMode:            "工作模式错误",
	ErrCmdUnavailable:      "当前指令不可用或参数非法",
	ErrPressureUnitName:    "压力单位名称错误",
	ErrPressureUnitNotSel:  "不可选的压力单位",
	ErrFramVerifyFail:      "擦除铁电验证错",
	ErrCannotZeroInAbsolute: "绝压模式下不进行清零操作",
}

// CDPError 表示设备返回的错误响应。
//
// Code 为 4 位数字错误码，Msg 为中文描述。
// 实现 error 接口，便于上层通过 errors.As 精确识别设备级错误。
type CDPError struct {
	Code string
	Msg  string
}

// Error 实现 error 接口。
func (e *CDPError) Error() string {
	return fmt.Sprintf("cdp: device error code=%s msg=%s", e.Code, e.Msg)
}

// normalizeAddress 去除地址前导零用于比较。
//
// 设备返回值中的地址不带前导零（如 "1"），
// 而用户可能配置 "001"，统一去零后比较，避免误报地址不匹配。
//
// 空字符串或全零地址归一化为 "0"。
func normalizeAddress(addr string) string {
	addr = strings.TrimSpace(addr)
	trimmed := strings.TrimLeft(addr, "0")
	if trimmed == "" {
		return "0"
	}
	return trimmed
}

// buildCommand 构造 CDP 指令字节序列。
//
// 格式：address:rw:cmd[:param1:param2...]\x00
//
// 参数：
//   - address ：模块地址（如 "001"）
//   - rw      ：读/写标志，"R" 或 "W"
//   - cmd     ：指令码（如 "MRMD"、"OZERO"）
//   - params  ：可变参数列表
//
// 返回：完整指令字节序列（含 0x00 结束符）。
func buildCommand(address, rw, cmd string, params ...string) []byte {
	parts := []string{address, rw, cmd}
	parts = append(parts, params...)
	cmdStr := strings.Join(parts, ":")
	return append([]byte(cmdStr), Terminator)
}

// parseResponse 解析设备响应字符串。
//
// 期望格式：A:F/E:CMD[:数据...]
//
// 参数：
//   - resp            ：去除 0x00 后的响应字符串
//   - expectedAddress ：期望的模块地址（用于校验，会做去前导零比较）
//   - expectedCmd     ：期望的指令码（用于校验完全匹配）
//
// 返回：
//   - data ：响应数据部分（F 状态时为 "数据1:数据2:..."，无数据时为空串）
//   - err  ：格式非法 / 地址不匹配 / 指令不匹配 / 设备错误响应（*CDPError）
//
// 设计要点：
//   - 数据部分可能本身含 ":"（如 " 0.000005:KPA"），故用 Split 而非 SplitN；
//     数据统一用 strings.Join(respParts[3:], ":") 还原。
//   - E 状态缺少错误码时返回普通 errors.New，避免空 Code 的 *CDPError。
func parseResponse(resp, expectedAddress, expectedCmd string) (string, error) {
	respParts := strings.Split(resp, ":")
	if len(respParts) < 3 {
		return "", fmt.Errorf("cdp: invalid response format: %q", resp)
	}

	// 校验地址（前导零归一化后比较）
	if normalizeAddress(respParts[0]) != normalizeAddress(expectedAddress) {
		return "", fmt.Errorf("cdp: address mismatch: expected %s, got %s (raw resp: %q)",
			expectedAddress, respParts[0], resp)
	}

	// 校验指令码完全匹配
	if respParts[2] != expectedCmd {
		return "", fmt.Errorf("cdp: command mismatch: expected %s, got %s (raw resp: %q)",
			expectedCmd, respParts[2], resp)
	}

	// 处理错误状态
	if respParts[1] == "E" {
		if len(respParts) >= 4 {
			errCode := respParts[3]
			errMsg, exists := errorMap[errCode]
			if !exists {
				errMsg = "未知错误"
			}
			return "", &CDPError{Code: errCode, Msg: errMsg}
		}
		return "", errors.New("cdp: unknown device error (no error code)")
	}

	// F 状态：返回数据部分（可能为空）
	if len(respParts) > 3 {
		return strings.Join(respParts[3:], ":"), nil
	}
	return "", nil
}
