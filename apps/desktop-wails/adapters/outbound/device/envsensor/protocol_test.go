// Package envsensor 的 protocol_test.go 验证 Modbus RTU 协议层纯函数。
//
// 测试夹具大量采用在 COM11 上对真实 HMP110 探头抓取的原始帧，
// 因此这些用例同时验证了 CRC16、字序、浮点解码与真实硬件一致。
package envsensor

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCRC16RealFrame 用真实响应帧验证 CRC16 实现。
//
// 真实抓取（读错误状态 0x0200×5）：
// f0 03 0a 00 01 00 00 00 00 00 00 00 00 | 6b 56
func TestCRC16RealFrame(t *testing.T) {
	body := []byte{0xf0, 0x03, 0x0a, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	got := crc16(body)
	// 帧尾 CRC 低字节在前：6b 56 → 0x566b
	assert.Equal(t, uint16(0x566b), got)
}

// TestBuildReadHolding 验证读保持寄存器请求帧构造。
//
// 读 0x0000 起 4 个寄存器，从站 240(0xf0)。
func TestBuildReadHolding(t *testing.T) {
	frame := buildReadHolding(0xf0, 0x0000, 4)
	// f0 03 00 00 00 04 + CRC
	assert.Equal(t, []byte{0xf0, 0x03, 0x00, 0x00, 0x00, 0x04}, frame[:6])
	// CRC 自校验：整帧 CRC 应为 0
	require.NoError(t, checkCRC(frame))
}

// TestParseReadHoldingRealErrorStatus 用真实错误状态帧验证解析。
func TestParseReadHoldingRealErrorStatus(t *testing.T) {
	resp := []byte{0xf0, 0x03, 0x0a, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x6b, 0x56}
	data, err := parseReadHolding(resp, 0xf0)
	require.NoError(t, err)
	require.Len(t, data, 10)
	v, err := int16At(data, AddrErrorStatus, AddrErrorStatus)
	require.NoError(t, err)
	assert.Equal(t, int16(1), v) // 1 = 无错误
}

// TestFloatDecodeRealTestRegisters 用真实测试寄存器帧验证整型/浮点解码。
//
// 真实抓取（读 0x1F00×3）：f0 03 06 cf c7 e6 66 c2 f6 | 8a be
// 期望：int = -12345，float ≈ -123.45（附录 A.4.4）。
func TestFloatDecodeRealTestRegisters(t *testing.T) {
	resp := []byte{0xf0, 0x03, 0x06, 0xcf, 0xc7, 0xe6, 0x66, 0xc2, 0xf6, 0x8a, 0xbe}
	data, err := parseReadHolding(resp, 0xf0)
	require.NoError(t, err)

	ti, err := int16At(data, AddrTestInt, AddrTestInt)
	require.NoError(t, err)
	assert.Equal(t, int16(-12345), ti)

	tf, err := floatAt(data, AddrTestInt, AddrTestFloat)
	require.NoError(t, err)
	assert.InDelta(t, -123.45, tf, 0.01)
}

// TestFloatDecodeRealMeasurement 用真实测量帧验证 RH / 温度解码。
//
// 真实抓取（读 0x0000×4）：f0 03 08 5f 91 41 43 5a fc 41 de | 7f a3
// 期望：RH ≈ 12.21 %RH，温度 ≈ 27.79 °C。
func TestFloatDecodeRealMeasurement(t *testing.T) {
	resp := []byte{0xf0, 0x03, 0x08, 0x5f, 0x91, 0x41, 0x43, 0x5a, 0xfc, 0x41, 0xde, 0x7f, 0xa3}
	data, err := parseReadHolding(resp, 0xf0)
	require.NoError(t, err)

	rh, err := floatAt(data, 0x0000, AddrRH)
	require.NoError(t, err)
	assert.InDelta(t, 12.21, rh, 0.05)

	temp, err := floatAt(data, 0x0000, AddrTemperature)
	require.NoError(t, err)
	assert.InDelta(t, 27.79, temp, 0.05)
}

// TestParseReadHoldingCRCFail 验证 CRC 错误被拒绝。
func TestParseReadHoldingCRCFail(t *testing.T) {
	resp := []byte{0xf0, 0x03, 0x02, 0x00, 0x01, 0x00, 0x00} // 错误 CRC
	_, err := parseReadHolding(resp, 0xf0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "CRC")
}

// TestParseReadHoldingAddressMismatch 验证从站地址不匹配被拒绝。
func TestParseReadHoldingAddressMismatch(t *testing.T) {
	// 构造合法 CRC 但地址为 1 的帧
	frame := appendCRC([]byte{0x01, 0x03, 0x02, 0x00, 0x01})
	_, err := parseReadHolding(frame, 0xf0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "从站地址不匹配")
}

// TestParseReadHoldingException 验证 Modbus 异常响应解析为 ModbusError。
func TestParseReadHoldingException(t *testing.T) {
	// 异常帧：功能码 0x83（0x03|0x80），异常码 2（非法地址）
	frame := appendCRC([]byte{0xf0, 0x83, 0x02})
	_, err := parseReadHolding(frame, 0xf0)
	require.Error(t, err)
	var me *ModbusError
	require.ErrorAs(t, err, &me)
	assert.Equal(t, byte(FuncReadHolding), me.Function)
	assert.Equal(t, byte(2), me.Code)
}

// TestBuildWriteMultiple 验证写多寄存器请求帧。
func TestBuildWriteMultiple(t *testing.T) {
	frame := buildWriteMultiple(0xf0, AddrBitRate, []uint16{6}) // 波特率码 6 = 19200
	// f0 10 06 01 00 01 02 00 06 + CRC
	assert.Equal(t, []byte{0xf0, 0x10, 0x06, 0x01, 0x00, 0x01, 0x02, 0x00, 0x06}, frame[:9])
	require.NoError(t, checkCRC(frame))
}

// TestParseWriteMultipleOK 验证写响应校验通过。
func TestParseWriteMultipleOK(t *testing.T) {
	frame := appendCRC([]byte{0xf0, 0x10, 0x06, 0x01, 0x00, 0x01})
	require.NoError(t, parseWriteMultiple(frame, 0xf0))
}

// TestBitRateCode 验证波特率编码映射。
func TestBitRateCode(t *testing.T) {
	cases := map[int]uint16{9600: 5, 19200: 6, 38400: 7, 57600: 8}
	for baud, want := range cases {
		got, ok := BitRateCode(baud)
		require.True(t, ok, "baud=%d", baud)
		assert.Equal(t, want, got, "baud=%d", baud)
	}
	_, ok := BitRateCode(115200)
	assert.False(t, ok)
}

// TestModbusErrorText 验证异常码文本映射存在。
func TestModbusErrorText(t *testing.T) {
	e := &ModbusError{Function: 0x03, Code: 2}
	assert.Contains(t, e.Error(), "非法数据地址")
	assert.True(t, errors.As(error(e), new(*ModbusError)))
}
