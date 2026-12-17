// Package wails 中的 settings_service.go 实现 SettingsService 入站适配器。
//
// SettingsService 提供前端 settingsStore 与后端 App.Startup 之间的配置共享通道：
//   - 前端在 /settings 页保存 CDP 配置时，通过 SaveCDPConfig 方法写入磁盘文件；
//   - 前端在 /settings 页保存温湿度计配置时，通过 SaveEnvSensorConfig 方法写入磁盘文件；
//   - 前端在 /settings 或压力扫描阀页保存 DAQ-P-1604 配置时，通过 SaveP1604Config 写入磁盘文件；
//   - 后端 App.Startup 启动时调用 LoadCDPConfig / LoadEnvSensorConfig / LoadP1604Config
//     读取磁盘文件，按 autoConnect 标志决定注册真实驱动还是 mock 驱动。
//
// 设计取舍（spec add-cdp-pressure-calibrator Task 17，温湿度计与压力扫描阀对齐同一模式）：
//   - Wails v3 webview 的 localStorage 存储在 Chromium LevelDB 中，后端 Go 代码
//     无法直接读取。因此后端独立维护 JSON 文件（cdp-settings.json / env-sensor-settings.json /
//     p1604-settings.json），前端通过 Wails 调用写入。这是前后端共享配置的最简方案。
//   - 文件路径固定为 %APPDATA%/W497/<name>.json；若 APPDATA 不可用则回退到
//     可执行文件同级目录。
//   - 文件读写无锁（单进程单实例场景下足够）；多实例并发写入会丢失，但不影响启动。
//
// 用户规则映射：
//   - 规则 4：可扩展性——新增其它配置字段（如 dut）只需扩展 DTO 与文件读写逻辑；
//   - 规则 6：DTO 字段与前端 settingsStore 字段严格对齐（camelCase JSON tag）。
package wails

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"w497/desktop-wails/adapters/outbound/device/p1604"
	"w497/desktop-wails/ports"
)

// ============================================================================
// DTO 结构定义（与前端 settingsStore 字段对齐，camelCase JSON tag）
// ============================================================================

// CDPSettingsConfig CDP 压力校验仪配置 DTO。
//
// 字段命名与前端 settingsStore.ts 的 cdp* 字段严格对齐。
type CDPSettingsConfig struct {
	CDPDeviceId    string `json:"cdpDeviceId"`    // CDP 设备 ID（默认 "cdp-1"）
	CDPPort        string `json:"cdpPort"`        // CDP 串口号（如 "COM8"）
	CDPAddress     string `json:"cdpAddress"`     // CDP 模块地址（如 "001"）
	CDPBaudRate    int    `json:"cdpBaudRate"`    // CDP 波特率（默认 4800）
	CDPAutoConnect bool   `json:"cdpAutoConnect"` // 启动时是否自动注册真实 CDP 设备
}

// DefaultCDPSettingsConfig 返回默认 CDP 配置。
//
// 与前端 settingsStore DEFAULTS 保持一致：COM8 / 001 / 4800 / 不自动连接。
func DefaultCDPSettingsConfig() CDPSettingsConfig {
	return CDPSettingsConfig{
		CDPDeviceId:    "cdp-1",
		CDPPort:        "COM8",
		CDPAddress:     "001",
		CDPBaudRate:    4800,
		CDPAutoConnect: false,
	}
}

// EnvSensorSettingsConfig 温湿度计（HMP60/HMP110 Modbus RTU）配置 DTO。
//
// 字段命名与前端 settingsStore.ts 的 env* 字段严格对齐。
// 默认值对齐 envsensor 包出厂参数：19200 8N2 / 从站 240 / COM11。
type EnvSensorSettingsConfig struct {
	EnvDeviceId    string `json:"envDeviceId"`    // 温湿度计设备 ID（默认 "env-1"）
	EnvPort        string `json:"envPort"`        // 串口号（如 "COM11"）
	EnvSlaveId     int    `json:"envSlaveId"`     // Modbus 从站地址（1..247，默认 240）
	EnvBaudRate    int    `json:"envBaudRate"`    // 波特率（默认 19200）
	EnvAutoConnect bool   `json:"envAutoConnect"` // 启动时是否自动注册真实驱动
}

// DefaultEnvSensorSettingsConfig 返回默认温湿度计配置。
//
// 与前端 settingsStore DEFAULTS 及 envsensor 包出厂参数保持一致：
// COM11 / 19200 / 从站 240 / 不自动连接。
func DefaultEnvSensorSettingsConfig() EnvSensorSettingsConfig {
	return EnvSensorSettingsConfig{
		EnvDeviceId:    "env-1",
		EnvPort:        "COM11",
		EnvSlaveId:     240,
		EnvBaudRate:    19200,
		EnvAutoConnect: false,
	}
}

