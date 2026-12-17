package p1604

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"w497/desktop-wails/ports"
)

// fakeDevice 是测试用本地 TCP 设备模拟器，实现 DAQ-P-1604 的 w1601 长度前缀模式。
type fakeDevice struct {
	listener net.Listener
	port     int

	mu           sync.Mutex
	commands     []string
	unitCoeff    string // u01101 返回的 EU 系数
	zeroResponse string // h 返回的成功响应
	rejectPrefix string // 非空时 w1601 返回该错误码（如 N03）
	stopReceived bool
	lastUnitCmd  string

	streamStop chan struct{}
	streamOnce sync.Once
}

func startFakeDevice(t *testing.T) *fakeDevice {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	zeroFields := make([]string, NumPressureChannels)
	for i := range zeroFields {
		zeroFields[i] = fmt.Sprintf("0.%03d", i)
	}
	d := &fakeDevice{
		listener:     ln,
		port:         port,
		unitCoeff:    "1.000000",
		zeroResponse: strings.Join(zeroFields, " "),
		streamStop:   make(chan struct{}),
	}
	go d.acceptLoop()
	t.Cleanup(func() {
		d.streamOnce.Do(func() { close(d.streamStop) })
		_ = ln.Close()
	})
	return d
}

func (d *fakeDevice) acceptLoop() {
	for {
		conn, err := d.listener.Accept()
		if err != nil {
			return
		}
		go d.handleConn(conn)
	}
}

func (d *fakeDevice) commandsSnapshot() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.commands...)
}

func (d *fakeDevice) handleConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	var writeMu sync.Mutex
	writeFrame := func(payload []byte) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_, _ = conn.Write(encodeFrame(payload))
	}

	// 客户端严格按"发一条命令 → 等一条响应"串行交互，每次 conn.Read 即一条完整命令。
	buf := make([]byte, 512)
	for {
		n, err := conn.Read(buf)
		if err != nil || n == 0 {
			return
		}
		cmd := strings.TrimSpace(string(buf[:n]))

		d.mu.Lock()
		d.commands = append(d.commands, cmd)
		d.mu.Unlock()

		switch {
		case strings.HasPrefix(cmd, "w1601"):
			if d.rejectPrefix != "" {
				writeFrame([]byte(d.rejectPrefix))
			} else {
				writeFrame([]byte("A"))
			}
		case strings.HasPrefix(cmd, "u01101"):
			writeFrame([]byte(d.unitCoeff))
		case strings.HasPrefix(cmd, "v01101"):
			d.mu.Lock()
			d.lastUnitCmd = cmd
			d.mu.Unlock()
			writeFrame([]byte("A"))
		case strings.HasPrefix(cmd, "c 00"), strings.HasPrefix(cmd, "c 05"):
			writeFrame([]byte("A"))
		case cmd == "c 01 1":
			writeFrame([]byte("A"))
			d.startStream(conn, &writeMu)
		case cmd == "c 02 1":
			d.mu.Lock()
			d.stopReceived = true
			d.mu.Unlock()
			writeFrame([]byte("A"))
		case cmd == "h":
			writeFrame([]byte(d.zeroResponse))
		default:
			writeFrame([]byte("N01"))
		}
	}
}

func (d *fakeDevice) startStream(conn net.Conn, writeMu *sync.Mutex) {
	go func() {
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		seq := 0
		for {
			select {
			case <-d.streamStop:
				return
			case <-ticker.C:
				// 正序目标值：CH1=1, CH2=2, ..., CH16=16；CH17=101325；CH18=25.5
				values := make([]float64, NumChannels)
				for i := 0; i < NumPressureChannels; i++ {
					values[i] = float64(i + 1)
				}
				values[ChannelAtmPressure] = 101325
				values[ChannelAtmTemperature] = 25.5
				payload := buildStreamPayload(values)
				binary.BigEndian.PutUint16(payload[1:3], uint16(seq))
				seq++
				writeMu.Lock()
				_, err := conn.Write(encodeFrame(payload))
				writeMu.Unlock()
				if err != nil {
					return
				}
			}
		}
	}()
}

func waitUntil(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", desc)
}

