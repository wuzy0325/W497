// Dashboard 共用辅助函数与类型
//
// 抽离自 DashboardPage.tsx：仅放纯函数，便于在 PanelA…F 子组件之间复用，
// 同时把单文件控制在编码规范 §4.2 ≤300 行的硬性上限内。
import type { TaskPointResult } from '@/stores/taskStore'
import type { StartTaskRequest } from '@/services/testService'
import type { SettingsState } from '@/stores/settingsStore'
import { semantic, withAlpha } from '@/theme/colors'

export interface TaskFormValues {
  name: string
  operator: string
  dutSn: string
  targetVelocity: number
  pointsText: string
}

/** 默认任务表单初值；FR-MOT-02 角度仅正向，默认点位全部 ≥ 0 */
export const defaultTaskFormValues: TaskFormValues = {
  name: '自动测试',
  operator: '',
  dutSn: '',
  targetVelocity: 12,
  pointsText: '0,15,30,45,60'
}

/** 解析"逗号分隔"角度文本为 number[]，过滤无效值与负值（FR-MOT-02） */
export function parsePoints(text: string): number[] {
  return text
    .split(',')
    .map((item) => Number(item.trim()))
    .filter((item) => Number.isFinite(item) && item >= 0)
}

/** 表单 validator：严格校验每一项是否为非负有限数字，否则返回具体错误 */
export function validatePointsText(value: string): Promise<void> {
  if (!value) return Promise.resolve()
  const parts = value.split(',')
  for (let i = 0; i < parts.length; i++) {
    const trimmed = parts[i].trim()
    if (trimmed === '') {
      return Promise.reject(new Error(`第 ${i + 1} 项为空`))
    }
    const num = Number(trimmed)
    if (!Number.isFinite(num)) {
      return Promise.reject(new Error(`"${trimmed}" 不是有效数字`))
    }
    if (num < 0) {
      return Promise.reject(new Error(`不允许负角度：${trimmed}`))
    }
  }
  return Promise.resolve()
}

/** 从表单值 + settings 拼出 StartTaskRequest */
export function buildStartTaskRequest(
  values: TaskFormValues,
  settings: SettingsState
): StartTaskRequest {
  return {
    name: values.name,
    operator: values.operator,
    dutSn: values.dutSn,
    targetVelocity: values.targetVelocity,
    points: parsePoints(values.pointsText),
    stableEps: settings.stableEps,
    stableKeepS: settings.stableKeepS,
    stableTimeoutS: settings.stableTimeoutS,
    sampleWindowS: settings.sampleWindowS,
    passThreshold: settings.passThreshold,
    radiusM: settings.radiusM,
    pidKp: settings.pidKp,
    pidKi: settings.pidKi,
    pidKd: settings.pidKd
  }
}

/** AntD Tag color 映射 */
export function statusColor(status?: string): string {
  if (status === 'running') return 'processing'
  if (status === 'completed' || status === 'done') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'stopped' || status === 'aborted') return 'warning'
  return 'default'
}

/** 数字格式化：固定 2 位小数；非法数字显示破折号 */
export function formatNumber(value?: number): string {
  return typeof value === 'number' ? value.toFixed(2) : '—'
}

/** 时间戳 → HH:MM:SS（图表 X 轴 tick 用） */
export function formatHHMMSS(ts: number): string {
  const d = new Date(ts)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}:${String(d.getSeconds()).padStart(2, '0')}`
}

/** 点位色板（当前/通过/失败/运行/跳过/默认）—— 霓虹半透明底 + 同色前景 */
export function pointTone(
  status?: TaskPointResult['status'],
  current?: boolean
): { bg: string; fg: string; border: string } {
  if (current) {
    return {
      bg: withAlpha(semantic.accent, 0.12),
      fg: semantic.accent,
      border: withAlpha(semantic.accent, 0.4)
    }
  }
  switch (status) {
    case 'pass':
      return {
        bg: withAlpha(semantic.safe, 0.12),
        fg: semantic.safe,
        border: withAlpha(semantic.safe, 0.4)
      }
    case 'fail':
      return {
        bg: withAlpha(semantic.danger, 0.12),
        fg: semantic.danger,
        border: withAlpha(semantic.danger, 0.4)
      }
    case 'running':
      return {
        bg: withAlpha(semantic.warning, 0.12),
        fg: semantic.warning,
        border: withAlpha(semantic.warning, 0.4)
      }
    case 'skip':
      return {
        bg: withAlpha(semantic.muted, 0.12),
        fg: semantic.muted,
        border: withAlpha(semantic.muted, 0.3)
      }
    default:
      return {
        bg: 'var(--bg-muted)',
        fg: 'var(--fg-secondary)',
        border: 'var(--border-subtle)'
      }
  }
}

/** 把 trend 序列转成 recharts 数据集 */
export function formatTrendForChart(
  trend: { ts: number; vTarget?: number; vCalc?: number; vDut?: number }[]
): { t: string; vTarget: number | null; vCalc: number | null; vDut: number | null }[] {
  return trend.map((p) => ({
    t: formatHHMMSS(p.ts),
    vTarget: p.vTarget ?? null,
    vCalc: p.vCalc ?? null,
    vDut: p.vDut ?? null
  }))
}
