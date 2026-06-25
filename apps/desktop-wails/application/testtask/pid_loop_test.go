package testtask

import (
	"context"
	"testing"
	"time"

	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/require"
)

func TestPIDLoop_WritesFrequencyAndStopsInverter(t *testing.T) {
	inverter := newFakeDevice(InverterDeviceID, "inverter", map[string]float64{"freq": 0})
	bus := newMemoryBus()
	var snapshot Snapshot
	snapshot.Apply(newReading(PressureDeviceID, map[string]float64{"delta_p": 0.1}))

	loop := NewPIDLoop(PIDLoopConfig{Inverter: inverter, Snapshot: &snapshot, Bus: bus, Target: 5, Kp: 3, Ki: 0.5, Kd: 0.1, MinFreq: 0, MaxFreq: 50, Period: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	go loop.Run(ctx)
	require.Eventually(t, func() bool { return inverter.writeCount("set_freq") > 0 }, time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, loop.Stop(context.Background()))
	require.Greater(t, bus.count("pid.debug"), 0)
	require.Greater(t, inverter.writeCount("stop"), 0)
}

func newReading(deviceID string, fields map[string]float64) ports.Reading {
	return ports.Reading{DeviceID: deviceID, Timestamp: time.Now(), Fields: fields}
}
