// Package motion 中的 usecase_test.go 为 MotionManager 编排层提供单元测试。
//
// 测试覆盖场景（SubTask 6.10）：
//   - LoadProfiles 加载 Profile 列表
//   - Connect 后 StatusAll 返回状态
//   - MoveTo 命令转发
//   - StartPolling 状态变化触发 bus.Publish
//   - DeleteProfile 清理 controller
//   - Shutdown 清空 controllers 并取消轮询
//
// 测试使用 SIMULATED-MC 类型 controller，无需真实硬件；
// 同时实现 mockEventBus 与 mockLogger 作为 ports 接口的测试替身。
package motion

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	devmotion "w497/desktop-wails/adapters/outbound/device/motion"
	"w497/desktop-wails/adapters/outbound/device/motion/b140"
	"w497/desktop-wails/ports"
	apperrors "w497/desktop-wails/shared/errors"
)

// init 在测试启动时注册 NewSimulated 工厂函数。
//
// 设计动机：application 层不直接 import adapters 层的 NewSimulatedController，
// 通过 ports.NewSimulated 工厂变量解耦。测试包独立编译，init() 串行执行无竞态。
// 生产环境应由 app.go 的 Startup 执行相同注入。
func init() {
	ports.SetNewSimulated(func(profile ports.MotionControllerProfile) ports.MotionController {
		return devmotion.NewSimulatedController(profile)
	})
}

// ============================================================================
// Mock 实现：mockEventBus
// ============================================================================

// publishedEvent 记录一次 Publish 调用。
type publishedEvent struct {
	topic   string
	payload any
}

// mockEventBus 测试用 IEventBus 实现，记录 Publish 调用。
type mockEventBus struct {
	mu        sync.Mutex
	published []publishedEvent
}

// newMockEventBus 构造 mockEventBus。
func newMockEventBus() *mockEventBus {
	return &mockEventBus{}
}

// Publish 记录调用，非阻塞。
func (b *mockEventBus) Publish(topic string, payload any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.published = append(b.published, publishedEvent{topic: topic, payload: payload})
}

// Subscribe 返回一个缓冲 channel（测试不使用）。
func (b *mockEventBus) Subscribe(topic string) <-chan any {
	return make(chan any, 16)
}

// Unsubscribe 空实现。
func (b *mockEventBus) Unsubscribe(topic string, ch <-chan any) {}

// Close 空实现。
func (b *mockEventBus) Close() error { return nil }

// getPublished 返回已记录的 Publish 调用副本（线程安全）。
func (b *mockEventBus) getPublished() []publishedEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]publishedEvent, len(b.published))
	copy(out, b.published)
	return out
}

// ============================================================================
// Mock 实现：mockLogger
// ============================================================================

// mockLogger 测试用 ILogger 实现，记录 Warn/Error 日志。
type mockLogger struct {
	mu    sync.Mutex
	lines []string
}

func (l *mockLogger) Debug(msg string, fields ...ports.LogField) {}
func (l *mockLogger) Info(msg string, fields ...ports.LogField)  {}
func (l *mockLogger) Warn(msg string, fields ...ports.LogField) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, msg)
}
func (l *mockLogger) Error(msg string, fields ...ports.LogField) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, msg)
}
func (l *mockLogger) With(fields ...ports.LogField) ports.ILogger { return l }

// ============================================================================
// 测试辅助
// ============================================================================

// makeProfile 构造测试用 Profile（SIMULATED-MC，启用 X 旋转轴）。
func makeProfile(id string, autoConnect bool) ports.MotionControllerProfile {
	return ports.MotionControllerProfile{
		ID:          id,
		Name:        "测试-" + id,
		Type:        ports.ControllerTypeSimulated,
		Address:     "127.0.0.1",
		Port:        23,
		AutoConnect: autoConnect,
		Axes: []ports.AxisConfig{
			{Name: ports.AxisX, Enabled: true, Kind: ports.AxisKindRotary},
		},
	}
}

// newTestManager 构造测试用 MotionManager：
//   - 使用临时目录下的 YAML 文件作为 ProfileStore；
//   - 预置传入的 Profile 列表；
//   - 返回 Manager、mockEventBus、mockLogger 便于断言。
func newTestManager(t *testing.T, profiles ...ports.MotionControllerProfile) (*MotionManager, *mockEventBus, *mockLogger) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "motion-profiles.yaml")
	store := devmotion.NewProfileStore(path)
	for _, p := range profiles {
		require.NoError(t, store.Upsert(p))
	}
	bus := newMockEventBus()
	logger := &mockLogger{}
	return NewMotionManager(store, bus, logger), bus, logger
}

