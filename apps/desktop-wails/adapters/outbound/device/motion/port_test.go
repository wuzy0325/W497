// Package motion 中的 port_test.go 为 SimulatedController 的故障注入能力提供单元测试。
//
// 覆盖场景（I5 故障注入 API）：
//   - InjectConnectError：Connect 返回注入的 AppError，errors.As 匹配错误码；
//   - InjectMoveToError：MoveTo 返回注入的 AppError，errors.As 匹配错误码；
//   - InjectSlowResponse：MoveTo 实际耗时 >= 注入延迟；
//   - InjectDisconnectAfter：N 次调用成功后第 N+1 次因 connected=false 失败；
//   - InjectXXX(nil/0) 清除故障后恢复 happy path。
//
// 设计原则：
//   - 故障注入字段仅供测试使用，生产代码不调用 setter；
//   - 所有断言使用 require 包，失败立即终止以保证错误可读性；
//   - 时间断言使用 >= 比较，容忍调度抖动。
package motion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "w497/desktop-wails/shared/errors"
)

// makeSimProfile 构造测试用 Profile（SIMULATED-MC，启用 X 旋转轴）。
//
// 用于 port_test.go 中各故障注入用例的统一 Profile 构造。
func makeSimProfile() MotionControllerProfile {
	return MotionControllerProfile{
		ID:      "sim-1",
		Name:    "模拟控制器",
		Type:    ControllerTypeSimulated,
		Address: "127.0.0.1",
		Port:    23,
		Axes: []AxisConfig{
			{Name: AxisX, Enabled: true, Kind: AxisKindRotary},
		},
	}
}

// TestSimulated_InjectConnectError_返回注入错误 验证 InjectConnectError 后 Connect 返回注入的 AppError。
//
// 期望：
//   - Connect 返回非 nil 错误；
//   - errors.As 匹配 *apperrors.AppError；
//   - 错误码与注入值一致（MOTION_SIM_INJECT）。
func TestSimulated_InjectConnectError_返回注入错误(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	ctrl.InjectConnectError(apperrors.New("MOTION_SIM_INJECT", "注入故障"))

	err := ctrl.Connect(context.Background())

	// 断言 errors.As 匹配 AppError 类型与错误码
	require.Error(t, err)
	var appErr *apperrors.AppError
	require.True(t, errors.As(err, &appErr), "errors.As 应匹配 *apperrors.AppError")
	require.Equal(t, "MOTION_SIM_INJECT", appErr.Code)
	require.Equal(t, "注入故障", appErr.Message)
}

// TestSimulated_InjectConnectError_Nil清除故障 验证传入 nil 后 Connect 恢复 happy path。
//
// 期望：Connect 返回 nil，且 status.Connected=true。
func TestSimulated_InjectConnectError_Nil清除故障(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	// 先注入故障，再清除
	ctrl.InjectConnectError(apperrors.New("MOTION_SIM_INJECT", "临时故障"))
	ctrl.InjectConnectError(nil)

	err := ctrl.Connect(context.Background())

	require.NoError(t, err)
	status, err := ctrl.Status(context.Background())
	require.NoError(t, err)
	require.True(t, status.Connected, "清除故障后应恢复已连接状态")
}

// TestSimulated_InjectMoveToError_返回注入错误 验证 InjectMoveToError 后 MoveTo 返回注入的 AppError。
//
// 前置：先 Connect 成功（未注入 Connect 故障）。
// 期望：
//   - MoveTo 返回非 nil 错误；
//   - errors.As 匹配 *apperrors.AppError；
//   - 错误码与注入值一致（MOTION_SIM_MOVE_FAIL）。
func TestSimulated_InjectMoveToError_返回注入错误(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	ctrl.InjectMoveToError(apperrors.New("MOTION_SIM_MOVE_FAIL", "MoveTo 注入失败"))

	err := ctrl.MoveTo(context.Background(), AxisX, 10.0)

	require.Error(t, err)
	var appErr *apperrors.AppError
	require.True(t, errors.As(err, &appErr), "errors.As 应匹配 *apperrors.AppError")
	require.Equal(t, "MOTION_SIM_MOVE_FAIL", appErr.Code)
}

// TestSimulated_InjectMoveToError_Nil清除故障 验证传入 nil 后 MoveTo 恢复 happy path。
//
// 期望：MoveTo 返回 nil，且位置已更新到目标值。
func TestSimulated_InjectMoveToError_Nil清除故障(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	// 先注入故障，再清除
	ctrl.InjectMoveToError(apperrors.New("MOTION_SIM_MOVE_FAIL", "临时故障"))
	ctrl.InjectMoveToError(nil)

	err := ctrl.MoveTo(context.Background(), AxisX, 42.0)

	require.NoError(t, err)
	status, err := ctrl.Status(context.Background())
	require.NoError(t, err)
	require.Len(t, status.Axes, 1)
	require.Equal(t, 42.0, status.Axes[0].Position)
}

