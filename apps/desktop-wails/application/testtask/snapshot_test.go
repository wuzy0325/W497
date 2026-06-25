package testtask

import (
	"sync"
	"testing"
	"time"

	"w497/desktop-wails/ports"

	"github.com/stretchr/testify/require"
)

func TestSnapshot_AppliesReadingsAndBuildsSample(t *testing.T) {
	var snapshot Snapshot
	now := time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC)

	snapshot.Apply(ports.Reading{DeviceID: EnvDeviceID, Timestamp: now, Fields: map[string]float64{"pressure": 101325, "temperature": 25, "humidity": 50}})
	snapshot.Apply(ports.Reading{DeviceID: PressureDeviceID, Timestamp: now, Fields: map[string]float64{"delta_p": 10}})
	snapshot.Apply(ports.Reading{DeviceID: DUTDeviceID, Timestamp: now, Fields: map[string]float64{"v_dut": 4.2}})
	snapshot.Apply(ports.Reading{DeviceID: InverterDeviceID, Timestamp: now, Fields: map[string]float64{"freq": 30}})
	snapshot.Apply(ports.Reading{DeviceID: MotionDeviceID, Timestamp: now, Fields: map[string]float64{"angle": 15}})

	current := snapshot.Current()
	require.Equal(t, 101325.0, current.EnvP)
	require.Equal(t, 25.0, current.EnvT)
	require.Equal(t, 50.0, current.EnvRH)
	require.Equal(t, 10.0, current.DeltaP)
	require.Greater(t, current.VCalc, 0.0)
	require.Equal(t, 4.2, current.VDUT)
	require.Equal(t, 30.0, current.Freq)
	require.Equal(t, 15.0, current.Angle)

	sample := snapshot.ToSample()
	require.Equal(t, current.VCalc, sample.VCalc)
	require.Equal(t, current.VDUT, sample.VDUT)
	require.Equal(t, current.Angle, sample.AngleDeg)
}

func TestSnapshot_IsRaceSafe(t *testing.T) {
	var snapshot Snapshot
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			snapshot.Apply(ports.Reading{DeviceID: PressureDeviceID, Timestamp: time.Now(), Fields: map[string]float64{"delta_p": float64(i)}})
			_ = snapshot.Current()
		}(i)
	}
	wg.Wait()
}
