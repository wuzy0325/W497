// W497 温湿度计页面共享类型与常量
//
// 拆分自原 EnvSensorPage.tsx（739 行 → 5 文件），把各子组件共用的类型、
// 常量、工具函数集中到此文件，避免循环依赖和重复定义。

/** HMP60/HMP110 Modbus RTU 默认数据格式（出厂值，附录 A.1 Table 53）。 */
export const ENV_DATA_FORMAT = '19200 8N2'

/** 温湿度计型号（用于设备信息卡片展示）。 */
export const ENV_MODEL = 'HMP60/HMP110'

/** 趋势曲线环形缓冲长度（60 点 × 1s/点 ≈ 60s 滚动窗口）。 */
export const TREND_MAX = 60

/** 连接配置表单值（与 settingsStore.env* 字段严格对齐）。 */
export interface ConnFormValues {
  envDeviceId: string
  envPort: string
  envSlaveId: number
  envBaudRate: number
  envAutoConnect: boolean
}

/** 趋势曲线采样点（温度 / 湿度同时记录，便于双曲线对齐时间轴）。 */
export interface EnvTrendPoint {
  /** 格式化时间 HH:MM:SS，作为 X 轴 label。 */
  t: string
  /** 温度 ℃（可能为 undefined，recharts 自动跳过）。 */
  temp?: number
  /** 湿度 %RH。 */
  hum?: number
}

/** recharts Tooltip 内容样式（无状态，提到模块级避免每次渲染重建）。 */
export const tooltipContentStyle = {
  background: 'var(--chart-tooltip-bg)',
  border: '1px solid var(--chart-tooltip-border)',
  borderRadius: 3,
  fontSize: 11,
  fontFamily: 'var(--font-mono)'
} as const

/** 将毫秒时间戳格式化为 HH:MM:SS（与 CDP 趋势图一致）。 */
export function formatTime(ts: number): string {
  const d = new Date(ts)
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}

/** 安全格式化数值，undefined 时返回 '--'。 */
export function formatValue(v: number | undefined, precision = 2): string {
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(precision) : '--'
}