// P1604SettingsConfig DAQ-P-1604 压力扫描阀配置 DTO。
//
// 字段命名与前端 settingsStore.ts 的 p1604* 字段严格对齐。
type P1604SettingsConfig struct {
	P1604DeviceId       string `json:"p1604DeviceId"`       // 设备 ID（默认 "p1604-1"）
	P1604Host           string `json:"p1604Host"`           // 设备 IP（默认 "192.168.3.101"）
	P1604Port           int    `json:"p1604Port"`           // TCP 端口（默认 9000）
	P1604SamplePeriodMs int    `json:"p1604SamplePeriodMs"` // 数据流采样周期 ms（默认 100）
	P1604Unit           string `json:"p1604Unit"`           // 压力单位（默认 "psi"）
	P1604AutoConnect    bool   `json:"p1604AutoConnect"`    // 启动时是否自动注册真实驱动
}

// DefaultP1604SettingsConfig 返回默认压力扫描阀配置。
//
// 与前端 settingsStore DEFAULTS 及 p1604 包出厂参数保持一致。
func DefaultP1604SettingsConfig() P1604SettingsConfig {
	return P1604SettingsConfig{
		P1604DeviceId:       "p1604-1",
		P1604Host:           p1604.DefaultHost,
		P1604Port:           p1604.DefaultPort,
		P1604SamplePeriodMs: p1604.DefaultSamplePeriodMs,
		P1604Unit:           p1604.DefaultUnit,
		P1604AutoConnect:    false,
	}
}

// ============================================================================
// SettingsService 结构与构造函数
// ============================================================================

// SettingsService 是 Wails v3 注册到前端的设置服务。
//
// 承载 CDP、温湿度计与压力扫描阀三类设备配置的持久化；后续可扩展为通用设置同步通道。
type SettingsService struct {
	logger        ports.ILogger
	filePath      string // cdp-settings.json 绝对路径
	envFilePath   string // env-sensor-settings.json 绝对路径
	p1604FilePath string // p1604-settings.json 绝对路径
}

// NewSettingsService 构造 SettingsService 实例。
//
// 文件路径解析规则：
//   - 优先 %APPDATA%/W497/<name>.json（Windows 标准）；
//   - APPDATA 不可用时回退到可执行文件同级目录；
//   - 不主动创建父目录，由各 Save*Config 按需创建。
func NewSettingsService(logger ports.ILogger) *SettingsService {
	return &SettingsService{
		logger:        logger,
		filePath:      resolveSettingsPath("cdp-settings.json"),
		envFilePath:   resolveSettingsPath("env-sensor-settings.json"),
		p1604FilePath: resolveSettingsPath("p1604-settings.json"),
	}
}

// FilePath 暴露 CDP 配置文件路径供 App.Startup 复用。
func (s *SettingsService) FilePath() string { return s.filePath }

// EnvFilePath 暴露温湿度计配置文件路径供 App.Startup 复用。
func (s *SettingsService) EnvFilePath() string { return s.envFilePath }

// ============================================================================
// 通用 JSON 配置读写
// ============================================================================

// loadSettingsConfig 从磁盘读取 JSON 配置并反序列化到 defaults 的副本。
//
// 行为：
//   - 文件不存在：返回默认配置 + nil 错误（首次启动场景）；
//   - 文件读取/解析失败：返回默认配置 + 包装后的错误；
//   - 文件存在且解析成功：返回配置 + nil。
func loadSettingsConfig[T any](path string, defaults T) (T, error) {
	cfg := defaults
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("settings: 读取配置文件 %s 失败: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaults, fmt.Errorf("settings: 解析配置文件 %s 失败: %w", path, err)
	}
	return cfg, nil
}

// saveSettingsConfig 将配置原子写入磁盘：自动创建父目录 + 临时文件 + Rename 替换。
func saveSettingsConfig(path string, cfg any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("settings: 创建配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: 序列化配置失败: %w", err)
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("settings: 写入配置临时文件 %s 失败: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("settings: 替换配置文件 %s 失败: %w", path, err)
	}
	return nil
}

// ============================================================================
// CDP 配置读写
// ============================================================================

// LoadCDPConfig 从磁盘读取 CDP 配置（文件不存在时返回默认配置）。
func (s *SettingsService) LoadCDPConfig() (CDPSettingsConfig, error) {
	return loadSettingsConfig(s.filePath, DefaultCDPSettingsConfig())
}

// SaveCDPConfig 将 CDP 配置原子写入磁盘。
func (s *SettingsService) SaveCDPConfig(cfg CDPSettingsConfig) error {
	if err := saveSettingsConfig(s.filePath, cfg); err != nil {
		return err
	}
	if s.logger != nil {
		s.logger.Info("CDP 配置已保存",
			ports.F("path", s.filePath),
			ports.F("autoConnect", cfg.CDPAutoConnect),
			ports.F("port", cfg.CDPPort),
			ports.F("address", cfg.CDPAddress))
	}
	return nil
}