// requireAppErrorCode 断言 err 为 *apperrors.AppError 且 Code 等于期望值。
//
// 统一封装 errors.As + Code 比对，替代旧的子串匹配（require.Contains），
// 便于在错误码重构后稳定通过，且能精确定位错误类型。
func requireAppErrorCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != wantCode {
		t.Fatalf("期望错误码 %s，实际: %v", wantCode, err)
	}
}

// ============================================================================
// SubTask 6.10: 单元测试
// ============================================================================

// TestMotionManager_LoadProfiles_默认_返回Profile列表 验证 LoadProfiles 后 GetProfiles 返回预置的 2 个 Profile。
func TestMotionManager_LoadProfiles_默认_返回Profile列表(t *testing.T) {
	mgr, _, _ := newTestManager(t,
		makeProfile("m1", false),
		makeProfile("m2", false),
	)
	require.NoError(t, mgr.LoadProfiles())

	profiles := mgr.GetProfiles()
	require.Len(t, profiles, 2)
}

// TestMotionManager_Connect_默认_状态聚合返回 验证 Connect 后 StatusAll 返回 1 个状态。
func TestMotionManager_Connect_默认_状态聚合返回(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())
	require.NoError(t, mgr.Connect(context.Background(), "m1"))

	status := mgr.StatusAll(context.Background())
	require.Len(t, status, 1)
	require.Equal(t, "m1", status[0].ID)
	require.True(t, status[0].Connected, "Connect 后状态应为已连接")
}

// failingStatusController 是仅覆盖 Status 的 MotionController 测试替身：
// 其余接口方法通过内嵌 nil 接口满足编译，测试中不会调用。
type failingStatusController struct {
	ports.MotionController
	status ports.ControllerStatus
	err    error
}

// Status 返回预设状态快照与错误，用于验证 StatusAll 的错误处理分支。
func (f *failingStatusController) Status(ctx context.Context) (ports.ControllerStatus, error) {
	return f.status, f.err
}

// TestMotionManager_StatusAll_控制器返回错误_保留轴快照并同步连接状态 验证：
// 控制器断开后 Status 返回错误时，StatusAll 保留上次成功快照的轴数据，
// 但 Connected 以控制器返回快照为准（不能沿用旧快照的 Connected=true）。
func TestMotionManager_StatusAll_控制器返回错误_保留轴快照并同步连接状态(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))

	// 预置上次成功轮询快照：已连接且 X 轴位置 12.5。
	mgr.lastSnapshot = []ports.ControllerStatus{{
		ID:        "m1",
		Name:      "测试-m1",
		Type:      ports.ControllerTypeSimulated,
		Connected: true,
		Axes:      []ports.AxisStatus{{Name: ports.AxisX, Position: 12.5}},
	}}
	mgr.controllers["m1"] = &failingStatusController{
		// 返回零值状态 + 错误（模拟 SimulatedController 故障注入路径），ID 为空也必须同步 Connected=false。
		status: ports.ControllerStatus{Connected: false},
		err:    errors.New("控制器未连接"),
	}

	got := mgr.StatusAll(context.Background())
	require.Len(t, got, 1)
	require.False(t, got[0].Connected, "控制器返回已断开时不应沿用旧快照的 Connected=true")
	require.Equal(t, "m1", got[0].ID, "返回快照 ID 为空时应保留上次 ID")
	require.Equal(t, "测试-m1", got[0].Name, "返回快照 ID 为空时应保留上次 Name")
	require.Len(t, got[0].Axes, 1)
	require.Equal(t, 12.5, got[0].Axes[0].Position, "应保留上次成功快照的轴数据")
	require.Contains(t, got[0].LastError, "控制器未连接")
}

// TestMotionManager_MoveTo_已连接_位置更新成功 验证 Connect 后 MoveTo 调用成功，且位置已更新。
func TestMotionManager_MoveTo_已连接_位置更新成功(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())
	require.NoError(t, mgr.Connect(context.Background(), "m1"))

	// 调用 MoveTo 移动 X 轴到 90.0
	require.NoError(t, mgr.MoveTo(context.Background(), "m1", ports.AxisX, 90.0))

	// 通过 StatusAll 验证位置已更新（SimulatedController 瞬时移动）
	status := mgr.StatusAll(context.Background())
	require.Len(t, status, 1)
	require.Len(t, status[0].Axes, 1)
	require.Equal(t, 90.0, status[0].Axes[0].Position)
}

