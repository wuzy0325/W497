package plcinverter

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseConfigMissingHost(t *testing.T) {
	_, err := ParseConfig(map[string]string{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "host")
}

func TestParseConfigDefaults(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"host": "192.168.2.10"})
	require.NoError(t, err)
	assert.Equal(t, "192.168.2.10", cfg.Host)
	assert.Equal(t, defaultPort, cfg.Port)
	assert.Equal(t, byte(255), cfg.UnitID, "现场建议站号 255")
	assert.Equal(t, defaultTimeout, cfg.Timeout)
	assert.False(t, cfg.LogFrames)
}

func TestParseConfigCustom(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{
		"host":      "192.168.2.20",
		"port":      "1502",
		"unitId":    "255",
		"timeoutMs": "1500",
		"logFrames": "true",
	})
	require.NoError(t, err)
	assert.Equal(t, "192.168.2.20", cfg.Host)
	assert.Equal(t, 1502, cfg.Port)
	assert.Equal(t, byte(255), cfg.UnitID)
	assert.Equal(t, 1500*time.Millisecond, cfg.Timeout)
	assert.True(t, cfg.LogFrames)
}

func TestParseConfigInvalidValues(t *testing.T) {
	for name, opts := range map[string]map[string]string{
		"port":       {"host": "h", "port": "abc"},
		"port_range": {"host": "h", "port": "70000"},
		"unit_zero":  {"host": "h", "unitId": "0"},
		"unit_big":   {"host": "h", "unitId": "256"},
		"timeout":    {"host": "h", "timeoutMs": "0"},
		"logframes":  {"host": "h", "logFrames": "notbool"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseConfig(opts)
			require.Error(t, err)
		})
	}
}

func TestDefaultRegisterMapAddresses(t *testing.T) {
	rm := DefaultRegisterMap()
	assert.Equal(t, uint16(0), rm.StartStopAddr)
	assert.Equal(t, uint16(2), rm.FreqSetpointAddr)
	assert.Equal(t, uint16(3), rm.ResetReqAddr)
	assert.Equal(t, uint16(0), rm.StatusBlockAddr)
	assert.Equal(t, uint16(10), rm.StatusBlockCount)
	assert.Equal(t, uint16(7), rm.ActualFreqOffset)
	assert.Equal(t, uint16(9), rm.FaultStatusOffset)
}

func TestDecodeStatus(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"host": "h"})
	require.NoError(t, err)
	// 偏移 7 = 2500 → 25.00 Hz；偏移 9 = 1 → 故障
	regs := make([]uint16, 10)
	regs[7] = 2500
	regs[9] = 1

	snap, err := decodeStatus(cfg, regs)
	require.NoError(t, err)
	assert.InDelta(t, 25.0, snap.ActualFreqHz, 1e-9)
	assert.True(t, snap.Fault)
	assert.Equal(t, uint16(1), snap.FaultStatus)
}

func TestDecodeStatusNormal(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"host": "h"})
	require.NoError(t, err)
	regs := make([]uint16, 10)
	regs[7] = 500
	regs[9] = 0

	snap, err := decodeStatus(cfg, regs)
	require.NoError(t, err)
	assert.InDelta(t, 5.0, snap.ActualFreqHz, 1e-9)
	assert.False(t, snap.Fault)
}

func TestDecodeStatusOffsetOutOfRange(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"host": "h"})
	require.NoError(t, err)
	_, err = decodeStatus(cfg, []uint16{0, 1, 2})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "超出状态区")
}
