// Package b140 的 controller_test.go 对 B140Controller 进行单元测试。
//
// 测试策略：
//   - 使用 net.Listen 启动本地 TCP fake server，模拟 B140 控制器响应；
//   - 通过 handler 函数注入不同的响应行为，覆盖成功/失败/超时等场景；
//   - 使用 commandRecorder 记录命令历史，验证命令构造与下发顺序；
//   - 跳过 Connect 流程的测试使用 newConnectedController 直接构造已连接实例，
//     避免重复拨号开销；TestB140_Connect_成功 单独验证完整 Connect 流程。
//
// 测试命名约定（C7）：TestB140_方法_场景_期望，三段式便于检索与定位。
//
// 错误码断言约定（C8）：使用 errors.As 提取 *apperrors.AppError，
// 通过 Code 字段断言具体错误码，避免依赖错误信息子串匹配。
package b140

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	motion "w497/desktop-wails/adapters/outbound/device/motion"
	apperrors "w497/desktop-wails/shared/errors"
)

// ============================================================================
// 测试辅助工具
// ============================================================================

// commandRecorder 线程安全地记录 fake server 收到的命令历史。
// 用于断言控制器下发的命令序列与参数是否正确。
type commandRecorder struct {
	mu       sync.Mutex
	commands []string
}

// record 追加一条命令到记录器。
func (r *commandRecorder) record(cmd string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands = append(r.commands, cmd)
}

// snapshot 返回命令历史的快照副本，避免外部修改内部状态。
func (r *commandRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.commands...)
}

// closeConnectionSentinel 是 handler 返回该值时 fake server 主动关闭连接的哨兵值。
// 用于模拟设备断线场景：serveFake 收到该返回值后立即 conn.Close() 并退出。
const closeConnectionSentinel = "<CLOSE_CONNECTION>"

// serveFake 在给定 TCP 连接上循环读取命令并调用 handler 生成响应。
//
// 协议约定：
//   - 命令以 '\r' 结尾；
//   - 响应以 ':'（成功）或 '?'（失败）结尾；
//   - handler 返回 "" 表示不响应（用于超时测试）；
//   - handler 返回 closeConnectionSentinel 表示主动关闭连接（用于断线测试）。
//
// recorder 为 nil 时不记录命令历史。
func serveFake(conn net.Conn, handler func(cmd string) string, recorder *commandRecorder) {
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadString('\r')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		if recorder != nil {
			recorder.record(cmd)
		}
		resp := handler(cmd)
		if resp == closeConnectionSentinel {
			// 收到哨兵响应：主动关闭连接，模拟设备断线。
			_ = conn.Close()
			return
		}
		if resp == "" {
			// 不响应；继续等待下一条命令。
			continue
		}
		if _, err := conn.Write([]byte(resp)); err != nil {
			return
		}
	}
}

// startTCPFakeServer 启动一个本地 TCP listener，接受一个连接并使用 handler 处理命令。
//
// 返回 listener 地址（host:port）和关闭函数。
// 关闭函数会关闭 listener 并等待 fake server goroutine 退出。
func startTCPFakeServer(t *testing.T, handler func(cmd string) string, recorder *commandRecorder) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		serveFake(conn, handler, recorder)
	}()

	cleanup := func() {
		_ = ln.Close()
		<-serverDone
	}
	return ln.Addr().String(), cleanup
}

// testProfile 构造测试用的 B140 配置档案。
//
// X 轴参数：
//   - StepsPerRev = 200，MicroSteps = 1，Lead = 5mm；
//   - 计算得 PulsesPerUnit = (200 × 1) / 5 = 40 脉冲/mm；
//   - MaxSpeed = 10 mm/s → 400 脉冲/s。
//
// 该配置便于人工验证脉冲换算结果。
func testProfile() motion.MotionControllerProfile {
	stepsPerRev := 200
	microSteps := 1
	lead := 5.0
	maxSpeed := 10.0
	return motion.MotionControllerProfile{
		ID:      "test-b140",
		Name:    "Test B140",
		Type:    motion.ControllerTypeB140,
		Address: "127.0.0.1",
		Port:    23,
		Axes: []motion.AxisConfig{
			{
				Name:        motion.AxisX,
				Enabled:     true,
				Kind:        motion.AxisKindLinear,
				StepsPerRev: &stepsPerRev,
				MicroSteps:  &microSteps,
				Lead:        &lead,
				MaxSpeed:    &maxSpeed,
			},
		},
	}
}