// TestMotionManager_Polling_状态变化_触发Publish 验证 StartPolling + 状态变化触发 bus.Publish。
func TestMotionManager_Polling_状态变化_触发Publish(t *testing.T) {
	mgr, bus, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())
	require.NoError(t, mgr.Connect(context.Background(), "m1"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr.StartPolling(ctx)
	defer mgr.Shutdown()

	// 等待首次轮询触发 Publish（lastSnapshot 从 nil 变为非空必触发）
	require.Eventually(t, func() bool {
		return len(bus.getPublished()) > 0
	}, 1*time.Second, 20*time.Millisecond, "首次轮询应触发 Publish")

	// 记录基线，触发状态变化（MoveTo 改变位置）
	baseline := len(bus.getPublished())
	require.NoError(t, mgr.MoveTo(context.Background(), "m1", ports.AxisX, 45.0))

	// 等待下一次 Publish（位置变化触发 snapshotChanged）
	require.Eventually(t, func() bool {
		return len(bus.getPublished()) > baseline
	}, 1*time.Second, 20*time.Millisecond, "状态变化应触发新的 Publish")

	// 验证 Publish 的 topic 与 payload 结构
	events := bus.getPublished()
	last := events[len(events)-1]
	require.Equal(t, "motion.status", last.topic)
	payload, ok := last.payload.(map[string]any)
	require.True(t, ok, "payload 应为 map[string]any")
	_, hasControllers := payload["controllers"]
	require.True(t, hasControllers, "payload 应包含 controllers 字段")
}

// TestMotionManager_DeleteProfile_默认_清理controller与Profile 验证 DeleteProfile 后 controller 与 Profile 均已删除。
func TestMotionManager_DeleteProfile_默认_清理controller与Profile(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())
	require.NoError(t, mgr.Connect(context.Background(), "m1"))

	require.NoError(t, mgr.DeleteProfile("m1"))

	// controller 应已删除
	mgr.mu.RLock()
	_, ok := mgr.controllers["m1"]
	mgr.mu.RUnlock()
	require.False(t, ok, "DeleteProfile 后 controller 应已从 map 删除")

	// Profile 也应已删除
	profiles := mgr.GetProfiles()
	require.Empty(t, profiles, "DeleteProfile 后 Profile 列表应为空")
}

