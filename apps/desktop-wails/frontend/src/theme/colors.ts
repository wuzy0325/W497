/**
 * W497 "Cold Data Monitoring" 调色板（纯黑 + 霓虹强调）
 * ----------------------------------------------------------------------------
 * 这里的常量与 styles.css 中的 CSS 变量（--color-* / --chart-*）一一对应、
 * 取值保持一致。本文件仅用于「无法使用 CSS 变量」的场景：
 *   - recharts 的 stroke / fill 属性（SVG presentation attribute 不解析 var()）
 *   - 动态计算的 SVG fill / stroke
 *   - 需要在 JS 中做颜色判断的逻辑
 *
 * 凡是能通过 CSS 变量实现的（背景、文字、边框等 inline style），请直接使用
 * `var(--xxx)`，以便自动跟随明暗主题切换。修改本文件时请同步更新 styles.css。
 */

/** 语义化霓虹色（明暗主题通用，作为强调色与状态色） */
export const semantic = {
  /** 主强调色 / 安全态：霓虹绿 */
  primary: '#00E5A0',
  /** 安全 / 通过 / 在线 */
  safe: '#00E5A0',
  /** 提示 / 信息：青蓝 */
  info: '#00C8FF',
  /** 高亮强调别名（与 info 同色，用于图表系列 / 当前点位等强调场景） */
  accent: '#00C8FF',
  /** 警告 / 运行中：琥珀 */
  warning: '#FFB800',
  /** 危险 / 故障 / 急停 */
  danger: '#FF3355',
  /** 高亮强调：品红 */
  magenta: '#FF2D7B',
  /** 中性灰（次级文字/禁用） */
  muted: '#6B7A94',
} as const

/** 趋势图系列配色（与参考设计一致：目标琥珀 / 计算霓虹绿 / 待测品红） */
export const chartColors = {
  /** 目标风速 */
  target: '#FFB800',
  /** 计算风速 */
  calc: '#00E5A0',
  /** 待测设备风速 */
  dut: '#FF2D7B',
  /** 网格线 */
  grid: '#1E2A3C',
  /** 坐标轴 / 刻度文字 */
  axis: '#3D4A5E',
  /** 悬浮提示背景 */
  tooltipBg: '#0C1018',
  /** 悬浮提示边框 */
  tooltipBorder: '#1E2A3C',
} as const

/** 设备 / 任务状态对应的霓虹前景色（用于状态灯、标签文字） */
export const statusColors = {
  online: semantic.safe,
  running: semantic.warning,
  warning: semantic.warning,
  fault: semantic.danger,
  offline: semantic.muted,
  idle: semantic.muted,
  unknown: semantic.muted,
} as const

/**
 * 将十六进制色转为带透明度的 rgba 字符串。
 * 用于生成半透明背景色块（状态徽标底色等）。
 */
export function withAlpha(hex: string, alpha: number): string {
  const clean = hex.replace('#', '')
  const r = parseInt(clean.slice(0, 2), 16)
  const g = parseInt(clean.slice(2, 4), 16)
  const b = parseInt(clean.slice(4, 6), 16)
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}