// newConnectedController 构造一个已连接的 B140Controller 实例。
//
// 跳过 Connect 流程，直接设置 conn/reader/status.Connected=true，
// 用于测试 MoveTo/Status/EmergencyStop 等命令，避免重复拨号开销。
//
// 内部已缓存方向签名，避免命令测试中重新下发 MT/CE 命令。
func newConnectedController(t *testing.T, handler func(cmd string) string, recorder *commandRecorder) (*B140Controller, func()) {
	t.Helper()
	addr, serverCleanup := startTCPFakeServer(t, handler, recorder)

	clientConn, err := net.Dial("tcp", addr)
	require.NoError(t, err)

	profile := testProfile()
	controller := &B140Controller{
		profile: profile,
		status: motion.ControllerStatus{
			ID:        profile.ID,
			Name:      profile.Name,
			Type:      profile.Type,
			Connected: true,
			Axes: []motion.AxisStatus{
				{Name: motion.AxisX},
			},
		},
	}
	controller.conn = clientConn
	controller.reader = bufio.NewReader(clientConn)
	// 缓存方向签名，避免命令测试中 ensureDirectionConfiguredLocked 重新下发 MT/CE。
	controller.directionSignature = controller.directionConfigSignatureLocked()

	cleanup := func() {
		_ = clientConn.Close()
		serverCleanup()
	}
	return controller, cleanup
}

// assertAppErrorCode 从 err 中提取 *apperrors.AppError 并断言其 Code 字段。
//
// 若 err 为 nil、类型不匹配或 Code 不符，调用 t.Fatalf 终止当前测试。
// 该辅助函数取代旧的 strings.Contains(err.Error(), ...) 子串匹配，
// 让断言与错误信息文案解耦，仅依赖结构化错误码。
func assertAppErrorCode(t *testing.T, err error, expectedCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望错误码 %s，但 err 为 nil", expectedCode)
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("期望 *apperrors.AppError（码 %s），实际类型不匹配: %v", expectedCode, err)
	}
	if appErr.Code != expectedCode {
		t.Fatalf("期望错误码 %s，实际: %s（消息: %s）", expectedCode, appErr.Code, appErr.Message)
	}
}

// ============================================================================
// TestB140_Connect_成功：完整 Connect 流程
// ============================================================================

// TestB140_Connect_成功 验证 Connect 流程：拨号 → SH → MT/CE → status.Connected=true。
//
// fake server 对所有命令返回 ":"（成功）。
// 断言：Connect 无错误返回，且后续 Status 上报 Connected=true。
func TestB140_Connect_成功(t *testing.T) {
	recorder := &commandRecorder{}
	addr, serverCleanup := startTCPFakeServer(t, func(cmd string) string {
		return ":"
	}, recorder)
	defer serverCleanup()

	// 解析 listener 地址到 host/port，写入 profile。
	host, portStr, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	profile := testProfile()
	profile.Address = host
	profile.Port = port

	// 测试场景下不注入 logger，传 nil 安全（logWarn/logInfo 会做 nil 防御）。
	controller := NewB140Controller(profile, nil)
	err = controller.Connect(context.Background())
	require.NoError(t, err, "Connect 应成功")

	// 验证 Connect 下发了 SH 与方向配置命令。
	cmds := recorder.snapshot()
	assert.Contains(t, cmds, "SH", "应下发 SH 使能伺服")
	assert.Contains(t, cmds, "MTA=2", "应下发 X 轴电机方向配置")
	assert.Contains(t, cmds, "CEA=0", "应下发 X 轴编码器方向配置")

	// 验证 status.Connected=true。
	status, err := controller.Status(context.Background())
	require.NoError(t, err)
	assert.True(t, status.Connected, "连接后 status.Connected 应为 true")

	require.NoError(t, controller.Disconnect(context.Background()))
}

