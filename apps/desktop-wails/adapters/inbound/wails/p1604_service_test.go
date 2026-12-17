package wails

import (
	"context"
	"math"
	"testing"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// TestP1604ServiceMockMode 验证 mock 模式下快照读取、零点校准与单位切换路径。
func TestP1604Service_MockMode_ReturnsSnapshotAndSupportsOperations(t *testing.T) {
	logger := noopLogger{}
	factory := device.NewFactory(logger)
	mgr := device.NewManager(factory, nil, logger)

	const devID = "p1604-test-1"
	if err := mgr.Register(context.Background(), ports.DeviceConfig{
		ID:         devID,
		Type:       ports.DeviceTypePressureScanner,
		Driver:     "mock",
		SampleRate: 10,
	}); err != nil {
		t.Fatalf("注册 mock 压力扫描阀失败: %v", err)
	}
	defer mgr.CloseAll()

	svc := NewP1604Service(mgr, logger)

	snap, err := svc.P1604GetSnapshot(devID)
	if err != nil {
		t.Fatalf("P1604GetSnapshot 在 mock 模式不应报错: %v", err)
	}
	if snap.DeviceID != devID {
		t.Errorf("DeviceID = %q, want %q", snap.DeviceID, devID)
	}
	if snap.Unit != p1604.DefaultUnit {
		t.Errorf("Unit = %q, want %q", snap.Unit, p1604.DefaultUnit)
	}
	if len(snap.Values) != p1604.NumChannels {
		t.Fatalf("Values 长度 = %d, want %d", len(snap.Values), p1604.NumChannels)
	}
	if snap.Values[p1604.ChannelAtmPressure] < 100000 || snap.Values[p1604.ChannelAtmPressure] > 103000 {
		t.Errorf("大气压应约 101325 Pa，实际 %v", snap.Values[p1604.ChannelAtmPressure])
	}
	if snap.Values[p1604.ChannelAtmTemperature] < 20 || snap.Values[p1604.ChannelAtmTemperature] > 30 {
		t.Errorf("大气温度应在合理范围，实际 %v", snap.Values[p1604.ChannelAtmTemperature])
	}
	if snap.Timestamp <= 0 {
		t.Errorf("Timestamp 应为正毫秒时间戳，实际 %d", snap.Timestamp)
	}

	if err := svc.P1604ZeroCalibrate(devID); err != nil {
		t.Fatalf("P1604ZeroCalibrate 在 mock 模式不应报错: %v", err)
	}
	beforePsi := snap.Values[15]
	if err := svc.P1604SetUnit(devID, "kpa"); err != nil {
		t.Fatalf("P1604SetUnit 在 mock 模式不应报错: %v", err)
	}
	// mock 模式切换单位后，快照单位应同步更新为规范化单位名，压力通道按 EU 系数换算
	snap2, err := svc.P1604GetSnapshot(devID)
	if err != nil {
		t.Fatalf("切换单位后 P1604GetSnapshot 失败: %v", err)
	}
	if snap2.Unit != "kPa" {
		t.Errorf("切换单位后快照 Unit = %q, want %q", snap2.Unit, "kPa")
	}
	if math.Abs(snap2.Values[15]) <= math.Abs(beforePsi)*6 {
		t.Errorf("切换为 kPa 后 CH16 压力应放大约 6.89 倍: psi=%v kPa=%v", beforePsi, snap2.Values[15])
	}
	if err := svc.P1604SetUnit(devID, "bar"); err == nil {
		t.Fatal("P1604SetUnit 非法单位应返回错误")
	}
	if err := svc.P1604ZeroCalibrate("nonexistent"); err == nil {
		t.Fatal("未注册设备应返回错误")
	}
}

// TestP1604ServiceTypeMismatch 验证设备类型不匹配时返回错误。
func TestP1604ServiceTypeMismatch_WrongDeviceType_ReturnsError(t *testing.T) {
	logger := noopLogger{}
	factory := device.NewFactory(logger)
	mgr := device.NewManager(factory, nil, logger)

	const devID = "cdp-not-p1604"
	if err := mgr.Register(context.Background(), ports.DeviceConfig{
		ID:         devID,
		Type:       ports.DeviceTypeCDP,
		Driver:     "mock",
		SampleRate: 1,
	}); err != nil {
		t.Fatalf("注册 mock CDP 设备失败: %v", err)
	}
	defer mgr.CloseAll()

	svc := NewP1604Service(mgr, logger)
	if _, err := svc.P1604GetSnapshot(devID); err == nil {
		t.Fatal("设备类型不匹配应返回错误")
	}
}

// TestSettingsService_P1604Config_ValidatesAndRoundTrips 验证压力扫描阀配置保存前校验与持久化往返。
func TestSettingsService_P1604Config_ValidatesAndRoundTrips(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	svc := NewSettingsService(nil)

	// 文件不存在时返回默认配置
	cfg, err := svc.LoadP1604Config()
	if err != nil {
		t.Fatalf("文件不存在时不应报错: %v", err)
	}
	if cfg.P1604Host != p1604.DefaultHost || cfg.P1604Port != p1604.DefaultPort {
		t.Fatalf("默认配置不符合预期: %+v", cfg)
	}

	// 非法输入应被拒绝
	invalidCases := []P1604SettingsConfig{
		{P1604DeviceId: "", P1604Host: "192.168.3.101", P1604Port: 9000, P1604SamplePeriodMs: 100, P1604Unit: "psi"},
		{P1604DeviceId: "p1604-1", P1604Host: "  ", P1604Port: 9000, P1604SamplePeriodMs: 100, P1604Unit: "psi"},
		{P1604DeviceId: "p1604-1", P1604Host: "192.168.3.101", P1604Port: 0, P1604SamplePeriodMs: 100, P1604Unit: "psi"},
		{P1604DeviceId: "p1604-1", P1604Host: "192.168.3.101", P1604Port: 9000, P1604SamplePeriodMs: 5, P1604Unit: "psi"},
		{P1604DeviceId: "p1604-1", P1604Host: "192.168.3.101", P1604Port: 9000, P1604SamplePeriodMs: 100, P1604Unit: "bar"},
	}
	for i, bad := range invalidCases {
		if err := svc.SaveP1604Config(bad); err == nil {
			t.Errorf("非法配置 case %d 应返回错误: %+v", i, bad)
		}
	}

	// 合法配置保存后可读回，单位规范化为标准大小写
	valid := P1604SettingsConfig{
		P1604DeviceId:       "p1604-2",
		P1604Host:           " 192.168.3.102 ",
		P1604Port:           9100,
		P1604SamplePeriodMs: 50,
		P1604Unit:           "kpa",
		P1604AutoConnect:    true,
	}
	if err := svc.SaveP1604Config(valid); err != nil {
		t.Fatalf("合法配置保存失败: %v", err)
	}
	loaded, err := svc.LoadP1604Config()
	if err != nil {
		t.Fatalf("读取已保存配置失败: %v", err)
	}
	if loaded.P1604DeviceId != "p1604-2" || loaded.P1604Host != "192.168.3.102" ||
		loaded.P1604Port != 9100 || loaded.P1604SamplePeriodMs != 50 ||
		loaded.P1604Unit != "kPa" || !loaded.P1604AutoConnect {
		t.Fatalf("读回配置不符合预期: %+v", loaded)
	}
}
