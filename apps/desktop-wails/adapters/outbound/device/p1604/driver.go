package p1604

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Config DAQ-P-1604 压力扫描阀 TCP 连接参数。
type Config struct {
	Host           string // 设备 IP，默认 192.168.3.101
	Port           int    // TCP 端口，默认 9000
	SamplePeriodMs int    // 数据流采样周期（毫秒），默认 100（10Hz），范围 10..1000
	Unit           string // 期望压力单位（默认 psi；连接后以硬件 EU 系数同步结果为准）
}

// DefaultConfig 返回出厂默认配置。
func DefaultConfig() Config {
	return Config{
		Host:           DefaultHost,
		Port:           DefaultPort,
		SamplePeriodMs: DefaultSamplePeriodMs,
		Unit:           DefaultUnit,
	}
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数。
//
// 支持的 Options 键（均可选，缺省使用出厂默认值）：
//   - host           ：设备 IP，默认 192.168.3.101
//   - port           ：TCP 端口，默认 9000
//   - samplePeriodMs ：数据流采样周期（毫秒），默认 100，超出 10..1000 会被钳制
//   - unit           ：压力单位（psi/Pa/kPa/MPa/kgf/cm²），默认 psi
//
// port 非数字或越界、samplePeriodMs 非数字、unit 不支持时返回错误。
func ParseConfig(opts map[string]string) (Config, error) {
	cfg := DefaultConfig()

	if v := strings.TrimSpace(opts["host"]); v != "" {
		cfg.Host = v
	}

	if v := strings.TrimSpace(opts["port"]); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("p1604: 非法的 port %q: %w", v, err)
		}
		if port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("p1604: port 需在 1..65535 范围内，当前 %d", port)
		}
		cfg.Port = port
	}

	if v := strings.TrimSpace(opts["samplePeriodMs"]); v != "" {
		period, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("p1604: 非法的 samplePeriodMs %q: %w", v, err)
		}
		if period < MinSamplePeriodMs {
			period = MinSamplePeriodMs
		}
		if period > MaxSamplePeriodMs {
			period = MaxSamplePeriodMs
		}
		cfg.SamplePeriodMs = period
	}

	if v := strings.TrimSpace(opts["unit"]); v != "" {
		unit, ok := NormalizeUnit(v)
		if !ok {
			return Config{}, fmt.Errorf("p1604: 不支持的压力单位 %q（支持: %s）",
				v, strings.Join(SupportedUnits(), "/"))
		}
		cfg.Unit = unit
	}

	return cfg, nil
}

// Snapshot 单帧 DAQ-P-1604 数据快照。
type Snapshot struct {
	Timestamp time.Time
	// Values 长度 18：CH1~CH16 压力（当前压力单位）、CH17 大气压（Pa）、CH18 大气温（°C）。
	Values []float64
	// Unit CH1~CH16 当前压力单位（连接后由硬件 EU 系数同步）。
	Unit string
	// UnitConfirmed 当前压力单位是否已由硬件 EU 系数确认；
	// 握手单位同步软失败而回退配置单位时为 false，此时不得据此换算大气压。
	UnitConfirmed bool
}

// Driver DAQ-P-1604 驱动，实现 device.Driver 接口。
//
// 通过组合 *client 完成 TCP 会话与数据流采集；连接成功后后台 readLoop 持续
// 推送最新快照，BaseDevice.readLoop 按采样率调用 ReadOnce 时直接返回最新快照。
type Driver struct {
	cfg Config

	mu     sync.Mutex
	client *client
}

// New 构造驱动。仅初始化结构，不建立 TCP 连接（由 Connect 触发）。
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg}
}

// Connect 建立 TCP 连接，完成 w1601/u01101 握手并启动数据流采集。幂等。
func (d *Driver) Connect(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client != nil {
		return nil
	}
	c, err := newClient(ctx, d.cfg)
	if err != nil {
		return err
	}
	d.client = c
	return nil
}