// TestB140_Status_断开后返回未连接且无错误 验证 Disconnect 后 Status 上报 Connected=false、
// 不返回错误且清空 LastError，避免状态轮询把正常断开误当作控制器异常。
func TestB140_Status_断开后返回未连接且无错误(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, nil)
	defer cleanup()

	// 模拟断开前存在旧错误，Disconnect 成功后应被清空。
	controller.mu.Lock()
	controller.status.LastError = "旧错误"
	controller.mu.Unlock()

	require.NoError(t, controller.Disconnect(context.Background()))

	status, err := controller.Status(context.Background())
	require.NoError(t, err, "断开后 Status 不应返回错误")
	assert.False(t, status.Connected, "断开后 status.Connected 应为 false")
	assert.Empty(t, status.LastError, "断开后应清空旧 LastError")
	for _, axis := range status.Axes {
		assert.False(t, axis.Moving, "断开后轴的 Moving 应为 false")
	}
}

// TestB140_Status_TCP断开_标记未连接并填充LastError 验证运行中 TCP 断连时
// Status 返回错误、Connected=false 且 LastError 填充；后续 Status 返回未连接快照。
func TestB140_Status_TCP断开_标记未连接并填充LastError(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, nil)
	defer cleanup()

	// 直接关闭底层连接模拟运行中 TCP 断连。
	require.NoError(t, controller.conn.Close())

	status, err := controller.Status(context.Background())
	require.Error(t, err, "TCP 断连后 Status 应返回错误")
	assert.False(t, status.Connected, "TCP 断连后 status.Connected 应为 false")
	assert.NotEmpty(t, status.LastError, "TCP 断连后应填充 LastError")
	for _, axis := range status.Axes {
		assert.False(t, axis.Moving, "TCP 断连后轴的 Moving 应为 false")
	}

	// 再次查询：连接已清理，返回正常的未连接快照且不报错。
	next, err := controller.Status(context.Background())
	require.NoError(t, err, "掉线后的后续 Status 不应重复报错")
	assert.False(t, next.Connected, "后续 Status 应保持未连接")
	assert.NotEmpty(t, next.LastError, "后续 Status 应保留上次错误信息")
}

// ============================================================================
// TestB140_MoveTo_位置更新成功：绝对定位命令序列
// ============================================================================

// TestB140_MoveTo_位置更新成功 验证 MoveTo 命令序列：SP → PA → BG。
//
// 测试参数：position=2.5mm，MaxSpeed=10mm/s。
// 预期命令：
//   - SPA=400（10mm/s × 40脉冲/mm = 400 脉冲/s）；
//   - PAA=100（2.5mm × 40脉冲/mm = 100 脉冲）；
//   - BGA。
func TestB140_MoveTo_位置更新成功(t *testing.T) {
	recorder := &commandRecorder{}
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, recorder)
	defer cleanup()

	err := controller.MoveTo(context.Background(), motion.AxisX, 2.5)
	require.NoError(t, err, "MoveTo 应成功")

	cmds := recorder.snapshot()
	// 速度命令：MaxSpeed=10mm/s → 10 × 40 = 400 脉冲/s。
	assert.Contains(t, cmds, "SPA=400", "应下发速度命令 SPA=400")
	// 位置命令：2.5mm × 40 脉冲/mm = 100 脉冲。
	assert.Contains(t, cmds, "PAA=100", "应下发绝对位置命令 PAA=100")
	// 启动运动命令。
	assert.Contains(t, cmds, "BGA", "应下发启动命令 BGA")
}

// ============================================================================
// TestB140_MoveTo_BeyondMaxLimit_返回错误：超出正向限位
// ============================================================================

// TestB140_MoveTo_BeyondMaxLimit_返回错误 验证目标位置超出 MaxLimit 时返回 B140_LIMIT_EXCEEDED。
//
// 构造 profile 设置 X 轴 MaxLimit=100，调用 MoveTo(ctx, "X", 200)。
// 期望：返回 *apperrors.AppError，Code=B140_LIMIT_EXCEEDED。
func TestB140_MoveTo_BeyondMaxLimit_返回错误(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, nil)
	defer cleanup()

	// 修改 profile：设置 X 轴 MaxLimit=100。
	controller.mu.Lock()
	maxLimit := 100.0
	for i := range controller.profile.Axes {
		if controller.profile.Axes[i].Name == motion.AxisX {
			controller.profile.Axes[i].MaxLimit = &maxLimit
		}
	}
	controller.mu.Unlock()

	// Act: 目标位置 200 超出 MaxLimit=100。
	err := controller.MoveTo(context.Background(), motion.AxisX, 200)

	// Assert: 期望 B140_LIMIT_EXCEEDED。
	require.Error(t, err, "超出正向限位应返回错误")
	assertAppErrorCode(t, err, "B140_LIMIT_EXCEEDED")
}

