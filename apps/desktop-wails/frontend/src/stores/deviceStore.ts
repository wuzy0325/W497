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

export interface DeviceRow {
  id: string
  type: string
  status: DeviceStatus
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
