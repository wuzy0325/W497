// Package p1604 实现 DAQ-P-1604 压力扫描阀的 TCP 驱动。
//
// 设备概述：16 路压力通道（CH1~CH16）+ 大气压力（CH17，Pa）+ 大气温度（CH18，°C），
// 通过 TCP/IP 通信（默认 192.168.3.101:9000），支持 UDP 广播发现（psi9000）。
//
// 协议要点（参考 WISPA 与 daq-p1604 参考实现）：
//   - 连接后第一条命令必须是 w1601，启用 2 字节大端长度前缀（长度字段含自身 2 字节）
//   - 所有命令以纯 ASCII 发送，不带 \r\n（部分固件会将换行符作为命令字符并返回 N05）
//   - 成功响应 "A"，失败响应 "Nxx"；置零命令 h 成功时返回 16 个空格分隔的零位系数
//   - 数据流帧：5 字节头（byte0=0x01、seq 2B、保留 2B）+ 18×float32 BE
//     前 16 个压力值按 CH16→CH1 逆序排列，解析后需反转为 CH1→CH16
//   - 压力单位由全局 EU 系数管理：u01101 读取、v01101 <coeff> 写入
//
// 职责分工（对齐 cdp / envsensor 驱动约定）：
//   - protocol.go ：协议常量、单位系数、响应解析工具
//   - frame.go    ：长度前缀帧读取器与二进制流帧解析
//   - client.go   ：TCP 连接、握手、数据流读取、命令请求/响应协调
//   - driver.go   ：适配 device.Driver 接口，对接 BaseDevice
//   - scanner.go  ：UDP 广播发现
package p1604

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultHost DAQ-P-1604 出厂默认 IP。
	DefaultHost = "192.168.3.101"
	// DefaultPort 默认 TCP 端口。
	DefaultPort = 9000
	// DefaultSamplePeriodMs 默认数据流采样周期（毫秒），对应 10 Hz。
	DefaultSamplePeriodMs = 100
	// MinSamplePeriodMs 数据流采样周期下限（毫秒，协议要求最小 10ms）。
	MinSamplePeriodMs = 10
	// MaxSamplePeriodMs 数据流采样周期上限（毫秒，与 noDataTimeout 配套，避免误判断线）。
	MaxSamplePeriodMs = 1000
	// DefaultUnit 默认压力单位（与设备出厂 EU 系数一致）。
	DefaultUnit = "psi"

	// NumPressureChannels 压力通道数（CH1~CH16）。
	NumPressureChannels = 16
	// NumChannels 总通道数（CH1~CH16 压力 + CH17 大气压 + CH18 大气温）。
	NumChannels = 18
	// ChannelAtmPressure 大气压力在 Values 中的下标（CH17）。
	ChannelAtmPressure = 16
	// ChannelAtmTemperature 大气温度在 Values 中的下标（CH18）。
	ChannelAtmTemperature = 17

	// FieldAtmPressure Reading.Fields 中大气压力（CH17）的字段名。
	FieldAtmPressure = "atm_pressure"
	// FieldAtmTemperature Reading.Fields 中大气温度（CH18）的字段名。
	FieldAtmTemperature = "atm_temperature"

	// ChannelEnvPressure 主仪表盘大气压取值通道在 Values 中的下标（CH1）。
	ChannelEnvPressure = 0
	// FieldEnvPressure Reading.Fields 中主仪表盘大气压（Pa）的字段名。
	FieldEnvPressure = "env_pressure"

	// streamHeaderSize 数据流帧头部字节数（0x01 + seq 2B + 保留 2B）。
	streamHeaderSize = 5
	// streamFrameLen 0810 内容掩码下的完整帧负载长度（不含 2 字节长度前缀）。
	streamFrameLen = streamHeaderSize + NumChannels*4

	// connectTimeout TCP 拨号超时。
	connectTimeout = 5 * time.Second
	// commandTimeout 普通命令握手/读写超时。
	commandTimeout = 2 * time.Second
	// zeroCalibrationTimeout 置零命令等待响应超时（设备内部需数百毫秒求平均）。
	zeroCalibrationTimeout = 2 * time.Second
	// readTimeout 数据流读取循环单次读超时（用于周期性检查停止信号）。
	readTimeout = 200 * time.Millisecond
	// noDataTimeout 采集期间最长无数据时间，超过判定连接失效。
	noDataTimeout = 5 * time.Second
	// keepAlivePeriod TCP keepalive 探测间隔。
	keepAlivePeriod = 3 * time.Second

	// 命令常量。
	cmdEnableLengthPrefix = "w1601"
	cmdReadUnitCoeff      = "u01101"
	cmdWriteUnitCoeffFmt  = "v01101 %.6f"
	cmdZeroCalibration    = "h"
	cmdStopStream         = "c 02 1"
	// streamContentMask 压力(0010) + 大气压力/温度(0800) = 0810。
	streamContentMask = "0810"

	// unitCoeffTolerance 单位系数匹配相对容差，覆盖设备 float32 存储精度损失。
	unitCoeffTolerance = 1e-4
)

