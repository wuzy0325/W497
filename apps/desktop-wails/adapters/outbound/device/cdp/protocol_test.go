// Package cdp 的 protocol_test.go 对协议层纯函数进行单元测试。
//
// 测试覆盖（SubTask 1.7）：
//  1. TestBuildCommand            ：buildCommand 拼接 + 结束符
//  2. TestBuildCommandWithParams  ：可变参数列表
//  3. TestNormalizeAddress         ：前导零归一化
//  4. TestParseResponseSuccess     ：F 状态 + 数据
//  5. TestParseResponseNoData      ：F 状态无数据
//  6. TestParseResponseErrorKnown  ：E 状态已知错误码 → *CDPError
//  7. TestParseResponseErrorUnknown：E 状态未知错误码 → "未知错误"
//  8. TestParseResponseErrorNoCode：E 状态无错误码 → 普通 error
//  9. TestParseResponseAddressMismatch：地址不匹配
// 10. TestParseResponseCommandMismatch：指令不匹配
// 11. TestParseResponseInvalidFormat  ：响应少于 3 段
// 12. TestParseResponseAddressNormalize：地址前导零归一化比较
// 13. TestCDPError.Error          ：错误字符串格式
package cdp

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuildCommand 验证 buildCommand 拼接基础指令（无参数）。
func TestBuildCommand(t *testing.T) {
	got := buildCommand("001", "R", "MRMD")
	// 期望：001:R:MRMD + 0x00
	want := []byte("001:R:MRMD\x00")
	assert.Equal(t, want, got, "应拼接为 '001:R:MRMD\\x00'")
}

// TestBuildCommandWithParams 验证可变参数列表的拼接。
func TestBuildCommandWithParams(t *testing.T) {
	got := buildCommand("001", "W", "OBAUD", "9600")
	want := []byte("001:W:OBAUD:9600\x00")
	assert.Equal(t, want, got, "应拼接为 '001:W:OBAUD:9600\\x00'")
}

// TestBuildCommandMultipleParams 验证多参数场景。
func TestBuildCommandMultipleParams(t *testing.T) {
	got := buildCommand("012", "W", "CMD", "a", "b", "c")
	want := []byte("012:W:CMD:a:b:c\x00")
	assert.Equal(t, want, got)
}

// TestNormalizeAddress 验证前导零归一化。
func TestNormalizeAddress(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"001", "1"},
		{"1", "1"},
		{"127", "127"},
		{"000", "0"},
		{"", "0"},
		{"  042 ", "42"}, // 含空白
	}
	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			assert.Equal(t, c.want, normalizeAddress(c.input))
		})
	}
}

// TestParseResponseSuccess 验证 F 状态成功响应的数据提取。
func TestParseResponseSuccess(t *testing.T) {
	// 设备返回 " value:UNIT"，整段作为数据
	resp := "1:F:MRMD: 0.000005:KPA"
	data, err := parseResponse(resp, "001", "MRMD")
	require.NoError(t, err)
	assert.Equal(t, " 0.000005:KPA", data, "数据段应保留内部冒号")
}

// TestParseResponseNoData 验证 F 状态无数据响应（如清零成功）。
func TestParseResponseNoData(t *testing.T) {
	resp := "1:F:OZERO"
	data, err := parseResponse(resp, "001", "OZERO")
	require.NoError(t, err)
	assert.Empty(t, data, "无数据时返回空串")
}

// TestParseResponseErrorKnown 验证已知错误码返回 *CDPError。
func TestParseResponseErrorKnown(t *testing.T) {
	resp := "1:E:OZERO:1030"
	data, err := parseResponse(resp, "001", "OZERO")
	assert.Empty(t, data)
	require.Error(t, err)

	var cdpErr *CDPError
	require.ErrorAs(t, err, &cdpErr, "应为 *CDPError 类型")
	assert.Equal(t, "1030", cdpErr.Code)
	assert.Equal(t, "数据不在清零范围", cdpErr.Msg)
}

