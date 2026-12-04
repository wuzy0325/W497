package plcinverter

import (
	"context"
	"fmt"
	"math"
	"net"
	"sync"
	"time"

	"w497/desktop-wails/ports"
)

// Driver PLC 网关变频器驱动。
//
// 实现 device.Driver 接口：
//   - Connect：建立/复用 Modbus TCP 连接（幂等，断线后自动重连）
//   - Disconnect：关闭连接
//   - ReadOnce：读状态区，解码实际频率与故障状态
//   - WriteOnce：下发 start / stop / set_freq / reset
//
// 命令契约（PLC 点表）：
//   - start   ：40001 写 1（电平保持，直到 stop）
//   - stop    ：40001 写 0
//   - set_freq：40003 写 0..5000（Hz × 100）
//   - reset   ：40004 写 1（脉冲，PLC 自行处理，无需回写 0）
//
// 现场未提供控制权申请、心跳、运行反馈等点，相关命令一律返回错误，
// 避免出现"已下发但 PLC 没有对应点"的假成功。
type Driver struct {
	cfg    Config
	logger ports.ILogger
	dial   dialFunc

	mu     sync.Mutex
	client *modbusClient
}

// StatusSnapshot PLC 状态区解码快照（只含现场实际提供的两个读点）。
type StatusSnapshot struct {
	ActualFreqHz float64 // 实际频率（Hz）
	Fault        bool    // 故障状态：40010 非 0 即为故障
	FaultStatus  uint16  // 故障状态原始值
}

// New 构造 PLC 变频器驱动（未连接状态）。
func New(cfg Config, logger ports.ILogger) *Driver {
	d := &Driver{cfg: cfg, logger: logger}
	d.dial = d.defaultDial
	return d
}

// defaultDial 建立到 PLC 的 TCP 连接。
func (d *Driver) defaultDial(ctx context.Context) (transport, error) {
	addr := fmt.Sprintf("%s:%d", d.cfg.Host, d.cfg.Port)
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", addr)
}

// Connect 建立连接（幂等，已连接时直接返回）。
func (d *Driver) Connect(ctx context.Context) error {
	_, err := d.ensure(ctx)
	return err
}

// Disconnect 断开连接。
func (d *Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client == nil {
		return nil
	}
	err := d.client.close()
	d.client = nil
	return err
}

// ensure 返回可用客户端；未连接或连接已断开时重新建立连接。
func (d *Driver) ensure(ctx context.Context) (*modbusClient, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client != nil && d.client.connected() {
		return d.client, nil
	}
	if d.client == nil {
		c := newClient(d.cfg, d.dial, d.logger)
		d.client = c
	}
	if err := d.client.dial(ctx); err != nil {
		return nil, fmt.Errorf("plcinverter: 连接失败 %s:%d: %w", d.cfg.Host, d.cfg.Port, err)
	}
	return d.client, nil
}

// ReadOnce 读取 PLC 状态区并解码。
//
// 现场只提供两个读点：实际频率（40008）与故障状态（40010）。
// 一次 FC03 连续读取覆盖两点，缺值字段不写入 Fields，
// 由上层显示"未提供"，禁止伪装成 0 或正常。
func (d *Driver) ReadOnce(ctx context.Context) (ports.Reading, error) {
	c, err := d.ensure(ctx)
	if err != nil {
		return ports.Reading{}, err
	}
	rm := d.cfg.RegisterMap
	if rm.StatusBlockCount == 0 {
		return ports.Reading{}, fmt.Errorf("plcinverter: 状态区未配置 (statusBlockCount=0)")
	}
	regs, err := c.readHoldingRegs(rm.StatusBlockAddr, rm.StatusBlockCount)
	if err != nil {
		return ports.Reading{}, fmt.Errorf("plcinverter: 读取状态区失败: %w", err)
	}
	snap, err := decodeStatus(d.cfg, regs)
	if err != nil {
		return ports.Reading{}, err
	}
	return ports.Reading{
		Timestamp: time.Now(),
		Fields:    snap.toFields(),
	}, nil
}

// WriteOnce 下发现场点表支持的命令。
//
// 支持：start / stop / set_freq / reset。
// 现场未提供控制权申请点，request_control / release_control 返回错误。
func (d *Driver) WriteOnce(ctx context.Context, cmd ports.Command) error {
	c, err := d.ensure(ctx)
	if err != nil {
		return err
	}
	rm := d.cfg.RegisterMap

	switch cmd.Name {
	case "set_freq":
		hz := cmd.Params["value"]
		if hz < 0 || hz > 50 {
			return fmt.Errorf("plcinverter: 目标频率 %.2f Hz 超出 0..50 Hz 量程", hz)
		}
		raw := uint16(math.Round(hz * d.cfg.Scaling.FreqScale))
		if err := c.writeSingleReg(rm.FreqSetpointAddr, raw); err != nil {
			return fmt.Errorf("plcinverter: 写目标频率失败: %w", err)
		}
		return nil
	case "start":
		if err := c.writeSingleReg(rm.StartStopAddr, 1); err != nil {
			return fmt.Errorf("plcinverter: 写启动请求失败: %w", err)
		}
		return nil
	case "stop":
		if err := c.writeSingleReg(rm.StartStopAddr, 0); err != nil {
			return fmt.Errorf("plcinverter: 写停止请求失败: %w", err)
		}
		return nil
	case "reset":
		if err := c.writeSingleReg(rm.ResetReqAddr, 1); err != nil {
			return fmt.Errorf("plcinverter: 写故障复位请求失败: %w", err)
		}
		return nil
	case "request_control", "release_control":
		return fmt.Errorf("plcinverter: 现场未提供控制权申请点，不支持命令 %q", cmd.Name)
	default:
		return fmt.Errorf("plcinverter: 不支持的命令 %q", cmd.Name)
	}
}

// decodeStatus 把状态区原始寄存器解码为 StatusSnapshot。
func decodeStatus(cfg Config, regs []uint16) (StatusSnapshot, error) {
	rm := cfg.RegisterMap
	get := func(off uint16) (uint16, bool) {
		if int(off) >= len(regs) {
			return 0, false
		}
		return regs[off], true
	}
	freqRaw, ok := get(rm.ActualFreqOffset)
	if !ok {
		return StatusSnapshot{}, fmt.Errorf("plcinverter: 实际频率偏移 %d 超出状态区(%d)", rm.ActualFreqOffset, len(regs))
	}
	faultRaw, ok := get(rm.FaultStatusOffset)
	if !ok {
		return StatusSnapshot{}, fmt.Errorf("plcinverter: 故障状态偏移 %d 超出状态区(%d)", rm.FaultStatusOffset, len(regs))
	}
	return StatusSnapshot{
		ActualFreqHz: float64(freqRaw) / cfg.Scaling.FreqScale,
		Fault:        faultRaw != 0,
		FaultStatus:  faultRaw,
	}, nil
}

// toFields 把状态快照转换为 ports.Reading.Fields。
//
// 只输出现场实际提供的字段：freq / fault。
// 电流、输出百分比、运行状态、运行许可、急停、联锁等现场未提供，
// 不得在此伪造为 0 或正常值。
func (s StatusSnapshot) toFields() map[string]float64 {
	return map[string]float64{
		"freq":  s.ActualFreqHz,
		"fault": boolFloat(s.Fault),
	}
}

// boolFloat 布尔 → 0/1 浮点。
func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