// TestSimulated_InjectSlowResponse_延迟生效 验证 InjectSlowResponse 后 MoveTo 实际耗时 >= 注入延迟。
//
// 期望：注入 100ms 延迟后，MoveTo 耗时 >= 100ms（允许调度抖动）。
func TestSimulated_InjectSlowResponse_延迟生效(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	ctrl.InjectSlowResponse(100 * time.Millisecond)

	start := time.Now()
	err := ctrl.MoveTo(context.Background(), AxisX, 1.0)
	elapsed := time.Since(start)

	require.NoError(t, err)
	// 允许 5ms 的调度抖动下限误差；主要验证延迟确实生效。
	require.GreaterOrEqual(t, elapsed, 95*time.Millisecond,
		"MoveTo 耗时 %v 应 >= 95ms（注入 100ms 延迟）", elapsed)
}

// TestSimulated_InjectSlowResponse_零值清除延迟 验证传入 0 后 MoveTo 恢复瞬时完成。
//
// 期望：MoveTo 耗时 < 50ms（远小于之前的 100ms 延迟）。
func TestSimulated_InjectSlowResponse_零值清除延迟(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	// 先注入延迟，再清除
	ctrl.InjectSlowResponse(100 * time.Millisecond)
	ctrl.InjectSlowResponse(0)

	start := time.Now()
	err := ctrl.MoveTo(context.Background(), AxisX, 1.0)
	elapsed := time.Since(start)

	require.NoError(t, err)
	require.Less(t, elapsed, 50*time.Millisecond,
		"清除延迟后 MoveTo 应瞬时完成，实际耗时 %v", elapsed)
}

// TestSimulated_InjectDisconnectAfter_第N次断线 验证注入第 3 次断线后，前 3 次成功、第 4 次失败。
//
// 语义：disconnectAfter=3 表示 3 次调用成功后，第 4 次因 connected=false 返回"未连接"错误。
// 期望：
//   - MoveTo 第 1/2/3 次返回 nil；
//   - MoveTo 第 4 次返回错误，且为 MOTION_SIM_NOT_CONNECTED（AppError）。
func TestSimulated_InjectDisconnectAfter_第N次断线(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	ctrl.InjectDisconnectAfter(3)

	// 前 3 次成功
	require.NoError(t, ctrl.MoveTo(context.Background(), AxisX, 1.0))
	require.NoError(t, ctrl.MoveTo(context.Background(), AxisX, 2.0))
	require.NoError(t, ctrl.MoveTo(context.Background(), AxisX, 3.0))

	// 第 4 次失败（断线后 connected=false）
	err := ctrl.MoveTo(context.Background(), AxisX, 4.0)
	require.Error(t, err)
	var appErr *apperrors.AppError
	require.True(t, errors.As(err, &appErr), "断线错误应为 *apperrors.AppError")
	require.Equal(t, "MOTION_SIM_NOT_CONNECTED", appErr.Code)
}

// TestSimulated_InjectDisconnectAfter_零值清除 验证传入 0 后断线行为清除。
//
// 期望：连续 5 次 MoveTo 全部成功（无断线触发）。
func TestSimulated_InjectDisconnectAfter_零值清除(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	// 先注入 2 次断线，再清除
	ctrl.InjectDisconnectAfter(2)
	ctrl.InjectDisconnectAfter(0)

	// 连续 5 次应全部成功（无断线）
	for i := 0; i < 5; i++ {
		require.NoError(t, ctrl.MoveTo(context.Background(), AxisX, float64(i)))
	}
}

// TestSimulated_InjectDisconnectAfter_Status共享计数器 验证 Status 也计入 disconnectAfter 计数。
//
// 语义：MoveTo 与 Status 共享 callCount，因此 Status 调用也会推进断线阈值。
// 期望：disconnectAfter=2 时，2 次 Status 后第 3 次 MoveTo 因断线失败。
func TestSimulated_InjectDisconnectAfter_Status共享计数器(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())
	require.NoError(t, ctrl.Connect(context.Background()))

	ctrl.InjectDisconnectAfter(2)

	// 2 次 Status 调用推进 callCount 到 2（未触发断线，因 2 不 > 2）
	_, err := ctrl.Status(context.Background())
	require.NoError(t, err)
	_, err = ctrl.Status(context.Background())
	require.NoError(t, err)

	// 第 3 次调用（MoveTo）推进 callCount 到 3，3 > 2 触发断线
	err = ctrl.MoveTo(context.Background(), AxisX, 1.0)
	require.Error(t, err)
	var appErr *apperrors.AppError
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, "MOTION_SIM_NOT_CONNECTED", appErr.Code)
}

// TestSimulated_HappyPath未注入故障 验证未调用任何 Inject setter 时，SimulatedController 行为不变。
//
// 这是回归测试：确保新增的故障注入字段（默认零值）不影响现有 happy path。
// 期望：Connect/MoveTo/MoveBy/Status 全部成功，且位置更新正确。
func TestSimulated_HappyPath未注入故障(t *testing.T) {
	ctrl := NewSimulatedController(makeSimProfile())

	// Connect 成功
	require.NoError(t, ctrl.Connect(context.Background()))

	// MoveTo 成功且位置更新
	require.NoError(t, ctrl.MoveTo(context.Background(), AxisX, 90.0))
	status, err := ctrl.Status(context.Background())
	require.NoError(t, err)
	require.Len(t, status.Axes, 1)
	require.Equal(t, 90.0, status.Axes[0].Position)

	// MoveBy 成功且位置叠加
	require.NoError(t, ctrl.MoveBy(context.Background(), AxisX, 10.0))
	status, err = ctrl.Status(context.Background())
	require.NoError(t, err)
	require.Equal(t, 100.0, status.Axes[0].Position)
}
