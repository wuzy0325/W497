// W497 设备状态 store
//
// 订阅 device.status 事件，集中存放各设备最新状态。
import { create } from 'zustand'

export type DeviceStatus =
  | 'disconnected'
  | 'connecting'
  | 'online'
  | 'error'
  | 'reconnecting'

/**
 * DeviceStatus 字面量常量对象。
 *
 * 与 DeviceStatus 联合类型严格对齐，供 UI / 路由层比较时引用，
 * 避免散落字符串字面量拼写错误或后续重命名遗漏。
 */
export const DEVICE_STATUS = {
  DISCONNECTED: 'disconnected',
  CONNECTING: 'connecting',
  ONLINE: 'online',
  ERROR: 'error',
  RECONNECTING: 'reconnecting'
} as const

export interface DeviceRow {
  id: string
  type: string
  status: DeviceStatus
  driver?: string
}

interface DeviceStore {
  list: DeviceRow[]
  upsert: (row: DeviceRow) => void
  setList: (rows: DeviceRow[]) => void
}

export const useDeviceStore = create<DeviceStore>((set) => ({
  list: [],
  upsert: (row) =>
    set((s) => {
      const idx = s.list.findIndex((r) => r.id === row.id)
      if (idx === -1) return { list: [...s.list, row] }
      const next = s.list.slice()
      next[idx] = { ...next[idx], ...row }
      return { list: next }
    }),
  setList: (rows) => set({ list: rows })
}))
