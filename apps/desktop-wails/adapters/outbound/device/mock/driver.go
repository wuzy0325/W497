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
//   - 压力校验仪（cdp_calibrator）：固定 101325 Pa + 小幅噪声（仅校准用途）
//   - 压力扫描阀（pressure_scanner）：CH1 大气压 + CH2~CH16 小压力 + CH17 101325 Pa + CH18 25°C
//
// 关键设计：同一系统内所有 MockDriver 应共享同一个 Plant 实例，
// 使变频器频率变化影响差压与 DUT 读数，实现物理联动。
package mock

import (
	"context"
	"math"
	"math/rand"
	"sync"
	"time"

	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// Plant 模拟物理工厂状态。
//
// 所有 MockDriver 共享同一 Plant 实例，使五类设备状态互相联动。
// 例如：变频器写入 50Hz → Plant.freq 上升 → 差压 ΔP 增大 → DUT v_calc 增大。
type Plant struct {
	mu      sync.Mutex
	freq    float64 // 当前变频器频率
	target  float64 // 目标频率
	angle   float64 // 当前角度
	targetA float64 // 目标角度
}

// NewPlant 构造共享物理状态。
func NewPlant() *Plant {
	return &Plant{}
}

// Driver 物理仿真驱动。
type Driver struct {
	typ   ports.DeviceType
	plant *Plant
}

// New 构造 MockDriver。
//
// plant 为共享物理状态；若为 nil 则内部自动新建（便于单设备测试）。
func New(typ ports.DeviceType, plant *Plant) *Driver {
	if plant == nil {
		plant = NewPlant()
	}
	return &Driver{typ: typ, plant: plant}
}

// Connect 物理仿真无需真实连接，立即返回成功。
func (d *Driver) Connect(_ context.Context) error { return nil }

// Disconnect 物理仿真无资源需要释放。
func (d *Driver) Disconnect() error { return nil }

// ReadOnce 按设备类型返回模拟读数。
//
// 所有设备类型共享 d.plant 中的物理状态，实现联动。
func (d *Driver) ReadOnce(_ context.Context) (ports.Reading, error) {
	p := d.plant

	r := ports.Reading{Timestamp: time.Now(), Fields: map[string]float64{}}

	switch d.typ {
	case ports.DeviceTypeEnvSensor:
		// 模拟环境：101.3 kPa / 25°C / 50%RH 加小噪声
		r.Fields["pressure"] = 101325 + rand.Float64()*100
		r.Fields["temperature"] = 25 + rand.Float64()
		r.Fields["humidity"] = 50 + rand.Float64()*2

	case ports.DeviceTypePressure:
		// 差压 ΔP 与频率²成正比（系数任意取值，仅用于让 v 随 f 变化合理）
		dp := 0.5 * p.freq * p.freq * 0.01
		r.Fields["delta_p"] = dp * (1 + 0.01*(rand.Float64()-0.5))

	case ports.DeviceTypeInverter:
		// 一阶滞后逼近 target（α=0.2）
		p.freq += (p.target - p.freq) * 0.2
		r.Fields["freq"] = p.freq
		r.Fields["current"] = p.freq * 0.5
		r.Fields["output_pct"] = p.freq / 50.0 * 100
		r.Fields["running"] = boolFloat(p.target > 0)

	case ports.DeviceTypeMotion:
		// 角度一阶滞后逼近 targetA（α=0.3）
		p.angle += (p.targetA - p.angle) * 0.3
		r.Fields["angle"] = p.angle
		r.Fields["target"] = p.targetA

	case ports.DeviceTypeDUT:
		// 基于共享 freq 计算真值 v_calc，再加 ±2% 偏差
		p.mu.Lock()
		freq := p.freq
		p.mu.Unlock()
		dp := 0.5 * freq * freq * 0.01
		v := 0.0
		if dp > 0 {
			v = math.Sqrt(2 * dp / 1.2)
		}
		r.Fields["v_dut"] = v * (1 + 0.02*(rand.Float64()-0.5))

	case ports.DeviceTypeCDP:
		// 压力校验仪仿真：标准大气压 101.325 kPa = 101325 Pa + 小幅噪声
		// 与 cdp.Driver.ReadOnce 字段对齐：pressure(Pa) / unit(1=KPA) / raw_value
		raw := 101.325 + 0.01*(rand.Float64()-0.5)
		r.Fields["pressure"] = raw * 1000 // KPA → Pa
		r.Fields["unit"] = 1              // KPA 编码
		r.Fields["raw_value"] = raw

	case ports.DeviceTypePressureScanner:
		// 压力扫描阀仿真（DAQ-P-1604）：CH1 接大气（基准单位 psi，≈14.696 psi）+ 噪声，
		// CH2~CH16 压力随共享风机频率小幅变化 + 噪声，
		// CH17 标准大气压 101325 Pa，CH18 大气温度 25°C。
		p.mu.Lock()
		freq := p.freq
		p.mu.Unlock()
		baseAtmPa := 101325.0 + (rand.Float64()-0.5)*10
		// CH1 通道展示值需按 mock 基准单位（psi）表示，换算失败时置 0 兜底。
		ch1Value, ok := p1604.PaToPressure(baseAtmPa, p1604.DefaultUnit)
		if !ok {
			ch1Value = 0
		}
		for i := 0; i < p1604.NumPressureChannels; i++ {
			key := p1604.PressureFieldName(i)
			if i == p1604.ChannelEnvPressure {
				r.Fields[key] = ch1Value
				continue
			}
			base := float64(i-7)*0.01 + 0.002*freq
			r.Fields[key] = base * (1 + 0.01*(rand.Float64()-0.5))
		}
		r.Fields[p1604.FieldEnvPressure] = baseAtmPa
		r.Fields[p1604.FieldAtmPressure] = 101325 + rand.Float64()*10
		r.Fields[p1604.FieldAtmTemperature] = 25 + rand.Float64()
	}
	return r, nil
}

// WriteOnce 接收模拟命令。
//
// 支持的命令类型按设备分类：
//   - 通用：set_freq / move_to / stop（变频器/运动控制器）
//   - CDP 校验仪：zero_clear / cancel_zero / set_baud_rate（mock 模式 no-op）
func (d *Driver) WriteOnce(_ context.Context, cmd ports.Command) error {
	p := d.plant
	p.mu.Lock()
	switch cmd.Name {
	case "set_freq":
		p.target = cmd.Params["value"]
	case "move_to":
		p.targetA = cmd.Params["angle"]
	case "stop":
		p.target = 0
	case "zero_clear", "cancel_zero", "set_baud_rate":
		// CDP 命令在 mock 模式下 no-op，仅返回成功以便前端联调
	case "zero_calibrate", "set_unit":
		// 压力扫描阀（DAQ-P-1604）命令在 mock 模式下 no-op，仅返回成功以便前端联调
	}
	p.mu.Unlock()
	return nil
}

// boolFloat 把布尔值转换为 0/1 浮点数，便于统一字段表。
func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