// ============================================================================
// TestB140_MoveTo_BeyondMinLimit_返回错误：超出负向限位
// ============================================================================

// TestB140_MoveTo_BeyondMinLimit_返回错误 验证目标位置低于 MinLimit 时返回 B140_LIMIT_EXCEEDED。
//
// 构造 profile 设置 X 轴 MinLimit=-100，调用 MoveTo(ctx, "X", -200)。
// 期望：返回 *apperrors.AppError，Code=B140_LIMIT_EXCEEDED。
func TestB140_MoveTo_BeyondMinLimit_返回错误(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, nil)
	defer cleanup()

	// 修改 profile：设置 X 轴 MinLimit=-100。
	controller.mu.Lock()
	minLimit := -100.0
	for i := range controller.profile.Axes {
		if controller.profile.Axes[i].Name == motion.AxisX {
			controller.profile.Axes[i].MinLimit = &minLimit
		}
	}
	controller.mu.Unlock()

	// Act: 目标位置 -200 低于 MinLimit=-100。
	err := controller.MoveTo(context.Background(), motion.AxisX, -200)

	// Assert: 期望 B140_LIMIT_EXCEEDED。
	require.Error(t, err, "超出负向限位应返回错误")
	assertAppErrorCode(t, err, "B140_LIMIT_EXCEEDED")
}

// ============================================================================
// TestB140_Status_返回轴状态：状态读取与解析
// ============================================================================

// TestB140_Status_返回轴状态 验证 Status 读取与解析流程。
//
// fake server 响应：
//   - TD → "100,200,300,400:"（四轴寄存器位置，X 轴=100 脉冲）；
//   - TS → "0,0,0,0:"（四轴状态字节，均未运动）；
//   - MG _LFA / MG _LRA → "1.0000:"（限位未触发；Galil 协议 1=未触发）。
//
// 断言：
//   - AxisX 的 Position = 100 脉冲 / 40 脉冲/mm = 2.5mm；
//   - Moving=false，PosLimit=false，NegLimit=false。
func TestB140_Status_返回轴状态(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		switch {
		case cmd == "TD":
			return "100,200,300,400:"
		case cmd == "TS":
			return "0,0,0,0:"
		case strings.HasPrefix(cmd, "MG _LF"):
			// Galil 协议：1=限位未触发
			return "1.0000:"
		case strings.HasPrefix(cmd, "MG _LR"):
			return "1.0000:"
		default:
			return ":"
		}
	}, nil)
	defer cleanup()

	status, err := controller.Status(context.Background())
	require.NoError(t, err)
	require.Len(t, status.Axes, 1, "应仅包含一个启用轴")

	axis := status.Axes[0]
	assert.Equal(t, motion.AxisX, axis.Name)
	// 100 脉冲 / 40 脉冲/mm = 2.5 mm。
	assert.InDelta(t, 2.5, axis.Position, 0.001, "X 轴位置应为 2.5mm")
	assert.False(t, axis.Moving, "TS=0 时 Moving 应为 false")
	assert.False(t, axis.PosLimit, "MG _LF=1 时 PosLimit 应为 false（未触发）")
	assert.False(t, axis.NegLimit, "MG _LR=1 时 NegLimit 应为 false（未触发）")
}

// ============================================================================
// TestB140_Status_LimitTriggered_返回限位状态：限位触发解析
// ============================================================================

// TestB140_Status_LimitTriggered_返回限位状态 验证限位触发时状态字段正确更新。
//
// fake server 对 MG _LFA 返回 "0.0000:"（正向限位触发；Galil 协议 0=触发），
// MG _LRA 返回 "1.0000:"（负向限位未触发），其他命令返回正常响应。
//
// 断言：AxisX.PosLimit==true 且 Homed==false（限位触发时不算已回零）。
func TestB140_Status_LimitTriggered_返回限位状态(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		switch {
		case cmd == "TD":
			return "0,0,0,0:"
		case cmd == "TS":
			return "0,0,0,0:"
		case strings.HasPrefix(cmd, "MG _LF"):
			// Galil 协议：0=限位触发
			return "0.0000:"
		case strings.HasPrefix(cmd, "MG _LR"):
			return "1.0000:"
		default:
			return ":"
		}
	}, nil)
	defer cleanup()

	status, err := controller.Status(context.Background())
	require.NoError(t, err)
	require.Len(t, status.Axes, 1, "应仅包含一个启用轴")

	axis := status.Axes[0]
	assert.True(t, axis.PosLimit, "MG _LF=0 时 PosLimit 应为 true（触发）")
	assert.False(t, axis.NegLimit, "MG _LR=1 时 NegLimit 应为 false（未触发）")
	// 限位触发时 Homed 应为 false（IsHomed 实现要求无限位触发）。
	assert.False(t, axis.Homed, "限位触发时 Homed 应为 false")
}

