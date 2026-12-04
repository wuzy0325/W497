package plcinverter

import (
	"fmt"
	"strconv"
	"time"
)

const (
	defaultPort    = 502
	defaultUnitID  = 255 // 现场 PLC 建议：上位机如必填，填 255
	defaultTimeout = 2 * time.Second
)

// Config PLC 网关变频器驱动配置。
type Config struct {
	Host      string        // PLC IP 地址
	Port      int           // TCP 端口，默认 502
	UnitID    byte          // Modbus 单元号/站号，默认 255（现场建议）
	Timeout   time.Duration // 单次请求超时
	LogFrames bool          // 是否打印原始收发帧（十六进制），用于现场排障

	RegisterMap RegisterMap // 寄存器映射（地址）
	Scaling     Scaling     // 原始值 → 工程量倍率
}

// ParseConfig 从 DeviceConfig.Options 解析连接参数。
//
// 支持键：
//   - host      ：PLC IP（必填）
//   - port      ：TCP 端口，默认 502
//   - unitId    ：Modbus 站号，默认 255（现场建议）
//   - timeoutMs ：单次请求超时，默认 2000
//   - logFrames ：是否打印原始帧，默认 false
//
// 现场未提供上位机心跳点，驱动不写入心跳；寄存器地址与倍率按点表默认值，
// 联调前须由 PLC 工程师确认报文偏移与功能码。
func ParseConfig(opts map[string]string) (Config, error) {
	host, ok := opts["host"]
	if !ok || host == "" {
		return Config{}, fmt.Errorf("plcinverter: 缺少 host 参数")
	}
	cfg := Config{
		Host:        host,
		Port:        defaultPort,
		UnitID:      defaultUnitID,
		Timeout:     defaultTimeout,
		RegisterMap: DefaultRegisterMap(),
		Scaling:     DefaultScaling(),
	}

	if v, ok := opts["port"]; ok && v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("plcinverter: 非法的 port %q", v)
		}
		cfg.Port = p
	}
	if v, ok := opts["unitId"]; ok && v != "" {
		u, err := strconv.Atoi(v)
		if err != nil || u < 1 || u > 255 {
			return Config{}, fmt.Errorf("plcinverter: 非法的 unitId %q", v)
		}
		cfg.UnitID = byte(u)
	}
	if v, ok := opts["timeoutMs"]; ok && v != "" {
		t, err := strconv.Atoi(v)
		if err != nil || t <= 0 {
			return Config{}, fmt.Errorf("plcinverter: 非法的 timeoutMs %q", v)
		}
		cfg.Timeout = time.Duration(t) * time.Millisecond
	}
	if v, ok := opts["logFrames"]; ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("plcinverter: 非法的 logFrames %q", v)
		}
		cfg.LogFrames = b
	}
	return cfg, nil
}
