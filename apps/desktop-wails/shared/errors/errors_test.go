package errors

import (
	stderrors "errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppError_WrapUnwrap(t *testing.T) {
	cause := stderrors.New("原始错误")
	e := New("DEV_OPEN_TIMEOUT", "设备打开超时").Wrap(cause)

	require.ErrorIs(t, e, cause)
	require.Equal(t, "DEV_OPEN_TIMEOUT", e.Code)
	require.Equal(t, "设备打开超时", e.Message)
	require.Equal(t, LevelError, e.Level)
}

func TestAppError_WithLevel(t *testing.T) {
	e := New("DEV_OFFLINE", "设备掉线").WithLevel(LevelCritical)
	require.Equal(t, LevelCritical, e.Level)
}

func TestAppError_ErrorString_WithoutCause(t *testing.T) {
	e := New("DB_INIT_FAIL", "数据库初始化失败")
	require.Equal(t, "[DB_INIT_FAIL] 数据库初始化失败", e.Error())
}

func TestAppError_ErrorString_WithCause(t *testing.T) {
	cause := stderrors.New("connection refused")
	e := New("DB_INIT_FAIL", "数据库初始化失败").Wrap(cause)
	require.Equal(t, "[DB_INIT_FAIL] 数据库初始化失败: connection refused", e.Error())
}

func TestAppError_AsTarget(t *testing.T) {
	e := New("PID_SATURATED", "PID 输出饱和")
	var target *AppError
	require.True(t, stderrors.As(e, &target))
	require.Equal(t, "PID_SATURATED", target.Code)
}
