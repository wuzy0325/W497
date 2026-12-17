// Package wails 中的 connection_service.go 实现 ConnectionService 入站适配器。
//
// ConnectionService 暴露 CDP / 温湿度计 / 压力扫描阀（DAQ-P-1604）的运行时连接
// 切换能力给前端，弥补 App.Startup 期"按 autoConnect 静态注册"的不足——用户在
// 运行时修改串口/从站/波特率/网络参数后，无需重启应用即可立即切换真实/mock 驱动。
//
// 设计动机（用户反馈"温湿度计连接按钮都没有"）：
//   - 原本 SettingsService 只负责配置文件读写，没有 *device.Manager 引用，
//     无法在运行时切换驱动；
//   - 单独抽出 ConnectionService 而非塞进 SettingsService，是为了保持
//     "配置文件读写"与"运行时设备切换"两个职责分离（用户规则 4：可扩展性）；
//   - 命名与 MotionService / CDPService 对齐，前端 bindings 文件为
//     connectionservice.ts。
//
// 行为约定：
//   - Connect：先 Close 当前 ID 对应的设备（无论真实/mock），再 Register 真实
//     驱动；若真实驱动注册失败，**不回退 mock**，保持未连接状态并返回错误。
//     设计动机：回退 mock 会让前端先收 error 事件再收 online 事件，按钮显示
//     "已连接"但实际是 mock，用户无法区分真实连接与 mock 模式。保持未连接
//     让用户明确感知失败，可改正参数后重试，或点"断开"主动切 mock 恢复数据源；
//   - Disconnect：Close 当前设备 + Register mock 驱动（不是真正"断开"，而是
//     切换到 mock 模式让前端联调不停摆）；
//   - ID 冲突由 manager.Close + Register 序列保证：Close 后 ID 槽位释放，再
//     Register 不会触发"已注册"错误。
//
// 并发安全：所有方法委托 device.Manager，其内部 sync.RWMutex 保护 devices map。
package wails

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"w497/desktop-wails/adapters/outbound/device"
	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// ============================================================================
// ConnectionService 结构与构造函数
// ============================================================================

// ConnectionService 是 Wails v3 注册到前端的运行时连接切换服务。
//
// 持有 *device.Manager 引用，用于 Close + Register 切换驱动；不持有任何配置
// 状态（配置由 SettingsService 管理磁盘文件 + settingsStore 管理前端状态）。
type ConnectionService struct {
	mgr    *device.Manager
	logger ports.ILogger
}

// NewConnectionService 构造 ConnectionService 实例。
//
// 入参：
//   - mgr    ：设备管理器实例（由 App.Startup 构造，与 CDPService 共享同一实例）；
//   - logger：日志记录器（可为 nil）。
func NewConnectionService(mgr *device.Manager, logger ports.ILogger) *ConnectionService {
	return &ConnectionService{mgr: mgr, logger: logger}
}

// ============================================================================
// 温湿度计（HMP60/HMP110 Modbus RTU）运行时连接
// ============================================================================

