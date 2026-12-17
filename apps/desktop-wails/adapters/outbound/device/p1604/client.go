package p1604

import (
	"context"
	"fmt"
	"math"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	// handshakeWatchdogTimeout 握手阶段的硬兜底超时（Windows 上 SetDeadline 可能失效）。
	handshakeWatchdogTimeout = 4 * time.Second
	// commandWatchdogMargin 命令 watchdog 相对软超时的额外余量。
	commandWatchdogMargin = 3 * time.Second
)

// client 负责单个 DAQ-P-1604 设备的一次 TCP 会话。
//
// 生命周期：
//   - newClient：TCP 拨号 → w1601 启用长度前缀 → u01101 同步硬件压力单位 →
//     c 00 / c 05 / c 01 启动 0810 数据流 → 启动后台 readLoop
//   - readLoop：持续读取数据流帧并缓存最新快照；遇到 ASCII 响应帧时投递给
//     等待中的命令（如置零 h / 修改单位 v01101）
//   - 带响应的命令通过 pending 通道协调，保证 readLoop 独占 conn 读取，
//     避免请求-响应式命令与数据流读取竞争同一 conn
//   - Close：停止 readLoop → 尽力发送 c 02 1 停止数据流 → 关闭 TCP 连接
type client struct {
	conn     net.Conn
	reader   *frameReader
	periodMs int

	// unit 当前压力单位（连接握手时以硬件 u01101 为准；写单位系数成功后更新）。
	// unitConfirmed 表示 unit 是否已由硬件确认（握手同步成功或写单位系数成功）；
	// 握手单位同步软失败并回退配置单位时为 false。
	unitMu        sync.RWMutex
	unit          string
	unitConfirmed bool

	// cmdMu 串行化带响应的命令（置零/改单位），避免响应错位。
	cmdMu     sync.Mutex
	pendingMu sync.Mutex
	pending   chan []byte

	// latest 最新数据流快照。
	latestMu sync.RWMutex
	latest   *Snapshot

	// fatal 后台读循环检测到的连接级错误。
	fatalMu  sync.Mutex
	fatalErr error

	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
	notify    chan struct{}
}

// newClient 建立 TCP 连接、完成协议握手并启动数据流读取。
//
// 失败时保证已打开的 TCP 连接被关闭，不泄漏资源。
func newClient(ctx context.Context, cfg Config) (*client, error) {
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))

	dialer := &net.Dialer{Timeout: connectTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("p1604: 连接 %s 失败: %w", address, err)
	}

	// 启用 TCP keepalive：物理拔网线时内核可感知半开连接（非采集期兜底）。
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(keepAlivePeriod)
	}

	periodMs := cfg.SamplePeriodMs
	if periodMs < MinSamplePeriodMs {
		periodMs = MinSamplePeriodMs
	}
	if periodMs > MaxSamplePeriodMs {
		periodMs = MaxSamplePeriodMs
	}

	unit := cfg.Unit
	if normalized, ok := NormalizeUnit(unit); ok {
		unit = normalized
	} else {
		unit = DefaultUnit
	}

	c := &client{
		conn:     conn,
		reader:   newFrameReader(conn),
		periodMs: periodMs,
		unit:     unit,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
		notify:   make(chan struct{}, 1),
	}

	if err := c.handshake(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}

	go c.readLoop()
	return c, nil
}

// handshake 执行连接后的协议握手与数据流启动，并挂接握手阶段 watchdog。
func (c *client) handshake(ctx context.Context) error {
	stopWatchdog := watchdogClose(c.conn, handshakeWatchdogTimeout)
	err := c.handshakeSteps(ctx)
	if !stopWatchdog() {
		return fmt.Errorf("p1604: 握手超时（%s），连接已关闭", handshakeWatchdogTimeout)
	}
	return err
}

