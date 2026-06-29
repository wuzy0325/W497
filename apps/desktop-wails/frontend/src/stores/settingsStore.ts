// settingsStore: 集中维护测试任务的可配置阈值（FR-AUTO-05/06/07/08、TBD-03）
//
// 这些参数原本散落在 DashboardPage 中硬编码，违反"单一信息源"。
// 改为 store 集中维护并在 /settings 页面提供编辑入口。
//
// 持久化：使用 zustand 的 persist 中间件写入 localStorage，
// 避免用户在 /settings 页改完后因刷新/重启进程而丢失。
import { create } from 'zustand'
import { persist, createJSONStorage } from 'zustand/middleware'

export interface SettingsState {
  // 稳态判定（FR-AUTO-05/06/07）
  stableEps: number       // 稳态容忍度 m/s
  stableKeepS: number     // 稳态保持时长 s
  stableTimeoutS: number  // 稳态超时 s
  // 采样窗口（FR-AUTO-08）
  sampleWindowS: number   // s
  // 合格判据（FR-RPT-01 / TBD-04）
  passThreshold: number   // 允差 ±% / 单位 m/s
  // 安装半径（TBD-03，影响线速度换算）
  radiusM: number         // m
  // PID 默认参数（FR-PID-01）
  pidKp: number
  pidKi: number
  pidKd: number

  update: (patch: Partial<SettingsState>) => void
  reset: () => void
}

// 默认值（可在 /settings 页修改）
const DEFAULTS = {
  stableEps: 0.2,
  stableKeepS: 3,
  stableTimeoutS: 30,
  sampleWindowS: 10,
  passThreshold: 5,
  radiusM: 0.001,
  pidKp: 0.6,
  pidKi: 0.4,
  pidKd: 0.05
}

export const useSettingsStore = create<SettingsState>()(
  persist(
    (set) => ({
      ...DEFAULTS,
      update: (patch) => set((s) => ({ ...s, ...patch })),
      reset: () => set({ ...DEFAULTS })
    }),
    {
      name: 'w497-settings',
      storage: createJSONStorage(() => localStorage),
      // 仅持久化数据字段，不持久化方法
      partialize: (s) => ({
        stableEps: s.stableEps,
        stableKeepS: s.stableKeepS,
        stableTimeoutS: s.stableTimeoutS,
        sampleWindowS: s.sampleWindowS,
        passThreshold: s.passThreshold,
        radiusM: s.radiusM,
        pidKp: s.pidKp,
        pidKi: s.pidKi,
        pidKd: s.pidKd
      }),
      version: 1
    }
  )
)
