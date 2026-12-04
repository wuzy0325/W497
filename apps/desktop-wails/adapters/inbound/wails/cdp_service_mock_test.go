// Package wails 的 CDP 服务 mock 模式回归测试。
//
// 背景：CDP 设备在无真实压力校验仪硬件（或 CDPAutoConnect=false）时以 mock 驱动运行，
// 底层 driver 为 *mock.Driver。此前协议级查询方法（CDPReadRange / CDPReadSoftwareVersion /
// CDPReadSensorType / CDPGetDeviceInfo）断言 *cdp.Driver 失败，导致每次进入校验仪页面
// 都打印 "底层驱动非 cdp.Driver（可能是 mock 模式）" 的 Binding 错误日志。
//
// 本测试验证修复后：mock 模式下这些方法返回兜底默认值而非报错。
package wails

import (
	"context"
	"testing"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/ports"
)

// noopLogger 满足 ports.ILogger 的最小实现，用于测试。
type noopLogger struct{}

func (noopLogger) Debug(string, ...ports.LogField)      {}
func (noopLogger) Info(string, ...ports.LogField)       {}
func (noopLogger) Warn(string, ...ports.LogField)       {}
func (noopLogger) Error(string, ...ports.LogField)      {}
func (noopLogger) With(...ports.LogField) ports.ILogger { return noopLogger{} }

// TestCDPServiceMockModeReturnsDefaults 验证 CDP 设备处于 mock 模式时，
// 协议级查询方法返回兜底默认值而非报错。
func TestCDPServiceMockModeReturnsDefaults(t *testing.T) {
	logger := noopLogger{}
	factory := device.NewFactory(logger)
	mgr := device.NewManager(factory, nil, logger)

	const devID = "cdp-test-1"
	if err := mgr.Register(context.Background(), ports.DeviceConfig{
		ID:         devID,
		Type:       ports.DeviceTypeCDP,
		Driver:     "mock",
		SampleRate: 1,
	}); err != nil {
		t.Fatalf("注册 mock CDP 设备失败: %v", err)
	}
	defer mgr.CloseAll()

	svc := NewCDPService(mgr, logger)

	// CDPReadRange 应返回兜底量程（0~200 kPa，表压 G）
	rng, err := svc.CDPReadRange(devID)
	if err != nil {
		t.Fatalf("CDPReadRange 在 mock 模式不应报错: %v", err)
	}
	if rng.Unit != "KPA" || rng.SensorType != "G" {
		t.Errorf("CDPReadRange 兜底数据不符预期: %+v", rng)
	}

	// CDPReadSoftwareVersion 应返回非空兜底版本
	ver, err := svc.CDPReadSoftwareVersion(devID)
	if err != nil || ver == "" {
		t.Fatalf("CDPReadSoftwareVersion 在 mock 模式不应报错: err=%v ver=%q", err, ver)
	}

	// CDPReadSensorType 应返回兜底类型 G
	st, err := svc.CDPReadSensorType(devID)
	if err != nil || st != "G" {
		t.Fatalf("CDPReadSensorType 在 mock 模式不应报错: err=%v st=%q", err, st)
	}

	// CDPGetDeviceInfo 应返回兜底综合信息
	info, err := svc.CDPGetDeviceInfo(devID)
	if err != nil {
		t.Fatalf("CDPGetDeviceInfo 在 mock 模式不应报错: %v", err)
	}
	if info.SoftwareVersion == "" || info.SensorType != "G" {
		t.Errorf("CDPGetDeviceInfo 兜底数据不符预期: %+v", info)
	}
}

// TestCDPServiceMockModeReadMeasurementWorks 验证 mock 模式下测量读取路径
// （dev.Read → BaseDevice → mock.ReadOnce）仍正常工作，返回约 101325 Pa。
func TestCDPServiceMockModeReadMeasurementWorks(t *testing.T) {
	logger := noopLogger{}
	factory := device.NewFactory(logger)
	mgr := device.NewManager(factory, nil, logger)

	const devID = "cdp-test-2"
	if err := mgr.Register(context.Background(), ports.DeviceConfig{
		ID:         devID,
		Type:       ports.DeviceTypeCDP,
		Driver:     "mock",
		SampleRate: 1,
	}); err != nil {
		t.Fatalf("注册 mock CDP 设备失败: %v", err)
	}
	defer mgr.CloseAll()

	svc := NewCDPService(mgr, logger)
	m, err := svc.CDPReadMeasurement(devID)
	if err != nil {
		t.Fatalf("CDPReadMeasurement 在 mock 模式不应报错: %v", err)
	}
	if m.Unit != "KPA" {
		t.Errorf("CDPReadMeasurement 单位应为 KPA，实际 %q", m.Unit)
	}
	if m.ValuePa < 100000 || m.ValuePa > 103000 {
		t.Errorf("CDPReadMeasurement 压力应约 101325 Pa，实际 %v", m.ValuePa)
	}
}
