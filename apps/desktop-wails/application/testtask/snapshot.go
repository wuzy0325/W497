package testtask

import (
	"math"
	"sync"
	"time"

	domaintest "w497/desktop-wails/core/test"
	corephysics "w497/desktop-wails/core/physics"
	"w497/desktop-wails/core/units"
	"w497/desktop-wails/ports"
)

// Snapshot 实时读数聚合器。
//
// 通过 Apply 方法接收各设备的 Readings 并维护最新快照值，
// 供 Runner 在稳态判断、采样和 PID 控制时使用。
//
// 线程安全：内部 sync.RWMutex 保护。
type Snapshot struct {
	mu  sync.RWMutex
	env struct {
		p  float64
		t  float64
		rh float64
	}
	deltaP    float64
	vCalc     float64
	vDUT      float64
	freq      float64
	angle     float64
	updatedAt time.Time
}

// Apply 根据设备类型解析 Reading 并更新对应字段。
func (s *Snapshot) Apply(r ports.Reading) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.updatedAt = time.Now()

	switch {
	case r.Fields == nil:
		return
	case containsKey(r.Fields, "pressure") && containsKey(r.Fields, "temperature"):
		s.env.p = r.Fields["pressure"]
		s.env.t = r.Fields["temperature"]
		s.env.rh = r.Fields["humidity"]
	case containsKey(r.Fields, "delta_p"):
		s.deltaP = r.Fields["delta_p"]
		s.vCalc = calcVelocity(s.deltaP, s.env.p, s.env.t, s.env.rh)
	case containsKey(r.Fields, "freq"):
		s.freq = r.Fields["freq"]
	case containsKey(r.Fields, "angle"):
		s.angle = r.Fields["angle"]
	case containsKey(r.Fields, "v_dut"):
		s.vDUT = r.Fields["v_dut"]
	}
}

// Current 返回当前快照的副本。
func (s *Snapshot) Current() SnapshotValue {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return SnapshotValue{
		EnvP:      s.env.p,
		EnvT:      s.env.t,
		EnvRH:     s.env.rh,
		DeltaP:    s.deltaP,
		VCalc:     s.vCalc,
		VDUT:      s.vDUT,
		Freq:      s.freq,
		Angle:     s.angle,
		UpdatedAt: s.updatedAt,
	}
}

// ToSample 将当前快照转换为领域采样数据。
func (s *Snapshot) ToSample() domaintest.Sample {
	cur := s.Current()
	return domaintest.Sample{
		Timestamp: cur.UpdatedAt,
		DeltaP:    cur.DeltaP,
		VCalc:     cur.VCalc,
		VDUT:      cur.VDUT,
		EnvP:      cur.EnvP,
		EnvT:      cur.EnvT,
		EnvRH:     cur.EnvRH,
		AngleDeg:  cur.Angle,
	}
}

// SnapshotValue 快照值的不可变副本。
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

// calcVelocity 根据差压和环境参数计算风速。
// 使用 core/physics 包中的 AirDensity 和 VelocityFromDeltaP。
func calcVelocity(deltaP, envP, envT, envRH float64) float64 {
	if deltaP <= 0 {
		return 0
	}
	rho := corephysics.AirDensity(units.Pressure(envP), units.Temperature(envT), units.Humidity(envRH))
	v := corephysics.VelocityFromDeltaP(units.Pressure(deltaP), rho)
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	return float64(v)
}

func containsKey(m map[string]float64, k string) bool {
	_, ok := m[k]
	return ok
}
