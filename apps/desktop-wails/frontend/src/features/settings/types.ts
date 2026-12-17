// W497 系统设置页共享类型与常量。
import type { P1604PressureUnit } from '@/shared/types/p1604'

export interface SettingsFormValues {
  stableEps: number
  stableKeepS: number
  stableTimeoutS: number
  sampleWindowS: number
  passThreshold: number
  radiusM: number
  pidKp: number
  pidKi: number
  pidKd: number
  // 运动控制全局参数（FR-MOT-04）
  motionDefaultJogStep: number
  motionDefaultSpeed: number
  motionEstopConfirm: boolean
  // CDP 压力校验仪配置
  cdpDeviceId: string
  cdpPort: string
  cdpAddress: string
  cdpBaudRate: number
  cdpAutoConnect: boolean
  // 温湿度计配置（HMP60/HMP110 Modbus RTU）
  envDeviceId: string
  envPort: string
  envSlaveId: number
  envBaudRate: number
  envAutoConnect: boolean
  // 压力扫描阀（DAQ-P-1604）
  p1604DeviceId: string
  p1604Host: string
  p1604Port: number
  p1604SamplePeriodMs: number
  p1604Unit: P1604PressureUnit
  p1604AutoConnect: boolean
}

/** 左侧分类菜单 key → 标题映射，与 SettingsPage 渲染分支一一对应。 */
export const CATEGORY_LABELS: Record<string, string> = {
  stable: '稳态判定',
  sample: '采样与判据',
  pid: 'PID 默认参数',
  motion: '运动控制',
  cdp: '压力校验仪（CDP）',
  'env-sensor': '温湿度计',
  p1604: '压力扫描阀（DAQ-P-1604）'
}
