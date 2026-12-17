package p1604

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeUnit_ValidAndInvalidInputs_ReturnsCanonicalUnit(t *testing.T) {
	cases := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"psi", "psi", true},
		{"  KPA ", "kPa", true},
		{"mpa", "MPa", true},
		{"Pa", "Pa", true},
		{"kgf/cm²", "kgf/cm²", true},
		{"bar", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeUnit(tc.in)
		require.Equal(t, tc.wantOK, ok, "unit=%q", tc.in)
		require.Equal(t, tc.want, got, "unit=%q", tc.in)
	}
}

func TestCoefficientForUnit_KnownAndUnknown_ReturnsExpected(t *testing.T) {
	coeff, ok := CoefficientForUnit("kPa")
	require.True(t, ok)
	require.InDelta(t, 6.894757, coeff, 1e-9)

	_, ok = CoefficientForUnit("bar")
	require.False(t, ok)
}

func TestMatchUnitByCoefficient_KnownAndUnknown_MatchesOrRejects(t *testing.T) {
	// 正常精确值
	unit, ok := MatchUnitByCoefficient(6.894757)
	require.True(t, ok)
	require.Equal(t, "kPa", unit)

	// 模拟设备 float32 存储精度损失：Pa 系数 6894.757 → float32 6894.756836
	float32Coeff := float64(float32(6894.757))
	unit, ok = MatchUnitByCoefficient(float32Coeff)
	require.True(t, ok)
	require.Equal(t, "Pa", unit)

	// 不合理系数
	_, ok = MatchUnitByCoefficient(123.456)
	require.False(t, ok)
	_, ok = MatchUnitByCoefficient(0)
	require.False(t, ok)
}

func TestParseACK_AckAndErrorResponses_ReturnsExpectedError(t *testing.T) {
	require.NoError(t, parseACK([]byte("A")))
	require.NoError(t, parseACK([]byte(" A\r\n")))

	err := parseACK([]byte("N05"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "N05")
	require.Contains(t, err.Error(), "数据字段错误")

	err = parseACK([]byte("XYZ"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "非预期")
}

func TestParseUnitCoefficient_ValidAndInvalid_ReturnsCoefficientOrError(t *testing.T) {
	coeff, err := parseUnitCoefficient([]byte(" 1.000000 "))
	require.NoError(t, err)
	require.InDelta(t, 1.0, coeff, 1e-9)

	_, err = parseUnitCoefficient([]byte("N05"))
	require.Error(t, err)

	_, err = parseUnitCoefficient([]byte("1.0 2.0"))
	require.Error(t, err)

	_, err = parseUnitCoefficient([]byte("-1"))
	require.Error(t, err)
}

func TestParseZeroResponse_ValidAndInvalid_ReturnsCoeffsOrError(t *testing.T) {
	fields := make([]string, NumPressureChannels)
	for i := range fields {
		fields[i] = fmt.Sprintf("0.%03d", i)
	}
	coeffs, err := parseZeroResponse([]byte(strings.Join(fields, " ")))
	require.NoError(t, err)
	require.Len(t, coeffs, NumPressureChannels)
	require.InDelta(t, 0.0, coeffs[0], 1e-9)
	require.InDelta(t, 0.015, coeffs[15], 1e-9)

	// 设备拒绝（软错误）
	_, err = parseZeroResponse([]byte("N05"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "N05")

	// 通道数不符
	_, err = parseZeroResponse([]byte("0.1 0.2"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "通道数异常")

	// 非法数值
	bad := append([]string{}, fields...)
	bad[3] = "abc"
	_, err = parseZeroResponse([]byte(strings.Join(bad, " ")))
	require.Error(t, err)
}

func TestFieldsFromValues_RoundTrip_ReturnsAllChannels(t *testing.T) {
	values := make([]float64, NumChannels)
	for i := range values {
		values[i] = float64(i + 1)
	}
	fields := FieldsFromValues(values)
	require.Len(t, fields, NumChannels)
	require.Equal(t, 1.0, fields[PressureFieldName(0)])
	require.Equal(t, 16.0, fields[PressureFieldName(15)])
	require.Equal(t, 17.0, fields[FieldAtmPressure])
	require.Equal(t, 18.0, fields[FieldAtmTemperature])

	roundTrip := ValuesFromFields(fields)
	require.Equal(t, values, roundTrip)
}

func TestEnvPressurePa_CH1ConvertedFromUnitToPa(t *testing.T) {
	cases := []struct {
		unit   string
		ch1    float64
		wantPa float64
	}{
		{"psi", 1, 6894.757},
		{"Pa", 101325, 101325},
		{"kPa", 101.325, 101325},
		{"MPa", 0.101325, 101325},
		{"kgf/cm²", 1.033227, 101325},
	}
	for _, tc := range cases {
		values := make([]float64, NumChannels)
		values[ChannelEnvPressure] = tc.ch1
		got, ok := EnvPressurePa(values, tc.unit)
		require.True(t, ok, "unit=%s", tc.unit)
		require.InDelta(t, tc.wantPa, got, tc.wantPa*1e-4, "unit=%s", tc.unit)
	}

	// Pa → psi 反向换算
	psi, ok := PaToPressure(6894.757, "psi")
	require.True(t, ok)
	require.InDelta(t, 1.0, psi, 1e-9)

	// 值长度不足或单位不受支持时不产出主仪表盘大气压
	_, ok = EnvPressurePa(nil, "psi")
	require.False(t, ok)
	_, ok = EnvPressurePa(make([]float64, NumChannels), "bar")
	require.False(t, ok)
	_, ok = PaToPressure(101325, "bar")
	require.False(t, ok)
}

func TestParseConfig_DefaultsCustomAndInvalid_ReturnsConfigOrError(t *testing.T) {
	// 缺省值
	cfg, err := ParseConfig(map[string]string{})
	require.NoError(t, err)
	require.Equal(t, DefaultHost, cfg.Host)
	require.Equal(t, DefaultPort, cfg.Port)
	require.Equal(t, DefaultSamplePeriodMs, cfg.SamplePeriodMs)
	require.Equal(t, DefaultUnit, cfg.Unit)

	// 自定义值 + 单位规范化
	cfg, err = ParseConfig(map[string]string{
		"host":           "192.168.1.7",
		"port":           "9100",
		"samplePeriodMs": "20",
		"unit":           "kpa",
	})
	require.NoError(t, err)
	require.Equal(t, "192.168.1.7", cfg.Host)
	require.Equal(t, 9100, cfg.Port)
	require.Equal(t, 20, cfg.SamplePeriodMs)
	require.Equal(t, "kPa", cfg.Unit)

	// 采样周期越界钳制到 10..1000
	cfg, err = ParseConfig(map[string]string{"samplePeriodMs": "1"})
	require.NoError(t, err)
	require.Equal(t, MinSamplePeriodMs, cfg.SamplePeriodMs)
	cfg, err = ParseConfig(map[string]string{"samplePeriodMs": "99999"})
	require.NoError(t, err)
	require.Equal(t, MaxSamplePeriodMs, cfg.SamplePeriodMs)

	// 非法参数
	_, err = ParseConfig(map[string]string{"port": "abc"})
	require.Error(t, err)
	_, err = ParseConfig(map[string]string{"port": "70000"})
	require.Error(t, err)
	_, err = ParseConfig(map[string]string{"samplePeriodMs": "abc"})
	require.Error(t, err)
	_, err = ParseConfig(map[string]string{"unit": "bar"})
	require.Error(t, err)
}
