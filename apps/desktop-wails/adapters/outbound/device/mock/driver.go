// Package mock 提供 W497 系统的设备物理仿真驱动。
//
// 用途：
//   - 无硬件状态下联调前端、PID 闭环、测试编排
//   - 持续集成中跑端到端测试
//
// 物理仿真模型（简化）：
//   - 环境传感器：固定 P/T/RH + 小幅噪声
//   - 差压传感器：ΔP ∝ 模拟变频频率²（满足 v ∝ f）
//   - 变频器：写命令设定 target，ReadOnce 时一阶滞后逼近 target
//   - 运动控制器：写命令设定 targetAngle，一阶滞后逼近
//   - DUT：根据共享差压计算真值 v_calc，再加 ±2% 偏差
//
// 注意：所有 DeviceType 共享同一个 Driver 实例的状态（freq/angle），
// 故同一系统内仅启动一组 MockDriver 即可获得相互联动的物理表现；
// 多组实例会得到独立内部状态，互不影响。
package mock

import (
	"context"
	"math"
	"math/rand"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Driver 物理仿真驱动。
type Driver struct {
	typ ports.DeviceType
	mu  sync.Mutex

	// 内部状态
	freq    float64 // 当前变频器频率
	target  float64 // 目标频率
	angle   float64 // 当前角度
	targetA float64 // 目标角度
}

// New 构造 MockDriver。
func New(typ ports.DeviceType) *Driver {
	return &Driver{typ: typ}
}

// Connect 物理仿真无需真实连接，立即返回成功。
func (d *Driver) Connect(_ context.Context) error { return nil }

// Disconnect 物理仿真无资源需要释放。
func (d *Driver) Disconnect() error { return nil }

// ReadOnce 按设备类型返回模拟读数。
func (d *Driver) ReadOnce(_ context.Context) (ports.Reading, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	r := ports.Reading{Timestamp: time.Now(), Fields: map[string]float64{}}

	switch d.typ {
	case ports.DeviceTypeEnvSensor:
		// 模拟环境：101.3 kPa / 25°C / 50%RH 加小噪声
		r.Fields["pressure"] = 101325 + rand.Float64()*100
		r.Fields["temperature"] = 25 + rand.Float64()
		r.Fields["humidity"] = 50 + rand.Float64()*2

	case ports.DeviceTypePressure:
		// 差压 ΔP 与频率²成正比（系数任意取值，仅用于让 v 随 f 变化合理）
		dp := 0.5 * d.freq * d.freq * 0.01
		r.Fields["delta_p"] = dp * (1 + 0.01*(rand.Float64()-0.5))

	case ports.DeviceTypeInverter:
		// 一阶滞后逼近 target（α=0.2）
		d.freq += (d.target - d.freq) * 0.2
		r.Fields["freq"] = d.freq
		r.Fields["current"] = d.freq * 0.5
		r.Fields["output_pct"] = d.freq / 50.0 * 100
		r.Fields["running"] = boolFloat(d.target > 0)

	case ports.DeviceTypeMotion:
		// 角度一阶滞后逼近 targetA（α=0.3）
		d.angle += (d.targetA - d.angle) * 0.3
		r.Fields["angle"] = d.angle
		r.Fields["target"] = d.targetA

	case ports.DeviceTypeDUT:
		// 基于共享 freq 计算真值 v_calc，再加 ±2% 偏差
		dp := 0.5 * d.freq * d.freq * 0.01
		v := 0.0
		if dp > 0 {
			v = math.Sqrt(2 * dp / 1.2)
		}
		r.Fields["v_dut"] = v * (1 + 0.02*(rand.Float64()-0.5))
	}
	return r, nil
}

// WriteOnce 接收模拟命令。
func (d *Driver) WriteOnce(_ context.Context, cmd ports.Command) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch cmd.Name {
	case "set_freq":
		d.target = cmd.Params["value"]
	case "move_to":
		d.targetA = cmd.Params["angle"]
	case "stop":
		d.target = 0
	}
	return nil
}

// boolFloat 把布尔值转换为 0/1 浮点数，便于统一字段表。
func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
