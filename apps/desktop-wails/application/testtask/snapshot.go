package testtask

import (
	"sync"
	"time"

	"w497/desktop-wails/core/physics"
	domaintest "w497/desktop-wails/core/test"
	"w497/desktop-wails/core/units"
	"w497/desktop-wails/ports"
)

type Snapshot struct {
	mu sync.RWMutex

	EnvP      float64
	EnvT      float64
	EnvRH     float64
	DeltaP    float64
	VCalc     float64
	VDUT      float64
	Freq      float64
	Angle     float64
	UpdatedAt time.Time
}

type SnapshotValue struct {
	EnvP      float64
	EnvT      float64
	EnvRH     float64
	DeltaP    float64
	VCalc     float64
	VDUT      float64
	Freq      float64
	Angle     float64
	UpdatedAt time.Time
}

func (s *Snapshot) Apply(r ports.Reading) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Timestamp.IsZero() {
		r.Timestamp = time.Now()
	}
	for key, value := range r.Fields {
		switch key {
		case "pressure":
			s.EnvP = value
		case "temperature":
			s.EnvT = value
		case "humidity":
			s.EnvRH = value
		case "delta_p":
			s.DeltaP = value
		case "v_dut":
			s.VDUT = value
		case "freq":
			s.Freq = value
		case "angle":
			s.Angle = value
		}
	}
	if s.EnvP == 0 {
		s.EnvP = 101325
	}
	if s.EnvT == 0 {
		s.EnvT = 25
	}
	if s.EnvRH == 0 {
		s.EnvRH = 50
	}
	rho := physics.AirDensity(units.Pressure(s.EnvP), units.Temperature(s.EnvT), units.Humidity(s.EnvRH))
	s.VCalc = float64(physics.VelocityFromDeltaP(units.Pressure(s.DeltaP), rho))
	s.UpdatedAt = r.Timestamp
}

func (s *Snapshot) Current() SnapshotValue {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return SnapshotValue{EnvP: s.EnvP, EnvT: s.EnvT, EnvRH: s.EnvRH, DeltaP: s.DeltaP, VCalc: s.VCalc, VDUT: s.VDUT, Freq: s.Freq, Angle: s.Angle, UpdatedAt: s.UpdatedAt}
}

func (s *Snapshot) ToSample() domaintest.Sample {
	cur := s.Current()
	ts := cur.UpdatedAt
	if ts.IsZero() {
		ts = time.Now()
	}
	return domaintest.Sample{Timestamp: ts, DeltaP: cur.DeltaP, VCalc: cur.VCalc, VDUT: cur.VDUT, EnvP: cur.EnvP, EnvT: cur.EnvT, EnvRH: cur.EnvRH, AngleDeg: cur.Angle}
}
