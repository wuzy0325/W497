package plcinverter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"w497/desktop-wails/ports"
)

func connectDriver(t *testing.T, d *Driver) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, d.Connect(ctx))
}

func TestReadOnceDecodesStatus(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	regs := make([]uint16, 10)
	regs[7] = 2500 // 实际频率 25.00 Hz
	regs[9] = 1    // 故障
	plc.setStatus(regs)

	r, err := d.ReadOnce(context.Background())
	require.NoError(t, err)
	assert.InDelta(t, 25.0, r.Fields["freq"], 1e-9)
	assert.InDelta(t, 1, r.Fields["fault"], 0)

	// 现场未提供的点不得出现在 Fields 中，避免前端误显示为 0 或正常
	for _, absent := range []string{
		"current", "output_pct", "running", "run_allowed", "estop",
		"local_mode", "comm_ok", "fault_code", "interlock_code", "plc_heartbeat",
	} {
		assert.NotContains(t, r.Fields, absent, "现场未提供字段 %q 不应被伪造", absent)
	}
}

func TestReadOnceDoesNotWriteByDefault(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	before := plc.allRegs()
	for i := 0; i < 3; i++ {
		_, err := d.ReadOnce(context.Background())
		require.NoError(t, err)
		time.Sleep(20 * time.Millisecond)
	}
	assert.Equal(t, before, plc.allRegs(), "只读轮询不应产生任何写入")
}

func TestWriteOnceSetFreq(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": 25.0},
	}))
	assert.Equal(t, uint16(2500), plc.freqSetpoint())

	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": 30.5},
	}))
	assert.Equal(t, uint16(3050), plc.freqSetpoint())
}

func TestWriteOnceSetFreqOutOfRange(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	err := d.WriteOnce(context.Background(), ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": 51.0},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "超出 0..50 Hz")
	assert.Zero(t, plc.freqSetpoint(), "越界给定不得下发")
}

func TestWriteOnceStartStop(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{Name: "start"}))
	assert.Equal(t, uint16(1), plc.startStop(), "start 应向 40001 写 1")

	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{Name: "stop"}))
	assert.Equal(t, uint16(0), plc.startStop(), "stop 应向 40001 写 0")
}

func TestWriteOnceReset(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	require.NoError(t, d.WriteOnce(context.Background(), ports.Command{Name: "reset"}))
	assert.Equal(t, uint16(1), plc.resetReq(), "reset 应向 40004 写 1")

	// 点表说明写 1 复位、无需再写 0；清理由 PLC 负责，上位机不自动回写 0
	time.Sleep(2 * d.cfg.Timeout)
	assert.Equal(t, uint16(1), plc.resetReq(), "上位机不应自动回写 0")
}

func TestUnsupportedCommandsForMissingPoints(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	for _, name := range []string{"request_control", "release_control"} {
		err := d.WriteOnce(context.Background(), ports.Command{Name: name})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "未提供控制权申请点")
	}
}

func TestWriteOnceReconnectAfterDrop(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)
	plc.waitConn(t)

	plc.dropAll()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.Error(t, d.WriteOnce(ctx, ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": 25.0},
	}))
	require.NoError(t, d.WriteOnce(ctx, ports.Command{
		Name:   "set_freq",
		Params: map[string]float64{"value": 25.0},
	}))
	assert.Equal(t, uint16(2500), plc.freqSetpoint())
}

func TestReadOnceUnreachable(t *testing.T) {
	cfg, err := ParseConfig(map[string]string{"host": "127.0.0.1", "port": "1"})
	require.NoError(t, err)
	d := New(cfg, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = d.ReadOnce(ctx)
	require.Error(t, err)
}

func TestWriteOnceUnsupportedCommand(t *testing.T) {
	plc := newFakePLC(t)
	d := newTestDriver(t, plc)
	connectDriver(t, d)

	err := d.WriteOnce(context.Background(), ports.Command{Name: "fly_to_moon"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不支持的命令")
}
