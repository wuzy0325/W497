// W497 运动控制器配置弹窗本地常量
//
// 集中管理 MotionControllerConfigDialog 及其子组件用到的弹窗 UI 层常量：
//   - 轴类型选项（直线轴 / 旋转轴）；
//   - 位置来源选项（寄存器 / 编码器）；
//   - 轴主题色映射（X/Y/Z/U 各色区分，提升视觉辨识度）。
//
// 注：CONTROLLER_TYPES、AXIS_NAMES、DEFAULT_AXIS_CONFIG 等业务级常量
// 仍由 @/shared/types/motion 统一维护，本文件仅存放弹窗 UI 层专属的选项列表。

import type { AxisKind, AxisName, PositionSource } from '@/shared/types/motion'

/** 轴类型选项（用于 Select 下拉）。 */
export const AXIS_KIND_OPTIONS: { value: AxisKind; label: string }[] = [
  { value: 'LINEAR', label: '直线轴' },
  { value: 'ROTARY', label: '旋转轴' }
]

/** 位置来源选项（用于 Select 下拉）。 */
export const POSITION_SOURCE_OPTIONS: { value: PositionSource; label: string }[] = [
  { value: 'register', label: '寄存器' },
  { value: 'encoder', label: '编码器' }
]

/**
 * 轴主题色映射。
 *
 * 为 X/Y/Z/U 四轴分别赋予独立色调，用于轴卡片头部背景、徽章、聚焦边框等，
 * 帮助用户在多轴配置场景下快速区分目标轴。
 *
 * 颜色选取参考 antd 设计语言中性偏冷的调色板：
 *   - X 蓝（#1677ff）：主轴，与 antd primary 对齐；
 *   - Y 青（#13c2c2）：副轴，与主轴同色系区分；
 *   - Z 紫（#722ed1）：Z 轴，垂直方向惯用色；
 *   - U 橙（#fa8c16）：U 轴，与前三轴形成补色对比。
 */
export const AXIS_THEME_COLORS: Record<AxisName, string> = {
  X: '#1677ff',
  Y: '#13c2c2',
  Z: '#722ed1',
  U: '#fa8c16'
}

/**
 * 计算轴主题色的浅色背景（用于卡片头部背景）。
 *
 * 使用 antd color-mix 不支持时退化为带透明度的原色叠加，
 * 保证在不支持 CSS color-mix 的环境下仍能呈现浅色效果。
 *
 * @param axisName 轴名称
 * @returns CSS 颜色字符串（带 12% 透明的主题色，可叠加在白底上）
 */
export function getAxisSoftColor(axisName: AxisName): string {
  const hex = AXIS_THEME_COLORS[axisName]
  // 将 hex 转为 rgba，透明度 0.12 作为浅色背景
  const r = parseInt(hex.slice(1, 3), 16)
  const g = parseInt(hex.slice(3, 5), 16)
  const b = parseInt(hex.slice(5, 7), 16)
  return `rgba(${r}, ${g}, ${b}, 0.12)`
}