// unitCoefficients 压力单位 → 设备 EU 转换系数（以 psi 为基准）。
//
// 写入该系数即等价于切换硬件压力单位，设备返回的压力数据已按系数完成换算。
var unitCoefficients = map[string]float64{
	"psi":     1.0,
	"Pa":      6894.7570,
	"kPa":     6.894757,
	"MPa":     0.006894757,
	"kgf/cm²": 0.070307,
}

// supportedUnits 支持的压力单位（固定展示顺序，与前端下拉框保持一致）。
var supportedUnits = []string{"psi", "Pa", "kPa", "MPa", "kgf/cm²"}

// SupportedUnits 返回支持的压力单位名称副本（按固定展示顺序）。
func SupportedUnits() []string {
	return append([]string(nil), supportedUnits...)
}

// errorCodeDescriptions 设备错误响应 Nxx → 中文描述。
var errorCodeDescriptions = map[string]string{
	"N01": "无效命令",
	"N03": "输入缓冲区溢出",
	"N04": "收到无效的 ASCII 字符",
	"N05": "数据字段错误",
	"N07": "设置的限定值无效",
	"N08": "扫描器错误，无效的参数",
	"N0A": "校准阀不在要求的阀位上",
}

// NormalizeUnit 规范化压力单位字符串（去空格、忽略大小写），返回标准单位名。
//
// 例如 "kpa" → ("kPa", true)；不支持的单位返回 ("", false)。
func NormalizeUnit(unit string) (string, bool) {
	trimmed := strings.TrimSpace(unit)
	if trimmed == "" {
		return "", false
	}
	for _, u := range supportedUnits {
		if strings.EqualFold(trimmed, u) {
			return u, true
		}
	}
	return "", false
}

// CoefficientForUnit 返回指定压力单位对应的 EU 转换系数。
func CoefficientForUnit(unit string) (float64, bool) {
	canonical, ok := NormalizeUnit(unit)
	if !ok {
		return 0, false
	}
	coeff, ok := unitCoefficients[canonical]
	return coeff, ok
}

// MatchUnitByCoefficient 根据硬件返回的 EU 系数反查最接近的压力单位。
//
// 使用相对容差 unitCoeffTolerance：设备内部以 float32 存储系数，
// 例如 Pa 系数 6894.757 在 float32 中为 6894.756836，相对误差约 2.4e-8。
func MatchUnitByCoefficient(coeff float64) (string, bool) {
	if math.IsNaN(coeff) || math.IsInf(coeff, 0) || coeff <= 0 {
		return "", false
	}
	for _, unit := range supportedUnits {
		expected := unitCoefficients[unit]
		base := math.Abs(expected)
		if base < 1e-9 {
			if math.Abs(coeff-expected) < unitCoeffTolerance {
				return unit, true
			}
			continue
		}
		if math.Abs(coeff-expected)/base < unitCoeffTolerance {
			return unit, true
		}
	}
	return "", false
}

// PressureFieldName 返回第 index 路压力通道（0~15）在 Reading.Fields 中的字段名。
func PressureFieldName(index int) string {
	return fmt.Sprintf("ch%d", index+1)
}

// FieldsFromValues 把 18 通道快照值映射为统一 Reading 字段表。
//
// values 长度需为 NumChannels：下标 0~15=CH1~CH16 压力，16=大气压，17=大气温。
func FieldsFromValues(values []float64) map[string]float64 {
	fields := make(map[string]float64, NumChannels)
	for i := 0; i < NumPressureChannels && i < len(values); i++ {
		fields[PressureFieldName(i)] = values[i]
	}
	if len(values) > ChannelAtmPressure {
		fields[FieldAtmPressure] = values[ChannelAtmPressure]
	}
	if len(values) > ChannelAtmTemperature {
		fields[FieldAtmTemperature] = values[ChannelAtmTemperature]
	}
	return fields
}

// ValuesFromFields 把统一 Reading 字段表还原为 18 通道快照值（缺省字段为 0）。
func ValuesFromFields(fields map[string]float64) []float64 {
	values := make([]float64, NumChannels)
	for i := 0; i < NumPressureChannels; i++ {
		values[i] = fields[PressureFieldName(i)]
	}
	values[ChannelAtmPressure] = fields[FieldAtmPressure]
	values[ChannelAtmTemperature] = fields[FieldAtmTemperature]
	return values
}