// handshakeSteps 按固定顺序执行握手命令：
// w1601（必须首个）→ u01101（尽力同步硬件单位）→ c 00 → c 05 → c 01。
// 所有命令均以纯 ASCII 发送，不带换行符。
func (c *client) handshakeSteps(ctx context.Context) error {
	// 1) w1601 启用 2 字节大端长度前缀模式
	if err := c.sendDirect(ctx, cmdEnableLengthPrefix, commandTimeout); err != nil {
		return fmt.Errorf("p1604: 发送 w1601 失败: %w", err)
	}
	payload, err := c.readFrameTimeout(ctx, commandTimeout)
	if err != nil {
		return fmt.Errorf("p1604: 读取 w1601 响应失败: %w", err)
	}
	if err := parseACK(payload); err != nil {
		return fmt.Errorf("p1604: 启用长度前缀失败: %w", err)
	}

	// 2) u01101 读取硬件 EU 系数并同步压力单位（硬件是数据源，以硬件为准）。
	// 设备拒绝（Nxx）/解析异常/未知系数属于软失败：保留配置的期望单位，不阻塞连接流程；
	// 仅读写 I/O 错误中止握手（连接不可信，迟到响应会污染后续命令）。
	unit, ok, ioErr := c.syncUnitFromHardware(ctx)
	if ioErr != nil {
		return fmt.Errorf("p1604: 读取 u01101 响应失败: %w", ioErr)
	}
	if ok {
		c.setUnit(unit)
	}

	// 3) 启动数据流：c 00（周期/大端 float/连续）→ c 05（0810 压力+大气压+温度）→ c 01（启动）
	commands := []string{
		fmt.Sprintf("c 00 1 FFFF 1 %d 7 0", c.periodMs),
		fmt.Sprintf("c 05 1 %s", streamContentMask),
		"c 01 1",
	}
	for _, cmd := range commands {
		if err := c.sendDirect(ctx, cmd, commandTimeout); err != nil {
			return fmt.Errorf("p1604: 发送命令 %q 失败: %w", cmd, err)
		}
		payload, err := c.readFrameTimeout(ctx, commandTimeout)
		if err != nil {
			return fmt.Errorf("p1604: 读取命令 %q 响应失败: %w", cmd, err)
		}
		if err := parseACK(payload); err != nil {
			return fmt.Errorf("p1604: 启动数据流失败（%s）: %w", cmd, err)
		}
	}
	return nil
}

// syncUnitFromHardware 读取硬件 EU 系数并反查标准单位。
//
// 返回值：
//   - unit  ：匹配到的标准单位（ok=true 时有效）
//   - ok    ：是否成功识别硬件单位
//   - ioErr ：仅读写 I/O 错误时非 nil；设备拒绝/解析失败/未知系数返回软失败（ok=false, ioErr=nil）
func (c *client) syncUnitFromHardware(ctx context.Context) (string, bool, error) {
	if err := c.sendDirect(ctx, cmdReadUnitCoeff, commandTimeout); err != nil {
		return "", false, err
	}
	payload, err := c.readFrameTimeout(ctx, commandTimeout)
	if err != nil {
		return "", false, err
	}
	coeff, err := parseUnitCoefficient(payload)
	if err != nil {
		return "", false, nil
	}
	unit, ok := MatchUnitByCoefficient(coeff)
	if !ok {
		return "", false, nil
	}
	return unit, true, nil
}