// SaveCDPConfigFields 是面向 Wails 暴露的便捷方法，按字段接收参数。
//
// Wails v3 默认不支持直接传递 struct（部分版本支持），为兼容性使用拆参形式。
// 字段顺序与前端 settingsService.saveCDPConfig 调用一致。
func (s *SettingsService) SaveCDPConfigFields(
	cdpDeviceId string,
	cdpPort string,
	cdpAddress string,
	cdpBaudRate int,
	cdpAutoConnect bool,
) error {
	cfg := CDPSettingsConfig{
		CDPDeviceId:    cdpDeviceId,
		CDPPort:        cdpPort,
		CDPAddress:     cdpAddress,
		CDPBaudRate:    cdpBaudRate,
		CDPAutoConnect: cdpAutoConnect,
	}
	return s.SaveCDPConfig(cfg)
}

// ============================================================================
// 温湿度计配置读写
// ============================================================================

// LoadEnvSensorConfig 从磁盘读取温湿度计配置（文件不存在时返回默认配置）。
func (s *SettingsService) LoadEnvSensorConfig() (EnvSensorSettingsConfig, error) {
	return loadSettingsConfig(s.envFilePath, DefaultEnvSensorSettingsConfig())
}

// SaveEnvSensorConfig 将温湿度计配置原子写入磁盘。
func (s *SettingsService) SaveEnvSensorConfig(cfg EnvSensorSettingsConfig) error {
	if err := saveSettingsConfig(s.envFilePath, cfg); err != nil {
		return err
	}
	if s.logger != nil {
		s.logger.Info("温湿度计配置已保存",
			ports.F("path", s.envFilePath),
			ports.F("autoConnect", cfg.EnvAutoConnect),
			ports.F("port", cfg.EnvPort),
			ports.F("slaveId", cfg.EnvSlaveId))
	}
	return nil
}

// SaveEnvSensorConfigFields 面向 Wails 暴露的拆参形式，与前端 saveEnvSensorConfig 调用对齐。
//
// Wails v3 兼容性考虑使用拆参（与 SaveCDPConfigFields 同模式）。
func (s *SettingsService) SaveEnvSensorConfigFields(
	envDeviceId string,
	envPort string,
	envSlaveId int,
	envBaudRate int,
	envAutoConnect bool,
) error {
	cfg := EnvSensorSettingsConfig{
		EnvDeviceId:    envDeviceId,
		EnvPort:        envPort,
		EnvSlaveId:     envSlaveId,
		EnvBaudRate:    envBaudRate,
		EnvAutoConnect: envAutoConnect,
	}
	return s.SaveEnvSensorConfig(cfg)
}

// ============================================================================
// 压力扫描阀（DAQ-P-1604）配置读写
// ============================================================================

// LoadP1604Config 从磁盘读取压力扫描阀配置（文件不存在时返回默认配置）。
func (s *SettingsService) LoadP1604Config() (P1604SettingsConfig, error) {
	return loadSettingsConfig(s.p1604FilePath, DefaultP1604SettingsConfig())
}

// SaveP1604Config 校验后将压力扫描阀配置原子写入磁盘。
func (s *SettingsService) SaveP1604Config(cfg P1604SettingsConfig) error {
	validated, err := validateP1604SettingsConfig(cfg)
	if err != nil {
		return err
	}
	if err := saveSettingsConfig(s.p1604FilePath, validated); err != nil {
		return fmt.Errorf("p1604: %w", err)
	}
	if s.logger != nil {
		s.logger.Info("压力扫描阀配置已保存",
			ports.F("path", s.p1604FilePath),
			ports.F("autoConnect", validated.P1604AutoConnect),
			ports.F("host", validated.P1604Host),
			ports.F("port", validated.P1604Port),
			ports.F("unit", validated.P1604Unit))
	}
	return nil
}

// SaveP1604ConfigFields 面向 Wails 暴露的拆参形式，与前端 saveP1604Config 调用对齐。
//
// Wails v3 兼容性考虑使用拆参（与 SaveCDPConfigFields / SaveEnvSensorConfigFields 同模式）。
func (s *SettingsService) SaveP1604ConfigFields(
	p1604DeviceId string,
	p1604Host string,
	p1604Port int,
	p1604SamplePeriodMs int,
	p1604Unit string,
	p1604AutoConnect bool,
) error {
	cfg := P1604SettingsConfig{
		P1604DeviceId:       p1604DeviceId,
		P1604Host:           p1604Host,
		P1604Port:           p1604Port,
		P1604SamplePeriodMs: p1604SamplePeriodMs,
		P1604Unit:           p1604Unit,
		P1604AutoConnect:    p1604AutoConnect,
	}
	return s.SaveP1604Config(cfg)
}

// resolveSettingsPath 解析 %APPDATA%/W497/<filename> 的绝对路径。
//
// 抽出公共逻辑供 CDP / 温湿度计 / 压力扫描阀复用（用户规则 4：可扩展性）。
// APPDATA 不可用时回退到可执行文件同级目录，保证非标准环境也能运行。
func resolveSettingsPath(filename string) string {
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		return filepath.Join(appdata, "W497", filename)
	}
	exe, err := os.Executable()
	if err != nil {
		return filename
	}
	return filepath.Join(filepath.Dir(exe), filename)
}