// Disconnect 停止数据流并关闭 TCP 连接。幂等。
//
// device.Driver 接口未携带 ctx，此处使用 2 秒有界 context 控制关闭等待与停止流命令。
func (d *Driver) Disconnect() error {
	d.mu.Lock()
	c := d.client
	d.client = nil
	d.mu.Unlock()
	if c == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return c.Close(ctx)
}

// ReadOnce 返回最新一帧数据流快照并映射为 ports.Reading。
//
// 字段映射（Fields）：
//   - ch1..ch16       ：CH1~CH16 压力值（当前压力单位）
//   - atm_pressure    ：CH17 大气压力（Pa）
//   - atm_temperature ：CH18 大气温度（°C）
//   - env_pressure    ：主仪表盘大气压（Pa），取 CH1 按当前单位换算
//
// 尚无数据帧时会等待首帧到达（受 ctx 控制）；连接失效时返回后台读循环的错误。
func (d *Driver) ReadOnce(ctx context.Context) (ports.Reading, error) {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return ports.Reading{}, fmt.Errorf("p1604: 未连接")
	}
	snapshot, err := c.ReadLatest(ctx)
	if err != nil {
		return ports.Reading{}, err
	}
	return readingFromSnapshot(snapshot), nil
}

// readingFromSnapshot 把快照映射为统一 Reading 字段表。
//
// 除 18 路通道字段外，单位已由硬件确认时追加 env_pressure（Pa）= CH1 压力值换算结果，
// 供 WebSocket metric.update 推送主仪表盘大气压；单位未确认时省略该字段，
// 避免按回退的配置单位发布错误的大气压。
func readingFromSnapshot(snapshot Snapshot) ports.Reading {
	fields := FieldsFromValues(snapshot.Values)
	if snapshot.UnitConfirmed {
		if pa, ok := EnvPressurePa(snapshot.Values, snapshot.Unit); ok {
			fields[FieldEnvPressure] = pa
		}
	}
	return ports.Reading{
		Timestamp: snapshot.Timestamp,
		Fields:    fields,
	}
}

// WriteOnce 路由命令到底层 client。
//
// 支持的命令：
//   - zero_calibrate ：全部 16 路压力通道零点校准（h 命令）
//   - set_unit       ：切换压力单位，Params["coefficient"] 必填（EU 系数）
//     （协议层按系数写入 v01101，驱动按相对容差反查标准单位并更新本地单位）
func (d *Driver) WriteOnce(ctx context.Context, cmd ports.Command) error {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return fmt.Errorf("p1604: 未连接")
	}

	switch cmd.Name {
	case "zero_calibrate":
		_, err := c.ZeroCalibrate(ctx)
		return err
	case "set_unit":
		coeff, ok := cmd.Params["coefficient"]
		if !ok {
			return fmt.Errorf("p1604: set_unit 缺少 coefficient 参数")
		}
		if math.IsNaN(coeff) || math.IsInf(coeff, 0) || coeff <= 0 {
			return fmt.Errorf("p1604: 非法压力单位系数 %v", coeff)
		}
		return c.WriteUnitCoefficient(ctx, coeff)
	default:
		return fmt.Errorf("p1604: 不支持的命令 %q", cmd.Name)
	}
}

// Snapshot 返回最新数据流快照（不阻塞）；尚未收到数据帧时 ok=false。
//
// 供上层 Service 做协议级查询，不属于 device.Driver 通用接口。
func (d *Driver) Snapshot() (Snapshot, bool) {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c == nil {
		return Snapshot{}, false
	}
	return c.LatestSnapshot()
}

// Unit 返回当前压力单位；未连接时返回配置的期望单位（已规范化，默认 psi）。
func (d *Driver) Unit() string {
	d.mu.Lock()
	c := d.client
	d.mu.Unlock()
	if c != nil {
		return c.Unit()
	}
	if unit, ok := NormalizeUnit(d.cfg.Unit); ok {
		return unit
	}
	return DefaultUnit
}
