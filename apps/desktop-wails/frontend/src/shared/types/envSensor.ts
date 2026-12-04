// W497 温湿度计（HMP60/HMP110 Modbus RTU）前端类型与常量定义。
//
// 与后端 envsensor 包出厂参数对齐：
//   - 默认波特率 19200
//   - 默认从站地址 240
//   - 默认数据位 8 / 停止位 2 / 校验位 N（19200 8N2）
//
// 后端服务名：w497/desktop-wails/adapters/inbound/wails.SettingsService
// （通过 SaveEnvSensorConfigFields 方法持久化）

/** 温湿度计默认串口号（参考实现使用 COM11）。 */
export const ENV_DEFAULT_PORT = 'COM11'

/** 温湿度计默认 Modbus 从站地址（HMP60/HMP110 出厂值）。 */
export const ENV_DEFAULT_SLAVE_ID = 240

/** 温湿度计默认波特率。 */
export const ENV_DEFAULT_BAUD_RATE = 19200

/** 温湿度计默认设备 ID（与后端 registerEnvSensorDevice 一致）。 */
export const ENV_DEFAULT_DEVICE_ID = 'env-1'

/**
 * 温湿度计允许的波特率列表。
 *
 * HMP60/HMP110 支持的 Modbus 通信波特率（附录 A.1 Table 53）：
 * 9600 / 19200 / 38400 / 57600。包含 4800 仅作兼容选项。
 */
export const ENV_BAUD_RATES = [4800, 9600, 19200, 38400, 57600] as const

/** Modbus 从站地址合法范围（1..247，248..255 为保留广播地址）。 */
export const ENV_SLAVE_ID_MIN = 1
export const ENV_SLAVE_ID_MAX = 247