// convertPressure 把 fromUnit 下的数值换算为 toUnit 下的数值。
//
// 设备以 psi 为基准：coeff(unit) 为 1 psi 对应的该单位数值，
// 因此 toUnit 数值 = value × coeff(toUnit) / coeff(fromUnit)。
func convertPressure(value float64, fromUnit, toUnit string) (float64, bool) {
	fromCoeff, ok := CoefficientForUnit(fromUnit)
	if !ok {
		return 0, false
	}
	toCoeff, ok := CoefficientForUnit(toUnit)
	if !ok {
		return 0, false
	}
	converted := value * toCoeff / fromCoeff
	if math.IsNaN(converted) || math.IsInf(converted, 0) {
		return 0, false
	}
	return converted, true
}

// PressureToPa 把当前压力单位下的数值换算为 Pa。
//
// 单位不受支持或结果无效时返回 false。
func PressureToPa(value float64, unit string) (float64, bool) {
	return convertPressure(value, unit, "Pa")
}

// PaToPressure 把 Pa 数值换算为指定压力单位下的数值。
//
// 单位不受支持或结果无效时返回 false。
func PaToPressure(pa float64, unit string) (float64, bool) {
	return convertPressure(pa, "Pa", unit)
}

// EnvPressurePa 返回主仪表盘大气压（Pa）：取 CH1 压力值按扫描阀当前单位换算。
//
// values 长度不足时返回 false。
func EnvPressurePa(values []float64, unit string) (float64, bool) {
	if len(values) <= ChannelEnvPressure {
		return 0, false
	}
	return PressureToPa(values[ChannelEnvPressure], unit)
}

// deviceError 把设备错误响应（Nxx）转换为可读 error。
func deviceError(resp string) error {
	s := strings.TrimSpace(resp)
	code := s
	if fields := strings.Fields(s); len(fields) > 0 {
		code = fields[0]
	}
	msg, ok := errorCodeDescriptions[strings.ToUpper(code)]
	if !ok {
		msg = "未知错误"
	}
	return fmt.Errorf("p1604: 设备返回错误 %s（%s）", code, msg)
}

// parseACK 校验普通命令的应答帧：成功为 "A"，失败为 "Nxx"。
func parseACK(payload []byte) error {
	s := strings.TrimSpace(string(payload))
	if s == "A" {
		return nil
	}
	if strings.HasPrefix(s, "N") {
		return deviceError(s)
	}
	return fmt.Errorf("p1604: 非预期的命令响应 %q", s)
}

// parseUnitCoefficient 解析 u01101 响应帧中的 EU 压力转换系数。
func parseUnitCoefficient(payload []byte) (float64, error) {
	s := strings.TrimSpace(string(payload))
	if s == "" {
		return 0, fmt.Errorf("p1604: u01101 响应为空")
	}
	if strings.HasPrefix(s, "N") {
		return 0, deviceError(s)
	}
	fields := strings.Fields(s)
	if len(fields) != 1 {
		return 0, fmt.Errorf("p1604: u01101 响应格式异常 %q", s)
	}
	coeff, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, fmt.Errorf("p1604: 解析 EU 系数 %q 失败: %w", fields[0], err)
	}
	if math.IsNaN(coeff) || math.IsInf(coeff, 0) || coeff <= 0 {
		return 0, fmt.Errorf("p1604: 非法 EU 系数 %v", coeff)
	}
	return coeff, nil
}

// parseZeroResponse 解析置零命令 h 的响应（16 个空格分隔的零位系数）。
//
// 失败响应为 Nxx；成功响应不是 "A"，而是 16 个浮点系数（按选中通道升序）。
func parseZeroResponse(payload []byte) ([]float64, error) {
	s := strings.TrimSpace(string(payload))
	if s == "" {
		return nil, fmt.Errorf("p1604: 零点校准响应为空")
	}
	if strings.HasPrefix(s, "N") {
		return nil, deviceError(s)
	}
	fields := strings.Fields(s)
	if len(fields) != NumPressureChannels {
		return nil, fmt.Errorf("p1604: 零点校准响应通道数异常（期望 %d，实际 %d）: %q",
			NumPressureChannels, len(fields), s)
	}
	coeffs := make([]float64, len(fields))
	for i, field := range fields {
		v, err := strconv.ParseFloat(field, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("p1604: 零点校准响应第 %d 个系数无效 %q", i+1, field)
		}
		coeffs[i] = v
	}
	return coeffs, nil
}