// ============================================================================
// TestB140_Home_轴回零成功：回零命令序列
// ============================================================================

// TestB140_Home_轴回零成功 验证 Home 命令序列：HM → BG。
//
// fake server 对所有命令返回 ":"（成功）。
// 断言：Home 无错误返回，且下发了 HMA 与 BGA 命令。
func TestB140_Home_轴回零成功(t *testing.T) {
	recorder := &commandRecorder{}
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, recorder)
	defer cleanup()

	err := controller.Home(context.Background(), motion.AxisX)
	require.NoError(t, err, "Home 应成功")

	cmds := recorder.snapshot()
	assert.Contains(t, cmds, "HMA", "应下发回零命令 HMA")
	assert.Contains(t, cmds, "BGA", "应下发启动命令 BGA")
}

// ============================================================================
// TestB140_EmergencyStop_急停生效：急停命令
// ============================================================================

// TestB140_EmergencyStop_急停生效 验证 EmergencyStop 命令与状态更新。
//
// fake server 对 AB 命令返回 ":"（成功）。
// 断言：调用无错误，且 status.EmergencyStopped=true。
func TestB140_EmergencyStop_急停生效(t *testing.T) {
	recorder := &commandRecorder{}
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return ":"
	}, recorder)
	defer cleanup()

	err := controller.EmergencyStop(context.Background())
	require.NoError(t, err, "EmergencyStop 应成功")

	cmds := recorder.snapshot()
	assert.Contains(t, cmds, "AB", "应下发急停命令 AB")

	// 直接读取内部状态，避免触发 Status 的额外命令。
	controller.mu.Lock()
	stopped := controller.status.EmergencyStopped
	controller.mu.Unlock()
	assert.True(t, stopped, "EmergencyStop 后 status.EmergencyStopped 应为 true")
}

// ============================================================================
// TestB140_CommandError_返回拒绝错误：命令被拒绝
// ============================================================================

// TestB140_CommandError_返回拒绝错误 验证响应 "?" 时 sendCommand 返回 B140_CMD_REJECTED。
//
// fake server 对所有命令返回 "?"（拒绝）。
// 断言：sendCommand 返回 *apperrors.AppError，且 Code=B140_CMD_REJECTED。
// 使用 errors.As 提取 AppError，避免依赖错误信息子串匹配。
func TestB140_CommandError_返回拒绝错误(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return "?"
	}, nil)
	defer cleanup()

	_, err := controller.sendCommand(context.Background(), "SH")
	require.Error(t, err, "响应 '?' 时应返回错误")
	// 错误码断言：取代旧的 strings.Contains(err.Error(), "被拒绝") 写法。
	assertAppErrorCode(t, err, "B140_CMD_REJECTED")
}

// ============================================================================
// TestB140_CommandTimeout_返回超时错误：命令超时
// ============================================================================

// TestB140_CommandTimeout_返回超时错误 验证命令超时机制。
//
// fake server 对所有命令返回 ""（不响应）。
// 使用 100ms ctx 超时，断言 sendCommand 在 1s 内返回错误。
//
// 注意：spec 要求生产环境使用 5s 超时，此处使用短 ctx 加速测试。
// 由于 ctx 超时先于 CommandTimeout 触发，返回的错误为 context.DeadlineExceeded。
func TestB140_CommandTimeout_返回超时错误(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		return "" // 不响应
	}, nil)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := controller.sendCommand(ctx, "SH")
	elapsed := time.Since(start)

	require.Error(t, err, "超时应返回错误")
	// ctx 超时先触发时，错误链中应包含 context.DeadlineExceeded。
	assert.ErrorIs(t, err, context.DeadlineExceeded, "超时错误应包含 context.DeadlineExceeded")
	assert.Less(t, elapsed, 1*time.Second, "应在 100ms ctx 超时后立即返回，而非等待 5s 默认超时")
}

