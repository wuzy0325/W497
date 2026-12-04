// W497 CDP 压力校验仪模块共用工具函数与常量
//
// 集中存放 CalibratorPage 及其子组件共用的：
//   - 轮询/告警定时器节拍常量；
//   - 传感器类型中文映射；
//   - 时间戳 / 压力 / 原始读数格式化函数。
//
// 抽离目的：避免多个子组件各自维护重复的格式化逻辑，确保 UI 展示一致。

import type { CDPSensorType, CDPMeasurement, CDPDeviceInfo } from '@/shared/types/cdp'

/** 历史轮询节拍（ms）。仅在 /calibrator 页面时启用。 */
export const POLL_INTERVAL_MS = 1000

/** 错误告警横幅自动消失时长（ms）。 */
export const ERROR_AUTO_DISMISS_MS = 3000

/** 传感器类型中文映射。 */
export const sensorTypeLabel: Record<CDPSensorType, string> = {
  A: '绝压（Absolute）',
  D: '差压（Differential）',
  G: '表压（Gauge）',
  '': '未知'
}

/**
 * 将时间戳格式化为 HH:MM:SS，用于图表 X 轴刻度。
 *
 * 使用本地时区（设备运行环境即东八区），与页面其他时间展示保持一致。
 */
export function formatTime(ts: number): string {
  const d = new Date(ts)
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}

/**
 * 将 Pa 数值格式化为千分位字符串，便于大数字可读。
 *
 * null / undefined / NaN 返回 '--'，与 UI 占位风格一致。
 */
export function formatPa(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '--'
  return value.toLocaleString('zh-CN', { maximumFractionDigits: 2 })
}

/**
 * 格式化原始测量读数（保留 4 位小数 + 单位），未获取时返回占位文本。
 *
 * 同时用于设备信息卡片与实时测量卡片，确保两处展示一致。
 */
export function formatRawValue(m: CDPMeasurement | null): string {
  return m !== null ? `${m.value.toFixed(4)} ${m.unit}` : '尚未获取'
}

/**
 * 派生：归一化压力单位文本，用于 Statistic 标题。
 *
 * 有单位时返回 `(KPA)` 等，无单位时回退到 `(Pa)`。
 */
export function deriveUnitText(m: CDPMeasurement | null): string {
  return m?.unit ? `(${m.unit})` : '(Pa)'
}

/**
 * 判断当前 CDP 设备是否为 mock（模拟）驱动。
 *
 * 依据：后端 mock 模式下 CDPGetDeviceInfo 返回的软件版本固定为 "MOCK-v1.0"
 * （见后端 mockCDPSoftwareVersion）；真实硬件会返回实际固件版本号。
 * 即便 cdpAutoConnect=true 但真实驱动注册失败，后端会静默回退 mock，
 * 此时软件版本仍是 MOCK-v1.0，因此该判断可可靠区分模拟与真实数据，
 * 用于在 UI 上展示"模拟/真实"角标，避免把模拟读数误认为真实测量。
 */
export function isMockDevice(deviceInfo: CDPDeviceInfo | null | undefined): boolean {
  return (
    !!deviceInfo &&
    typeof deviceInfo.softwareVersion === 'string' &&
    deviceInfo.softwareVersion.startsWith('MOCK')
  )
}
