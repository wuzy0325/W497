// W497 运动控制器配置弹窗工具函数
//
// 提供：
//   - FormValues 类型：表单值类型，与 MotionControllerProfile 业务字段一致；
//   - generateId：生成控制器唯一标识（兼容旧运行环境）；
//   - buildInitialValues：基于 profile 构造表单初始值（新建 / 编辑模式通用）。

import {
  AXIS_NAMES,
  B140_DEFAULT_PORT,
  DEFAULT_AXIS_CONFIG,
  type AxisConfig,
  type MotionControllerProfile,
  type MotionControllerType
} from '@/shared/types/motion'

/** 表单值类型（与 MotionControllerProfile 业务字段一致）。 */
export interface FormValues {
  name: string
  type: MotionControllerType
  address: string
  port: number
  autoConnect: boolean
  axes: AxisConfig[]
}

/**
 * 生成控制器唯一标识。
 *
 * 优先使用浏览器原生 crypto.randomUUID()；
 * 在不支持的运行环境（如旧版浏览器 / 部分测试环境）中，
 * 退化为「时间戳 + 随机串」拼接，保证基本唯一性。
 */
export function generateId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 8)
}

/**
 * 基于 profile 构造表单初始值。
 *
 * 新建模式（profile 为 null）时使用默认配置：
 *   - type 固定为 'B140-MC'（W497 项目仅使用 B140 一种型号）；
 *   - port 默认为 B140 控制器 ASCII 协议端口 23；
 *   - 4 轴均使用 DEFAULT_AXIS_CONFIG 模板，仅 name 字段按 AXIS_NAMES 替换。
 *
 * 编辑模式时合并 profile 字段与默认值，缺失字段用默认值补齐，
 * 同时按 AXIS_NAMES 顺序对齐 4 轴，避免后端数据缺轴时 UI 报错。
 */
export function buildInitialValues(profile: MotionControllerProfile | null | undefined): FormValues {
  if (profile) {
    return {
      name: profile.name,
      type: profile.type,
      address: profile.address,
      port: profile.port,
      autoConnect: profile.autoConnect,
      axes: AXIS_NAMES.map((name, i) => ({
        ...DEFAULT_AXIS_CONFIG,
        ...profile.axes[i],
        name
      }))
    }
  }
  return {
    name: '',
    type: 'B140-MC',
    address: '',
    port: B140_DEFAULT_PORT,
    autoConnect: false,
    axes: AXIS_NAMES.map((name) => ({ ...DEFAULT_AXIS_CONFIG, name }))
  }
}