func TestDriver_FullLifecycle_ConnectReadZeroSetUnitDisconnect(t *testing.T) {
	dev := startFakeDevice(t)

	drv := New(Config{
		Host:           "127.0.0.1",
		Port:           dev.port,
		SamplePeriodMs: 50,
		Unit:           "kPa", // 配置与硬件不一致：连接后应以硬件 psi 为准
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, drv.Connect(ctx))
	// 幂等 Connect
	require.NoError(t, drv.Connect(ctx))

	// 1) 握手命令顺序：w1601 必须首个，随后 u01101，再 c 00 / c 05 / c 01
	waitUntil(t, time.Second, "握手命令全部记录", func() bool {
		return len(dev.commandsSnapshot()) >= 5
	})
	cmds := dev.commandsSnapshot()
	require.Equal(t, "w1601", cmds[0])
	require.Equal(t, "u01101", cmds[1])
	require.Equal(t, "c 00 1 FFFF 1 50 7 0", cmds[2])
	require.Equal(t, "c 05 1 0810", cmds[3])
	require.Equal(t, "c 01 1", cmds[4])

	// 2) 硬件单位同步：配置 kPa，硬件返回 1.0 → psi
	require.Equal(t, "psi", drv.Unit())

	// 3) ReadOnce 返回最新数据流帧映射字段
	r, err := drv.ReadOnce(ctx)
	require.NoError(t, err)
	for i := 0; i < NumPressureChannels; i++ {
		require.InDelta(t, float64(i+1), r.Fields[fmt.Sprintf("ch%d", i+1)], 1e-3, "CH%d", i+1)
	}
	require.InDelta(t, 101325, r.Fields["atm_pressure"], 0.5)
	require.InDelta(t, 25.5, r.Fields["atm_temperature"], 1e-3)
	// 主仪表盘大气压：CH1 = 1 psi（硬件单位同步为 psi）× 6894.757 → Pa
	require.InDelta(t, 6894.757, r.Fields[FieldEnvPressure], 0.01)

	// Snapshot 返回 18 通道与当前单位
	snap, ok := drv.Snapshot()
	require.True(t, ok)
	require.Len(t, snap.Values, NumChannels)
	require.Equal(t, "psi", snap.Unit)
	require.InDelta(t, 1.0, snap.Values[0], 1e-3)
	require.InDelta(t, 16.0, snap.Values[15], 1e-3)

	// 4) 置零：发送 h 并解析 16 个零位系数（采集期间通过 readLoop 路由响应）
	require.NoError(t, drv.WriteOnce(ctx, ports.Command{Name: "zero_calibrate"}))
	require.Contains(t, dev.commandsSnapshot(), "h")

	// 5) 切换单位：写入 v01101 6.894757 → 单位变为 kPa，后续快照单位同步
	coeff, ok := CoefficientForUnit("kPa")
	require.True(t, ok)
	require.NoError(t, drv.WriteOnce(ctx, ports.Command{
		Name:   "set_unit",
		Params: map[string]float64{"coefficient": coeff},
	}))
	require.Equal(t, "kPa", drv.Unit())
	dev.mu.Lock()
	lastUnitCmd := dev.lastUnitCmd
	dev.mu.Unlock()
	require.Equal(t, "v01101 6.894757", lastUnitCmd)
	waitUntil(t, time.Second, "快照单位更新为 kPa", func() bool {
		s, ok := drv.Snapshot()
		return ok && s.Unit == "kPa"
	})
	// 单位切换为 kPa 后，CH1 = 1 kPa 应重新换算为 1000 Pa 发布
	r2, err := drv.ReadOnce(ctx)
	require.NoError(t, err)
	require.InDelta(t, 1000, r2.Fields[FieldEnvPressure], 0.01)

	// 不支持的命令返回错误
	require.Error(t, drv.WriteOnce(ctx, ports.Command{Name: "unknown_cmd"}))

	// 6) Disconnect：发送 c 02 1 停止数据流并关闭连接，幂等
	require.NoError(t, drv.Disconnect())
	require.NoError(t, drv.Disconnect())
	waitUntil(t, time.Second, "收到停止数据流命令 c 02 1", func() bool {
		dev.mu.Lock()
		defer dev.mu.Unlock()
		return dev.stopReceived
	})
	_, err = drv.ReadOnce(ctx)
	require.Error(t, err)
	_, ok = drv.Snapshot()
	require.False(t, ok)
}

// u01101 单位同步失败（设备返回 Nxx）不阻塞连接流程：保留配置的期望单位。
func TestDriver_UnitSyncDeviceError_KeepsConfiguredUnit(t *testing.T) {
	dev := startFakeDevice(t)
	dev.unitCoeff = "N05"

	drv := New(Config{Host: "127.0.0.1", Port: dev.port, SamplePeriodMs: 50, Unit: "kPa"})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, drv.Connect(ctx))
	require.Equal(t, "kPa", drv.Unit())
	r, err := drv.ReadOnce(ctx)
	require.NoError(t, err)
	require.Contains(t, r.Fields, PressureFieldName(0))
	// 单位未经硬件确认（回退配置单位）时不得发布主仪表盘大气压
	require.NotContains(t, r.Fields, FieldEnvPressure)
	require.NoError(t, drv.Disconnect())
}