// EnvSensorConnect 立即以真实驱动连接温湿度计。
//
// 行为：
//  1. 校验 deviceId/port 非空、slaveId 在 1..247、baudRate > 0；
//  2. 若该 ID 已注册设备（mock 或真实），先 Close 释放槽位；
//  3. Register 真实 env_sensor 驱动（port/baudRate/slaveId）；
//  4. 真实驱动注册失败时**不回退 mock**，保持未连接状态并返回错误
//     （避免 mock 数据误导用户以为已连接，详见文件头"行为约定"）。
//
// 入参：
//   - deviceId ：温湿度计设备 ID（与 settings.envDeviceId 一致）；
//   - port     ：串口号（如 "COM11"）；
//   - slaveId  ：Modbus 从站地址（1..247）；
//   - baudRate ：波特率（19200 等）。
//
// 使用 10s 超时 context：串口打开 + Modbus 首次握手可能较慢。
func (s *ConnectionService) EnvSensorConnect(
	deviceId string,
	port string,
	slaveId int,
	baudRate int,
) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}
	if port == "" {
		return fmt.Errorf("connection: 串口号不能为空")
	}
	if slaveId < 1 || slaveId > 247 {
		return fmt.Errorf("connection: Modbus 从站地址需在 1..247 范围内，当前 %d", slaveId)
	}
	if baudRate <= 0 {
		return fmt.Errorf("connection: 波特率必须为正数，当前 %d", baudRate)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. 关闭同 ID 已有设备（mock 或真实）并注册真实 env_sensor 驱动
	realCfg := ports.DeviceConfig{
		ID:         deviceId,
		Type:       ports.DeviceTypeEnvSensor,
		Driver:     "env_sensor",
		SampleRate: 2,
		Options: map[string]string{
			"port":     port,
			"baudRate": strconv.Itoa(baudRate),
			"slaveId":  strconv.Itoa(slaveId),
		},
	}
	if err := s.replaceDevice(ctx, realCfg, "温湿度计 Close 失败，继续尝试注册真实驱动"); err != nil {
		// 2. 真实驱动注册失败（串口打不开 / Modbus 握手失败 / 设备未通电）：
		//    不回退 mock，让设备保持未注册状态，前端 device.status 不会变 online。
		//    用户能明确感知"连接失败"，而非被 mock 数据误导以为已连接。
		//    如需恢复数据源，用户可点"断开"按钮主动切到 mock。
		//
		//    原实现回退 mock 会导致：前端先收到 error 事件再收到 online 事件，
		//    按钮显示"已连接"但实际是 mock，用户无法区分真实连接与 mock 模式。
		if s.logger != nil {
			s.logger.Warn("运行时切换温湿度计真实驱动失败，保持未连接状态",
				ports.F("deviceId", deviceId),
				ports.F("port", port),
				ports.F("err", err.Error()))
		}
		return fmt.Errorf("connection: 真实温湿度计驱动连接失败: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("温湿度计已切换到真实驱动",
			ports.F("deviceId", deviceId),
			ports.F("port", port),
			ports.F("slaveId", slaveId),
			ports.F("baudRate", baudRate))
	}
	return nil
}

// EnvSensorDisconnect 切换温湿度计到 mock 模式（运行时"断开真实设备"）。
//
// 行为：
//  1. Close 当前 ID 对应的设备（释放串口等资源）；
//  2. Register mock 驱动，让前端 EnvPanel 仍有数据源。
//
// 注：不真正"断开"设备槽位，因为 Dashboard EnvPanel 依赖该设备 ID 推送数据；
// 切换到 mock 后前端能立即看到模拟数据，避免空白。
func (s *ConnectionService) EnvSensorDisconnect(deviceId string) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 关闭当前设备（无论真实/mock）并注册 mock 驱动
	mockCfg := ports.DeviceConfig{
		ID:         deviceId,
		Type:       ports.DeviceTypeEnvSensor,
		Driver:     "mock",
		SampleRate: 2,
	}
	if err := s.replaceDevice(ctx, mockCfg, "温湿度计 Close 失败，继续注册 mock"); err != nil {
		return fmt.Errorf("connection: 切换到 mock 失败: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("温湿度计已切换到 mock 驱动", ports.F("deviceId", deviceId))
	}
	return nil
}

// ============================================================================
// CDP 压力校验仪运行时连接
// ============================================================================

