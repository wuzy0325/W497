// W497 CDP 模块式压力校验仪前端类型定义。
//
// 与后端 wails.CDPService 暴露的 DTO 字段严格对齐（camelCase）：
//   - CDPMeasurement    ↔ CDPMeasurementDTO
//   - CDPRange          ↔ CDPRangeDTO
//   - CDPDeviceInfo     ↔ CDPDeviceInfoDTO
//
// 后端服务名：w497/desktop-wails/adapters/inbound/wails.CDPService

/** 压力单位枚举。 */
export type CDPUnit = 'KPA' | 'MPA' | 'PA' | ''

/** 传感器类型：A=绝压, D=差压, G=表压。 */
export type CDPSensorType = 'A' | 'D' | 'G' | ''

/** 实时测量值。 */
export interface CDPMeasurement {
  /** 设备返回的原始数值（未做单位换算）。 */
  value: number
  /** 单位字符串（"KPA" / "MPA" / ""）。 */
  unit: CDPUnit
  /** 归一化为 Pa 的压力值（KPA × 1000 / MPA × 1e6）。 */
  valuePa: number
}

/** 量程信息。 */
export interface CDPRange {
  /** 量程最小值（含单位，如 "-2.5000KPA"）。 */
  minValue: string
  /** 量程最大值（含单位，如 "2.5000KPA"）。 */
  maxValue: string
  /** 推断单位（KPA / MPA / ""）。 */
  unit: CDPUnit
  /** 传感器类型（"A"/"D"/"G"）。 */
  sensorType: CDPSensorType
  /** 仪表精度（如 "4"）。 */
  accuracy: string
}

/** 综合设备信息。 */
export interface CDPDeviceInfo {
  /** 软件版本号（如 "DPS-EX V00.00.00.27"）。 */
  softwareVersion: string
  /** 传感器类型（"A"/"D"/"G"）。 */
  sensorType: CDPSensorType
  /** 仪表精度。 */
  accuracy: string
  /** 校准日期。 */
  calibrationDate: string
  /** 当前波特率（默认 4800）。 */
  baudRate: number
}

// ============================================================================
// 默认值常量（与后端 cdp.DefaultBaudRate / DefaultAddress 对齐）
// ============================================================================

/** CDP 默认串口号（参考实现使用 COM8）。 */
export const CDP_DEFAULT_PORT = 'COM8'

/** CDP 默认模块地址。 */
export const CDP_DEFAULT_ADDRESS = '001'

/** CDP 默认波特率。 */
export const CDP_DEFAULT_BAUD_RATE = 4800

/** CDP 允许的波特率列表。 */
export const CDP_BAUD_RATES = [4800, 9600, 19200, 38400, 115200] as const

/** CDP 默认设备 ID（与后端 registerDefaultMockDevices 一致）。 */
export const CDP_DEFAULT_DEVICE_ID = 'cdp-1'