// TestParseResponseErrorUnknown 验证未知错误码回退为"未知错误"。
func TestParseResponseErrorUnknown(t *testing.T) {
	resp := "1:E:OZERO:9999"
	_, err := parseResponse(resp, "001", "OZERO")
	require.Error(t, err)

	var cdpErr *CDPError
	require.ErrorAs(t, err, &cdpErr)
	assert.Equal(t, "9999", cdpErr.Code)
	assert.Equal(t, "未知错误", cdpErr.Msg)
}

// TestParseResponseErrorNoCode 验证 E 状态但缺少错误码段时返回普通 error。
func TestParseResponseErrorNoCode(t *testing.T) {
	resp := "1:E:OZERO"
	_, err := parseResponse(resp, "001", "OZERO")
	require.Error(t, err)

	var cdpErr *CDPError
	assert.False(t, errors.As(err, &cdpErr), "缺错误码时不应为 *CDPError")
	assert.Contains(t, err.Error(), "unknown device error")
}

// TestParseResponseAddressMismatch 验证地址不匹配错误。
func TestParseResponseAddressMismatch(t *testing.T) {
	resp := "2:F:MRMD: 0.000005:KPA"
	_, err := parseResponse(resp, "001", "MRMD")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "address mismatch")
}

// TestParseResponseCommandMismatch 验证指令不匹配错误。
func TestParseResponseCommandMismatch(t *testing.T) {
	resp := "1:F:OVER:DPS-EX V00.00.00.27"
	_, err := parseResponse(resp, "001", "MRMD") // 期望 MRMD 实际 OVER
	require.Error(t, err)
	assert.Contains(t, err.Error(), "command mismatch")
}

// TestParseResponseInvalidFormat 验证响应少于 3 段时返回格式错误。
func TestParseResponseInvalidFormat(t *testing.T) {
	cases := []string{
		"",
		"1",
		"1:F", // 缺指令段
	}
	for _, resp := range cases {
		t.Run("\""+resp+"\"", func(t *testing.T) {
			_, err := parseResponse(resp, "001", "MRMD")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid response format")
		})
	}
}

// TestParseResponseAddressNormalize 验证地址前导零归一化比较。
//
// 设备返回 "1" 而用户配 "001"，应视为匹配。
func TestParseResponseAddressNormalize(t *testing.T) {
	resp := "1:F:MRMD: 0.000005:KPA"
	data, err := parseResponse(resp, "001", "MRMD")
	require.NoError(t, err, "前导零差异应被归一化")
	assert.Equal(t, " 0.000005:KPA", data)
}

// TestCDPError_Error 验证 CDPError.Error() 输出格式。
func TestCDPError_Error(t *testing.T) {
	e := &CDPError{Code: "1030", Msg: "数据不在清零范围"}
	s := e.Error()
	assert.Contains(t, s, "1030")
	assert.Contains(t, s, "数据不在清零范围")
}

// TestErrorMapCompleteness 验证所有导出错误码常量都在 errorMap 中。
//
// 防止后续新增错误码常量但忘记补充映射。
func TestErrorMapCompleteness(t *testing.T) {
	codes := []string{
		ErrParamTooLong,
		ErrAddressOutOfRange,
		ErrParamInvalid,
		ErrNotInZeroRange,
		ErrRangeInvalid,
		ErrUnitInvalid,
		ErrSkipLevel,
		ErrLinearPointsTooMany,
		ErrWorkMode,
		ErrCmdUnavailable,
		ErrPressureUnitName,
		ErrPressureUnitNotSel,
		ErrFramVerifyFail,
		ErrCannotZeroInAbsolute,
	}
	for _, code := range codes {
		t.Run(code, func(t *testing.T) {
			_, ok := errorMap[code]
			assert.True(t, ok, "错误码 %s 应在 errorMap 中", code)
		})
	}
}