// commandWithResponse 发送命令并等待 readLoop 路由回来的 ASCII 响应帧。
//
// 命令串行执行（cmdMu）；写失败、上下文取消或等待超时视为连接不可信，
// 标记 fatal 让上层重连。watchdog 在软超时之外提供硬兜底。
func (c *client) commandWithResponse(ctx context.Context, cmd string, timeout time.Duration) ([]byte, error) {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	if err := c.FatalErr(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("p1604: 命令 %q 取消: %w", cmd, err)
	}

	respCh := make(chan []byte, 1)
	c.pendingMu.Lock()
	c.pending = respCh
	c.pendingMu.Unlock()
	defer func() {
		c.pendingMu.Lock()
		if c.pending == respCh {
			c.pending = nil
		}
		c.pendingMu.Unlock()
	}()

	stopWatchdog := watchdogClose(c.conn, timeout+commandWatchdogMargin)
	defer func() {
		if !stopWatchdog() {
			c.setFatal(fmt.Errorf("p1604: 命令 %q watchdog 触发，连接已关闭", cmd))
		}
	}()

	if err := c.sendDirect(ctx, cmd, timeout); err != nil {
		sendErr := fmt.Errorf("p1604: 发送命令 %q 失败: %w", cmd, err)
		c.setFatal(sendErr)
		return nil, sendErr
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case resp := <-respCh:
		return resp, nil
	case <-timer.C:
		timeoutErr := fmt.Errorf("p1604: 等待命令 %q 响应超时（%s）", cmd, timeout)
		c.setFatal(timeoutErr)
		return nil, timeoutErr
	case <-ctx.Done():
		ctxErr := fmt.Errorf("p1604: 等待命令 %q 响应取消: %w", cmd, ctx.Err())
		c.setFatal(ctxErr)
		return nil, ctxErr
	case <-c.doneCh:
		if err := c.FatalErr(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("p1604: 等待命令 %q 响应时连接已关闭", cmd)
	}
}

// ZeroCalibrate 执行全部 16 路压力通道的零点校准（h 命令）。
//
// 响应为 16 个空格分隔的零位系数；失败响应 Nxx 属软错误（连接保留）。
// 注意：执行前被测通道必须处于零压状态；h 仅更新设备内存零点（参考 WISPA）。
func (c *client) ZeroCalibrate(ctx context.Context) ([]float64, error) {
	resp, err := c.commandWithResponse(ctx, cmdZeroCalibration, zeroCalibrationTimeout)
	if err != nil {
		return nil, err
	}
	return parseZeroResponse(resp)
}

// WriteUnitCoefficient 写入硬件 EU 压力转换系数（v01101 命令）。
//
// 设备返回 A 视为成功，并按相对容差反查标准单位更新本地单位；
// 返回 Nxx 时透传错误、单位保持不变。
func (c *client) WriteUnitCoefficient(ctx context.Context, coeff float64) error {
	if math.IsNaN(coeff) || math.IsInf(coeff, 0) || coeff <= 0 {
		return fmt.Errorf("p1604: 非法 EU 系数 %v", coeff)
	}
	cmd := fmt.Sprintf(cmdWriteUnitCoeffFmt, coeff)
	resp, err := c.commandWithResponse(ctx, cmd, commandTimeout)
	if err != nil {
		return err
	}
	if err := parseACK(resp); err != nil {
		return fmt.Errorf("p1604: 设置压力单位失败: %w", err)
	}
	if unit, ok := MatchUnitByCoefficient(coeff); ok {
		c.setUnit(unit)
	}
	return nil
}

// ReadLatest 返回最新数据流快照；尚无数据时阻塞等待，直到收到首帧、ctx 超时或连接失效。
func (c *client) ReadLatest(ctx context.Context) (Snapshot, error) {
	for {
		if err := c.FatalErr(); err != nil {
			return Snapshot{}, err
		}
		if snapshot, ok := c.LatestSnapshot(); ok {
			return snapshot, nil
		}
		select {
		case <-ctx.Done():
			return Snapshot{}, fmt.Errorf("p1604: 等待数据帧超时: %w", ctx.Err())
		case <-c.notify:
		case <-c.stopCh:
			return Snapshot{}, fmt.Errorf("p1604: 连接已关闭")
		case <-c.doneCh:
			if err := c.FatalErr(); err != nil {
				return Snapshot{}, err
			}
			return Snapshot{}, fmt.Errorf("p1604: 连接已关闭")
		}
	}
}

// LatestSnapshot 返回最新快照的副本（不阻塞）。
func (c *client) LatestSnapshot() (Snapshot, bool) {
	c.latestMu.RLock()
	latest := c.latest
	c.latestMu.RUnlock()
	if latest == nil {
		return Snapshot{}, false
	}
	values := make([]float64, len(latest.Values))
	copy(values, latest.Values)
	return Snapshot{
		Timestamp:     latest.Timestamp,
		Values:        values,
		Unit:          latest.Unit,
		UnitConfirmed: latest.UnitConfirmed,
	}, true
}

// Unit 返回当前压力单位。
func (c *client) Unit() string {
	c.unitMu.RLock()
	defer c.unitMu.RUnlock()
	return c.unit
}

// UnitState 返回当前压力单位及是否已由硬件确认。
func (c *client) UnitState() (string, bool) {
	c.unitMu.RLock()
	defer c.unitMu.RUnlock()
	return c.unit, c.unitConfirmed
}

// setUnit 写入已确认的压力单位（仅由握手硬件同步或写单位系数成功路径调用）。
func (c *client) setUnit(unit string) {
	c.unitMu.Lock()
	c.unit = unit
	c.unitConfirmed = true
	c.unitMu.Unlock()
}

// Close 停止数据流并关闭 TCP 连接。幂等安全。
func (c *client) Close(ctx context.Context) error {
	c.closeOnce.Do(func() { close(c.stopCh) })

	// 等待 readLoop 退出（单次读超时 200ms，留足余量），同时尊重 ctx 取消
	deadline := effectiveDeadline(ctx, readTimeout+500*time.Millisecond)
	timer := time.NewTimer(time.Until(deadline))
	select {
	case <-c.doneCh:
	case <-timer.C:
	case <-ctx.Done():
	}
	timer.Stop()

	// 尽力发送 c 02 1 停止设备数据流；失败忽略，随后关闭连接
	if c.FatalErr() == nil {
		stopWatchdog := watchdogClose(c.conn, time.Second)
		_ = c.sendDirect(ctx, cmdStopStream, 500*time.Millisecond)
		stopWatchdog()
	}
	return c.conn.Close()
}
