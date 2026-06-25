// Package units 单元测试。
package units

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewVelocity_NegativeValue_ReturnsError(t *testing.T) {
	_, err := NewVelocity(-1)
	require.ErrorIs(t, err, ErrInvalidVelocity)
}

func TestNewVelocity_ValidValue_ReturnsVelocity(t *testing.T) {
	v, err := NewVelocity(12.5)
	require.NoError(t, err)
	require.InDelta(t, 12.5, float64(v), 1e-9)
}

func TestNewPressure_NegativeValue_ReturnsError(t *testing.T) {
	_, err := NewPressure(-0.1)
	require.ErrorIs(t, err, ErrInvalidPressure)
}

func TestNewTemperature_BelowAbsoluteZero_ReturnsError(t *testing.T) {
	_, err := NewTemperature(-300)
	require.ErrorIs(t, err, ErrInvalidTemperature)
}

func TestNewHumidity_OutOfRange_ReturnsError(t *testing.T) {
	_, err := NewHumidity(120)
	require.ErrorIs(t, err, ErrInvalidHumidity)
	_, err = NewHumidity(-1)
	require.ErrorIs(t, err, ErrInvalidHumidity)
}

func TestNewAngle_NegativeValue_ReturnsError(t *testing.T) {
	_, err := NewAngle(-0.1)
	require.ErrorIs(t, err, ErrInvalidAngle)
}

func TestNewAngle_ValidValue_ReturnsAngle(t *testing.T) {
	a, err := NewAngle(0)
	require.NoError(t, err)
	require.Equal(t, Angle(0), a)
}