// CDPConnect 立即以真实驱动连接 CDP 压力校验仪。
//
// 行为对齐 EnvSensorConnect：
//  1. 校验 deviceId/port/address 非空、baudRate > 0；
//  2. Close 当前 ID 设备（释放槽位）；
//  3. Register 真实 cdp 驱动（port/address/baudRate）；
//  4. 真实驱动注册失败时**不回退 mock**，保持未连接状态并返回错误
//     （与 EnvSensorConnect 同策略，避免 mock 数据误导用户）。
//
// 入参：
//   - deviceId ：CDP 设备 ID（与 settings.cdpDeviceId 一致）；
//   - port     ：串口号（如 "COM8"）；
//   - address  ：CDP 模块地址（如 "001"）；
//   - baudRate ：波特率（4800 等）。
func (s *ConnectionService) CDPConnect(
	deviceId string,
	port string,
	address string,
	baudRate int,
) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}
	if port == "" {
		return fmt.Errorf("connection: 串口号不能为空")
	}
	if address == "" {
		return fmt.Errorf("connection: 模块地址不能为空")
	}
	if baudRate <= 0 {
		return fmt.Errorf("connection: 波特率必须为正数，当前 %d", baudRate)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. 关闭同 ID 设备（mock 或真实）并注册真实 cdp 驱动
	realCfg := ports.DeviceConfig{
		ID:         deviceId,
		Type:       ports.DeviceTypeCDP,
		Driver:     "cdp",
		SampleRate: 1,
		Options: map[string]string{
			"port":     port,
			"baudRate": strconv.Itoa(baudRate),
			"address":  address,
		},
	}
	if err := s.replaceDevice(ctx, realCfg, "CDP Close 失败，继续尝试注册真实驱动"); err != nil {
		// 3. 真实驱动注册失败：不回退 mock，让用户明确感知连接失败。
		//    与 EnvSensorConnect 同策略：避免 mock 数据误导用户以为已连接。
		//    用户可点"断开"按钮主动切到 mock 恢复数据源。
		if s.logger != nil {
			s.logger.Warn("运行时切换 CDP 真实驱动失败，保持未连接状态",
				ports.F("deviceId", deviceId),
				ports.F("port", port),
				ports.F("err", err.Error()))
		}
		return fmt.Errorf("connection: 真实 CDP 驱动连接失败: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("CDP 已切换到真实驱动",
			ports.F("deviceId", deviceId),
			ports.F("port", port),
			ports.F("address", address),
			ports.F("baudRate", baudRate))
	}
	return nil
}

// CDPDisconnect 切换 CDP 到 mock 模式（运行时"断开真实设备"）。
//
// 行为对齐 EnvSensorDisconnect：Close + Register mock。
func (s *ConnectionService) CDPDisconnect(deviceId string) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mockCfg := ports.DeviceConfig{
		ID:         deviceId,
		Type:       ports.DeviceTypeCDP,
		Driver:     "mock",
		SampleRate: 1,
	}
	if err := s.replaceDevice(ctx, mockCfg, "CDP Close 失败，继续注册 mock"); err != nil {
		return fmt.Errorf("connection: 切换到 mock 失败: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("CDP 已切换到 mock 驱动", ports.F("deviceId", deviceId))
	}
	return nil
}

// ============================================================================
// 压力扫描阀（DAQ-P-1604）运行时连接
// ============================================================================

// replaceDevice 关闭同 ID 已注册设备并注册新配置。
//
// Close 失败仅记日志不阻塞后续 Register（Close 内部已从 Manager 移除槽位）。
func (s *ConnectionService) replaceDevice(
	ctx context.Context,
	cfg ports.DeviceConfig,
	closeWarnMsg string,
) error {
	if _, exists := s.mgr.Get(cfg.ID); exists {
		if err := s.mgr.Close(cfg.ID); err != nil && s.logger != nil {
			s.logger.Warn(closeWarnMsg,
				ports.F("deviceId", cfg.ID),
				ports.F("err", err.Error()))
		}
	}
	if err := s.mgr.Register(ctx, cfg); err != nil {
		return fmt.Errorf("connection: 注册设备 %s 失败: %w", cfg.ID, err)
	}
	return nil
}

