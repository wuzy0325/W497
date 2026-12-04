// W497 运动控制页工具函数
//
// 集中维护 MotionPage / AxisCard 等组件用到的纯函数工具：
//   - getStatusColor：根据控制器状态返回状态点颜色（语义化霓虹色，随主题表切换）；
//   - statusPillText / statusPillStatus：根据轴运动 / 回零状态返回胶囊文案与 Badge 状态；
//   - getAxisUnit：根据轴类型返回单位字符串（° / mm）；
//   - validateTargetPosition：校验目标位置是否在硬限位范围内（含接近限位警告）；
//   - formatAngle：将数值格式化为固定 2 位小数字符串，供位置读数展示。

import { semantic } from '@/theme/colors'
import { LIMIT_MARGIN_RATIO, type AxisBadgeStatus } from './constants'
import type { AxisConfig, MotionControllerStatus } from '@/shared/types/motion'

/**
 * 根据控制器状态返回状态点颜色。
 *
 * 颜色规则（使用语义化霓虹色，与 styles.css / theme/colors.ts 保持一致）：
 *   - 急停 -> danger（霓虹红）；
 *   - 已连接 -> safe（霓虹绿）；
 *   - 未连接 / 无状态 -> muted（中性灰）。
 *
 * @param status 控制器实时状态（可能为 null / undefined）
 */
export function getStatusColor(status?: MotionControllerStatus | null): string {
  if (!status) return semantic.muted
  if (status.emergencyStopped) return semantic.danger
  if (status.connected) return semantic.safe
  return semantic.muted
}

/**
 * 根据轴运动 / 回零状态返回状态胶囊文案。
 *
 * 文案规则：
 *   - 运动中 -> '运动中'；
 *   - 已回零 -> '已回零'；
 *   - 其他 -> '到位'。
 *
 * @param moving 是否正在运动
 * @param homed 是否已回零
 */
export function statusPillText(moving: boolean, homed: boolean): string {
  if (moving) return '运动中'
  if (homed) return '已回零'
  return '到位'
}

/**
 * 根据轴运动 / 回零状态返回 antd Badge 状态值。
 *
 * 状态映射：
 *   - 运动中 -> 'processing'（蓝色脉冲）；
 *   - 已回零 -> 'success'（绿色）；
 *   - 其他 -> 'default'（灰色，表示到位静止）。
 *
 * @param moving 是否正在运动
 * @param homed 是否已回零
 */
export function statusPillStatus(moving: boolean, homed: boolean): AxisBadgeStatus {
  if (moving) return 'processing'
  if (homed) return 'success'
  return 'default'
}

/**
 * 根据轴类型返回单位字符串。
 *
 * 旋转轴返回 '°'，直线轴返回 'mm'。
 *
 * @param axis 轴配置（提供 kind 字段）
 */
export function getAxisUnit(axis: AxisConfig): string {
  return axis.kind === 'ROTARY' ? '°' : 'mm'
}

/** 限位校验结果。 */
export interface LimitValidation {
  /** 是否合法（未超出硬限位）。 */
  valid: boolean
  /** 警告 / 错误描述（超出限位时为错误描述，接近限位时为警告描述）。 */
  warning?: string
}

/**
 * 校验目标位置是否在轴的限位范围内。
 *
 * 校验规则：
 *   - 超出 [minLimit, maxLimit] 时返回 valid=false 与错误描述；
 *   - 接近限位（10% 余量内）时返回 valid=true 与警告描述；
 *   - 其余情况返回 valid=true。
 *
 * @param axis 轴配置（提供 minLimit / maxLimit）
 * @param position 待校验的目标位置
 */
export function validateTargetPosition(
  axis: AxisConfig,
  position: number
): LimitValidation {
  const { minLimit, maxLimit } = axis
  if (typeof minLimit === 'number' && position < minLimit) {
    return {
      valid: false,
      warning: `目标位置 ${position.toFixed(2)} 超出负限位 ${minLimit.toFixed(2)}`
    }
  }
  if (typeof maxLimit === 'number' && position > maxLimit) {
    return {
      valid: false,
      warning: `目标位置 ${position.toFixed(2)} 超出正限位 ${maxLimit.toFixed(2)}`
    }
  }
  if (typeof minLimit === 'number' && typeof maxLimit === 'number') {
    const range = maxLimit - minLimit
    const margin = range * LIMIT_MARGIN_RATIO
    if (position < minLimit + margin || position > maxLimit - margin) {
      return { valid: true, warning: '接近限位，请谨慎操作' }
    }
  }
  return { valid: true }
}

/**
 * 将数值格式化为固定 2 位小数字符串。
 *
 * 用于位置读数等需要稳定宽度的场景（配合 tabular-nums 字体特性）。
 *
 * @param value 待格式化的数值
 */
export function formatAngle(value: number): string {
  return value.toFixed(2)
}

/**
 * 计算轴的脉冲当量（每脉冲对应的物理位移量）。
 *
 * 计算公式：
 *   - 直线轴：lead / (stepsPerRev * microSteps)  单位 mm/脉冲
 *   - 旋转轴：360 / (stepsPerRev * microSteps * gearRatio)  单位 °/脉冲
 *
 * 用于轴配置卡片底部实时展示，帮助用户直观判断参数配置是否合理。
 * 任一参数缺失或非法（≤0）时返回 0，由调用方决定如何展示。
 *
 * @param axis 轴配置
 * @returns 脉冲当量数值，参数不全时为 0
 */
export function computePulsesPerUnit(axis: AxisConfig): number {
  const stepsPerRev = axis.stepsPerRev
  const microSteps = axis.microSteps
  if (!stepsPerRev || !microSteps || stepsPerRev <= 0 || microSteps <= 0) {
    return 0
  }
  const denominator = stepsPerRev * microSteps
  if (axis.kind === 'LINEAR') {
    const lead = axis.lead
    if (!lead || lead <= 0) return 0
    return lead / denominator
  }
  // 旋转轴：考虑减速比
  const gearRatio = axis.gearRatio ?? 1
  if (gearRatio <= 0) return 0
  return 360 / (denominator * gearRatio)
}

/**
 * 返回轴配置卡片底部信息栏的标签文案。
 *
 * 直线轴显示"脉冲当量 mm/脉冲"，旋转轴显示"脉冲当量 °/脉冲"。
 *
 * @param axis 轴配置
 */
export function getAxisInfoLabel(axis: AxisConfig): string {
  return axis.kind === 'LINEAR' ? '脉冲当量 mm/脉冲' : '脉冲当量 °/脉冲'
}