func TestDriver_ConnectRejectedHandshake_ReturnsError(t *testing.T) {
	dev := startFakeDevice(t)
	dev.rejectPrefix = "N03"

	drv := New(Config{Host: "127.0.0.1", Port: dev.port, SamplePeriodMs: 100, Unit: "psi"})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := drv.Connect(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "启用长度前缀失败")
	require.Contains(t, err.Error(), "N03")
}

func TestDriver_ConnectRefused_ReturnsError(t *testing.T) {
	// 先占用一个端口再关闭，确保该端口无人监听
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())

	drv := New(Config{Host: "127.0.0.1", Port: port, SamplePeriodMs: 100, Unit: "psi"})
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	require.Error(t, drv.Connect(ctx))
	// 注意：连接失败时不应留下 client，Disconnect 安全返回
	require.NoError(t, drv.Disconnect())
}

func TestWatchdogClose_TimeoutFires_ClosesConnAndReturnsFalse(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = server.Close() }()
	stop := watchdogClose(client, 10*time.Millisecond)
	// 等待 watchdog 关闭连接：服务端读取会得到 EOF/错误
	buf := make([]byte, 1)
	readDone := make(chan error, 1)
	go func() {
		_, err := server.Read(buf)
		readDone <- err
	}()
	select {
	case err := <-readDone:
		require.Error(t, err)
	case <-time.After(time.Second):
		t.Fatal("watchdog 未在超时后关闭连接")
	}
	require.False(t, stop(), "watchdog 已触发时停止函数应返回 false")
}

func TestWatchdogClose_StoppedBeforeTimeout_ReturnsTrue(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	defer func() { _ = server.Close() }()
	stop := watchdogClose(client, time.Second)
	require.True(t, stop())
	// 连接未被 watchdog 关闭，仍可正常写入读取
	go func() { _, _ = client.Write([]byte("x")) }()
	buf := make([]byte, 1)
	n, err := server.Read(buf)
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

func TestReadingFromSnapshot_ValuesMapToFields_ReturnsAllChannels(t *testing.T) {
	values := make([]float64, NumChannels)
	for i := range values {
		values[i] = float64(i + 1)
	}
	reading := readingFromSnapshot(Snapshot{
		Timestamp:     time.Unix(100, 0),
		Values:        values,
		Unit:          "psi",
		UnitConfirmed: true,
	})
	require.Equal(t, "6", fmt.Sprintf("%g", reading.Fields["ch6"]))
	require.Equal(t, "17", fmt.Sprintf("%g", reading.Fields["atm_pressure"]))
	require.Equal(t, "18", fmt.Sprintf("%g", reading.Fields["atm_temperature"]))
	// CH1 = 1 psi → env_pressure = 6894.757 Pa
	require.InDelta(t, 6894.757, reading.Fields[FieldEnvPressure], 0.01)
	require.Len(t, reading.Fields, NumChannels+1)
	require.False(t, math.IsNaN(reading.Fields["ch1"]))
}

func TestReadingFromSnapshot_UnconfirmedUnit_OmitsEnvPressure(t *testing.T) {
	values := make([]float64, NumChannels)
	values[ChannelEnvPressure] = 101325
	reading := readingFromSnapshot(Snapshot{Timestamp: time.Unix(100, 0), Values: values, Unit: "psi"})
	require.NotContains(t, reading.Fields, FieldEnvPressure)
	require.Len(t, reading.Fields, NumChannels)
}