// TestMotionManager_Shutdown_默认_清空controllers 验证 Shutdown 后 controllers 为空且 cancel 被清理。
func TestMotionManager_Shutdown_默认_清空controllers(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())
	require.NoError(t, mgr.Connect(context.Background(), "m1"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr.StartPolling(ctx)

	mgr.Shutdown()

	// controllers 应已清空
	mgr.mu.RLock()
	empty := len(mgr.controllers) == 0
	cancelNil := mgr.cancel == nil
	mgr.mu.RUnlock()
	require.True(t, empty, "Shutdown 后 controllers 应已清空")
	require.True(t, cancelNil, "Shutdown 后 cancel 应被置 nil")

	// 验证轮询 goroutine 已停止：等待一段时间后 bus 不应再收到新事件
	// （此验证通过 Shutdown 内部调用 cancel() 保证，此处不再重复等待）
}

// TestMotionManager_Connect_B140Factory未注册_返回错误 验证 B140Factory 未注册时返回错误。
func TestMotionManager_Connect_B140Factory未注册_返回错误(t *testing.T) {
	// 构造 B140 类型 Profile，但不注册 B140Factory
	path := filepath.Join(t.TempDir(), "motion-profiles.yaml")
	store := devmotion.NewProfileStore(path)
	b140Profile := ports.MotionControllerProfile{
		ID:      "b140-1",
		Name:    "B140 控制器",
		Type:    ports.ControllerTypeB140,
		Address: "192.168.1.100",
		Port:    23,
		Axes: []ports.AxisConfig{
			{Name: ports.AxisX, Enabled: true, Kind: ports.AxisKindRotary},
		},
	}
	require.NoError(t, store.Upsert(b140Profile))

	// 注意：此测试依赖全局 ports.B140Factory 状态。
	// Go 同包测试串行执行，无竞态；但跨包并行执行（go test ./... -parallel）时
	// 与 driver_test.go 的 init() 全局赋值存在耦合。
	// 测试隔离改进方案：将 B140Factory 改为通过 MotionManager 构造函数注入。
	// 当前为最小化改动，保留全局赋值模式。
	ports.B140Factory = nil
	defer func() {
		// 恢复全局变量：注入使用 nil logger 的 B140 工厂，
		// 保证后续测试若依赖 B140Factory 不会因 nil 而崩溃。
		ports.B140Factory = func(profile ports.MotionControllerProfile) ports.MotionController {
			return b140.NewB140Controller(profile, nil)
		}
	}()

	mgr := NewMotionManager(store, newMockEventBus(), &mockLogger{})
	err := mgr.Connect(context.Background(), "b140-1")
	require.Error(t, err)
	// 错误码断言：使用 errors.As 精确匹配 AppError.Code，替代旧的子串匹配。
	requireAppErrorCode(t, err, "MOTION_FACTORY_NOT_REGISTERED")
}

// TestMotionManager_Connect_未知类型_返回错误 验证未知控制器类型返回错误。
func TestMotionManager_Connect_未知类型_返回错误(t *testing.T) {
	path := filepath.Join(t.TempDir(), "motion-profiles.yaml")
	store := devmotion.NewProfileStore(path)
	unknownProfile := ports.MotionControllerProfile{
		ID:      "unknown-1",
		Name:    "未知控制器",
		Type:    "UNKNOWN-MC",
		Address: "127.0.0.1",
		Port:    23,
	}
	require.NoError(t, store.Upsert(unknownProfile))

	mgr := NewMotionManager(store, newMockEventBus(), &mockLogger{})
	err := mgr.Connect(context.Background(), "unknown-1")
	require.Error(t, err)
	// 错误码断言：未知类型应返回 MOTION_UNKNOWN_TYPE。
	requireAppErrorCode(t, err, "MOTION_UNKNOWN_TYPE")
}

// TestMotionManager_MoveTo_未连接_返回错误 验证未 Connect 时 MoveTo 返回错误。
func TestMotionManager_MoveTo_未连接_返回错误(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())

	err := mgr.MoveTo(context.Background(), "m1", ports.AxisX, 10.0)
	require.Error(t, err)
	// 错误码断言：控制器不存在时应返回 MOTION_CTRL_NOT_FOUND。
	requireAppErrorCode(t, err, "MOTION_CTRL_NOT_FOUND")
}

// TestMotionManager_UpsertProfile_已连接_应用新配置 验证 UpsertProfile 对已连接 controller 应用新配置。
//
// 注意：SimulatedController.ApplyConfig 仅更新内部 profile（简化为不断开重连），
// 不刷新 status.Name，因此通过 controller.GetProfile() 验证配置已生效。
func TestMotionManager_UpsertProfile_已连接_应用新配置(t *testing.T) {
	mgr, _, _ := newTestManager(t, makeProfile("m1", false))
	require.NoError(t, mgr.LoadProfiles())
	require.NoError(t, mgr.Connect(context.Background(), "m1"))

	// 更新 Profile（修改 Name）
	updated := makeProfile("m1", false)
	updated.Name = "更新后的名称"
	require.NoError(t, mgr.UpsertProfile(updated))

	// 验证 controller 的 profile 已通过 ApplyConfig 更新
	mgr.mu.RLock()
	ctrl := mgr.controllers["m1"]
	mgr.mu.RUnlock()
	require.NotNil(t, ctrl)
	require.Equal(t, "更新后的名称", ctrl.GetProfile().Name)
}

// TestMotionManager_LoadProfiles_AutoConnect_异步连接 验证 AutoConnect=true 的 Profile 异步连接。
func TestMotionManager_LoadProfiles_AutoConnect_异步连接(t *testing.T) {
	mgr, _, _ := newTestManager(t,
		makeProfile("m1", true),  // AutoConnect=true
		makeProfile("m2", false), // AutoConnect=false
	)
	require.NoError(t, mgr.LoadProfiles())

	// 等待异步 Connect 完成（SIMULATED-MC 连接为瞬时，但 goroutine 调度需要时间）
	require.Eventually(t, func() bool {
		mgr.mu.RLock()
		defer mgr.mu.RUnlock()
		_, ok := mgr.controllers["m1"]
		return ok
	}, 1*time.Second, 20*time.Millisecond, "AutoConnect=true 的 Profile 应异步连接")

	// m2 不应自动连接
	mgr.mu.RLock()
	_, m2ok := mgr.controllers["m2"]
	mgr.mu.RUnlock()
	require.False(t, m2ok, "AutoConnect=false 的 Profile 不应自动连接")
}
