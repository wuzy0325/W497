// W497 DAQ-P-1604 压力扫描阀前端类型与常量定义。
//
// 与后端 wails.P1604Service 暴露的 DTO 字段严格对齐（camelCase）：
//   - P1604Snapshot       ↔ P1604SnapshotDTO
//   - P1604ScanResult     ↔ P1604ScanResultDTO
//
// 与后端 p1604 包默认值对齐：默认 IP 192.168.3.101、TCP 端口 9000、
// 数据流采样周期 100ms（10Hz）、默认压力单位 psi。

/** 支持的压力单位（与后端 p1604.SupportedUnits 顺序一致）。 */
export type P1604PressureUnit = 'psi' | 'Pa' | 'kPa' | 'MPa' | 'kgf/cm²'

/** 18 通道实时快照（CH1~CH16 压力 + CH17 大气压 + CH18 大气温）。 */
export interface P1604Snapshot {
  /** 设备 ID。 */
  deviceId: string
  /** 采样时间戳（Unix 毫秒）。 */
  ts: number
  /** CH1~CH16 当前压力单位（由设备硬件 EU 系数同步）。 */
  unit: string
  /** 长度 18：下标 0~15=CH1~CH16 压力，16=大气压(Pa)，17=大气温(°C)。 */
  values: number[]
}

/** 压力扫描阀连接配置表单值（与 settingsStore.p1604* 字段严格对齐）。 */
export interface PressureScannerFormValues {
  p1604Host: string
  p1604Port: number
  p1604SamplePeriodMs: number
  p1604Unit: P1604PressureUnit
  p1604AutoConnect: boolean
}

/** UDP 广播发现的设备信息。 */
export interface P1604ScanResult {
  id: string
  name: string
  address: string
  port: number
  macAddress?: string
  serialNumber?: string
  firmwareVersion?: string
}

/** 默认设备 ID（与后端 DefaultP1604SettingsConfig 一致）。 */
export const P1604_DEFAULT_DEVICE_ID = 'p1604-1'

/** DAQ-P-1604 出厂默认 IP。 */
export const P1604_DEFAULT_HOST = '192.168.3.101'

/** 默认 TCP 端口。 */
export const P1604_DEFAULT_PORT = 9000

/** 默认数据流采样周期（毫秒，10Hz）。 */
export const P1604_DEFAULT_SAMPLE_PERIOD_MS = 100

/** 默认压力单位。 */
export const P1604_DEFAULT_UNIT: P1604PressureUnit = 'psi'

/** 支持的压力单位列表（与后端 p1604.UnitCoefficients 一致）。 */
export const P1604_UNITS: P1604PressureUnit[] = ['psi', 'Pa', 'kPa', 'MPa', 'kgf/cm²']

/** 采样周期范围（毫秒），与后端 p1604.MinSamplePeriodMs/MaxSamplePeriodMs 一致。 */
export const P1604_SAMPLE_PERIOD_MIN_MS = 10
export const P1604_SAMPLE_PERIOD_MAX_MS = 1000

/** TCP 端口合法范围。 */
export const P1604_PORT_MIN = 1
export const P1604_PORT_MAX = 65535

/** 压力通道数（CH1~CH16）。 */
export const P1604_NUM_PRESSURE_CHANNELS = 16

/** 总通道数（18）。 */
export const P1604_CHANNEL_COUNT = 18

/** 大气压力在 values 中的下标（CH17）。 */
export const P1604_ATM_PRESSURE_INDEX = 16

/** 大气温度在 values 中的下标（CH18）。 */
export const P1604_ATM_TEMPERATURE_INDEX = 17
