package testtask

import (
	"context"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

type fakeDevice struct {
	id       string
	typ      ports.DeviceType
	mu       sync.Mutex
	readings chan ports.Reading
	fields   map[string]float64
	writes   []ports.Command
}

func newFakeDevice(id string, typ ports.DeviceType, fields map[string]float64) *fakeDevice {
	return &fakeDevice{id: id, typ: typ, readings: make(chan ports.Reading, 32), fields: fields}
}

func newFakeDevices() map[string]ports.IDevice {
	return map[string]ports.IDevice{
		EnvDeviceID:      newFakeDevice(EnvDeviceID, ports.DeviceTypeEnvSensor, map[string]float64{"pressure": 101325, "temperature": 25, "humidity": 50}),
		PressureDeviceID: newFakeDevice(PressureDeviceID, ports.DeviceTypePressure, map[string]float64{"delta_p": 1}),
		InverterDeviceID: newFakeDevice(InverterDeviceID, ports.DeviceTypeInverter, map[string]float64{"freq": 0}),
		MotionDeviceID:   newFakeDevice(MotionDeviceID, ports.DeviceTypeMotion, map[string]float64{"angle": 0}),
		DUTDeviceID:      newFakeDevice(DUTDeviceID, ports.DeviceTypeDUT, map[string]float64{"v_dut": 1.05}),
	}
}

func (d *fakeDevice) ID() string                      { return d.id }
func (d *fakeDevice) Type() ports.DeviceType          { return d.typ }
func (d *fakeDevice) Open(context.Context) error      { return nil }
func (d *fakeDevice) Close() error                    { return nil }
func (d *fakeDevice) Status() ports.DeviceStatus      { return ports.StatusOnline }
func (d *fakeDevice) Subscribe() <-chan ports.Reading { return d.readings }

func (d *fakeDevice) Read(context.Context) (ports.Reading, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	fields := make(map[string]float64, len(d.fields))
	for k, v := range d.fields {
		fields[k] = v
	}
	return ports.Reading{DeviceID: d.id, Timestamp: time.Now(), Fields: fields}, nil
}

func (d *fakeDevice) Write(_ context.Context, cmd ports.Command) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.writes = append(d.writes, cmd)
	if cmd.Name == "move_to" {
		d.fields["angle"] = cmd.Params["angle"]
	}
	if cmd.Name == "set_freq" {
		d.fields["freq"] = cmd.Params["value"]
	}
	if cmd.Name == "stop" {
		d.fields["freq"] = 0
	}
	return nil
}

func (d *fakeDevice) writeCount(name string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	count := 0
	for _, cmd := range d.writes {
		if cmd.Name == name {
			count++
		}
	}
	return count
}