// P1604Connect 立即以真实驱动连接 DAQ-P-1604 压力扫描阀。
//
// 行为对齐 EnvSensorConnect / CDPConnect：
//  1. 校验 deviceId/host 非空、port 在 1..65535、samplePeriodMs 在 10..1000、
//     unit 为支持的压力单位（psi/Pa/kPa/MPa/kgf/cm²）；
//  2. 若该 ID 已注册设备（mock 或真实），先 Close 释放槽位；
//  3. Register 真实 p1604 驱动（host/port/samplePeriodMs/unit）；
//  4. 真实驱动注册失败时**不回退 mock**，保持未连接状态并返回错误。
func (s *ConnectionService) P1604Connect(
	deviceId string,
	host string,
	port int,
	samplePeriodMs int,
	unit string,
) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}
	if strings.TrimSpace(host) == "" {
		return fmt.Errorf("connection: 设备 IP 不能为空")
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("connection: TCP 端口需在 1..65535 范围内，当前 %d", port)
	}
	if samplePeriodMs < p1604.MinSamplePeriodMs || samplePeriodMs > p1604.MaxSamplePeriodMs {
		return fmt.Errorf("connection: 采样周期需在 %d..%d ms 范围内，当前 %d",
			p1604.MinSamplePeriodMs, p1604.MaxSamplePeriodMs, samplePeriodMs)
	}
	canonicalUnit := p1604.DefaultUnit
	if trimmed := strings.TrimSpace(unit); trimmed != "" {
		normalized, ok := p1604.NormalizeUnit(trimmed)
		if !ok {
			return fmt.Errorf("connection: 不支持的压力单位 %q（支持: %s）",
				unit, strings.Join(p1604.SupportedUnits(), "/"))
		}
		canonicalUnit = normalized
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	realCfg := buildP1604DeviceConfig(
		deviceId, "p1604", strings.TrimSpace(host), port, samplePeriodMs, canonicalUnit)
	if err := s.replaceDevice(ctx, realCfg, "压力扫描阀 Close 失败，继续尝试注册真实驱动"); err != nil {
		// 真实驱动注册失败：不回退 mock，让用户明确感知连接失败。
		if s.logger != nil {
			s.logger.Warn("运行时切换压力扫描阀真实驱动失败，保持未连接状态",
				ports.F("deviceId", deviceId),
				ports.F("host", host),
				ports.F("port", port),
				ports.F("err", err.Error()))
		}
		return fmt.Errorf("connection: 真实压力扫描阀驱动连接失败: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("压力扫描阀已切换到真实驱动",
			ports.F("deviceId", deviceId),
			ports.F("host", host),
			ports.F("port", port),
			ports.F("samplePeriodMs", samplePeriodMs),
			ports.F("unit", canonicalUnit))
	}
	return nil
}

// P1604Disconnect 切换压力扫描阀到 mock 模式（运行时"断开真实设备"）。
//
// 行为对齐 EnvSensorDisconnect / CDPDisconnect：Close 当前设备 + Register mock 驱动，
// 让压力扫描阀页面仍有模拟数据源（mock 驱动固定 18 通道字段，单位 psi）。
func (s *ConnectionService) P1604Disconnect(deviceId string) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mockCfg := buildP1604DeviceConfig(deviceId, "mock", "", 0, 0, "")
	if err := s.replaceDevice(ctx, mockCfg, "压力扫描阀 Close 失败，继续注册 mock"); err != nil {
		return fmt.Errorf("connection: 切换到 mock 失败: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("压力扫描阀已切换到 mock 驱动", ports.F("deviceId", deviceId))
	}
	return nil
}

// CDPForceDisconnect 彻底断开 CDP（真正离线，不回退 mock）。
//
// 与 CDPDisconnect（切到 mock 模式）区分：本方法只 Close 当前设备、不重新注册
// mock 驱动。设备从 manager 中移除后，manager.Close 会发布 disconnected 状态事件，
// 前端状态指示灯转为"未连接"，校验仪页面不再有数据源。
//
// 适用场景：用户想要"完全无校验仪数据"（如拔掉硬件、切换测量对象、排查串口号占用）。
// 重新连接：点"立即连接"注册真实驱动，或点"切到模拟"恢复模拟数据源。
func (s *ConnectionService) CDPForceDisconnect(deviceId string) error {
	if s.mgr == nil {
		return fmt.Errorf("connection: 设备管理器未初始化")
	}
	if deviceId == "" {
		return fmt.Errorf("connection: deviceId 不能为空")
	}

	if _, exists := s.mgr.Get(deviceId); exists {
		if err := s.mgr.Close(deviceId); err != nil {
			if s.logger != nil {
				s.logger.Warn("CDP Close 失败",
					ports.F("deviceId", deviceId),
					ports.F("err", err.Error()))
			}
			return fmt.Errorf("connection: CDP 断开失败: %w", err)
		}
	}

	if s.logger != nil {
		s.logger.Info("CDP 已彻底断开（离线）", ports.F("deviceId", deviceId))
	}
	return nil
}