// ============================================================================
// TestB140_CommandResponse_ConnectionDropped_返回错误：断线场景
// ============================================================================

// TestB140_CommandResponse_ConnectionDropped_返回错误 验证 fake server 在收到命令后关闭连接时，
// 控制器能正确返回错误，且后续命令不会无限阻塞。
//
// fake server 接收到首条命令后通过返回 closeConnectionSentinel 触发 conn.Close()，
// 模拟设备掉线。
//
// 断言：
//   - 首次 MoveTo 返回非 nil 错误；
//   - 后续 Status 调用在 3s 内返回（不阻塞）。
func TestB140_CommandResponse_ConnectionDropped_返回错误(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		// 收到任意命令后返回哨兵值，触发 serveFake 关闭连接。
		return closeConnectionSentinel
	}, nil)
	defer cleanup()

	// Act: 首次 MoveTo 应因连接被关闭而返回错误。
	moveCtx, moveCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer moveCancel()
	err := controller.MoveTo(moveCtx, motion.AxisX, 50)
	require.Error(t, err, "断线后 MoveTo 应返回错误")

	// Assert: 后续 Status 调用也不应无限阻塞（应在 ctx 超时或连接错误时返回）。
	statusCtx, statusCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer statusCancel()
	done := make(chan struct{})
	go func() {
		_, _ = controller.Status(statusCtx)
		close(done)
	}()
	select {
	case <-done:
		// OK: Status 在合理时间内返回。
	case <-time.After(3 * time.Second):
		t.Fatal("断线后 Status 应快速返回错误，不应阻塞")
	}
}

// ============================================================================
// TestB140_ConcurrentMoveAndStatus_无数据竞争：并发竞态
// ============================================================================

// TestB140_ConcurrentMoveAndStatus_无数据竞争 验证并发调用 MoveTo 与 Status 不会产生数据竞争或死锁。
//
// 启动 N=10 个 goroutine 交替调用 MoveTo 与 Status，每个 goroutine 迭代 5 次。
// fake server 对所有命令返回成功响应（合理的位置/状态数据）。
//
// 运行 `go test -race` 时应无竞态报告；wg.Wait 返回即说明无死锁。
func TestB140_ConcurrentMoveAndStatus_无数据竞争(t *testing.T) {
	controller, cleanup := newConnectedController(t, func(cmd string) string {
		switch {
		case cmd == "TD":
			return "0,0,0,0:"
		case cmd == "TS":
			return "0,0,0,0:"
		case strings.HasPrefix(cmd, "MG _LF"):
			// Galil 协议：1=限位未触发
			return "1.0000:"
		case strings.HasPrefix(cmd, "MG _LR"):
			return "1.0000:"
		default:
			return ":"
		}
	}, nil)
	defer cleanup()

	const N = 10
	const iterationsPerGoroutine = 5
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < iterationsPerGoroutine; j++ {
				if idx%2 == 0 {
					// 偶数 goroutine 调用 MoveTo。
					_ = controller.MoveTo(ctx, motion.AxisX, float64(j))
				} else {
					// 奇数 goroutine 调用 Status。
					_, _ = controller.Status(ctx)
				}
			}
		}(i)
	}

	// wg.Wait 返回即说明无死锁；若并发期间发生 panic 或 -race 报告，test 也会失败。
	wg.Wait()
}

// ============================================================================
// TestB140_PhysicalAxis_映射正确：逻辑轴名 → 物理轴名映射
// ============================================================================

// TestB140_PhysicalAxis_映射正确 验证 PhysicalAxis 映射函数。
//
// 断言：X→A、Y→B、Z→C、U→D；未知轴返回错误。
func TestB140_PhysicalAxis_映射正确(t *testing.T) {
	cases := []struct {
		input    motion.AxisName
		expected string
	}{
		{motion.AxisX, "A"},
		{motion.AxisY, "B"},
		{motion.AxisZ, "C"},
		{motion.AxisU, "D"},
	}
	for _, c := range cases {
		t.Run(string(c.input), func(t *testing.T) {
			got, err := PhysicalAxis(c.input)
			require.NoError(t, err)
			assert.Equal(t, c.expected, got)
		})
	}

	// 未知轴应返回错误。
	t.Run("Unknown", func(t *testing.T) {
		_, err := PhysicalAxis("UNKNOWN")
		assert.Error(t, err, "未知轴应返回错误")
	})
}
