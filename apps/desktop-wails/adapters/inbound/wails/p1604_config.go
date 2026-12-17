package wails

import (
	"fmt"
	"strconv"
	"strings"

	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// validateP1604SettingsConfig 校验并规范化压力扫描阀启动配置。
//
// 校验 deviceId/host 非空、端口 1..65535、采样周期在设备允许范围内、压力单位为支持值。
func validateP1604SettingsConfig(cfg P1604SettingsConfig) (P1604SettingsConfig, error) {
	cfg.P1604DeviceId = strings.TrimSpace(cfg.P1604DeviceId)
	if cfg.P1604DeviceId == "" {
		return P1604SettingsConfig{}, fmt.Errorf("p1604: 设备 ID 不能为空")
	}
	cfg.P1604Host = strings.TrimSpace(cfg.P1604Host)
	if cfg.P1604Host == "" {
		return P1604SettingsConfig{}, fmt.Errorf("p1604: 设备 IP 不能为空")
	}
	if cfg.P1604Port < 1 || cfg.P1604Port > 65535 {
		return P1604SettingsConfig{}, fmt.Errorf("p1604: TCP 端口需在 1..65535 范围内，当前 %d", cfg.P1604Port)
	}
	if cfg.P1604SamplePeriodMs < p1604.MinSamplePeriodMs || cfg.P1604SamplePeriodMs > p1604.MaxSamplePeriodMs {
		return P1604SettingsConfig{}, fmt.Errorf("p1604: 采样周期需在 %d..%d ms 范围内，当前 %d",
			p1604.MinSamplePeriodMs, p1604.MaxSamplePeriodMs, cfg.P1604SamplePeriodMs)
	}
	unit, ok := p1604.NormalizeUnit(strings.TrimSpace(cfg.P1604Unit))
	if !ok {
		return P1604SettingsConfig{}, fmt.Errorf("p1604: 不支持的压力单位 %q（支持: %s）",
			cfg.P1604Unit, strings.Join(p1604.SupportedUnits(), "/"))
	}
	cfg.P1604Unit = unit
	return cfg, nil
}

// buildP1604DeviceConfig 构造压力扫描阀设备配置（真实 p1604 与 mock 共用）。
//
// driver 为 "mock" 时忽略网络参数，使用 mock 驱动；其余情况填充
// host / port / samplePeriodMs / unit 选项。SampleRate 固定 10Hz 作为
// BaseDevice 读循环节拍（实际设备数据流周期由 samplePeriodMs 控制）。
func buildP1604DeviceConfig(
	deviceID string,
	driver string,
	host string,
	port int,
	samplePeriodMs int,
	unit string,
) ports.DeviceConfig {
	if driver == "mock" {
		return ports.DeviceConfig{
			ID:         deviceID,
			Type:       ports.DeviceTypePressureScanner,
			Driver:     "mock",
			SampleRate: 10,
		}
	}
	return ports.DeviceConfig{
		ID:         deviceID,
		Type:       ports.DeviceTypePressureScanner,
		Driver:     driver,
		SampleRate: 10,
		Options: map[string]string{
			"host":           host,
			"port":           strconv.Itoa(port),
			"samplePeriodMs": strconv.Itoa(samplePeriodMs),
			"unit":           unit,
		},
	}
}
