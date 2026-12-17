// W497 DAQ-P-1604 压力扫描阀前端 store（Zustand）
//
// 集中维护 18 通道最新快照与异步操作状态（零点校准 / 单位切换），
// 页面挂载时按 500ms 节拍调用 pollSnapshot 刷新。
//
// 设计说明（对齐 cdpStore）：
//   - 状态为运行时数据，不持久化；
//   - 轮询失败不写 lastError（避免断线时告警横幅反复弹出），仅 console 调试输出；
//   - 主动操作（置零/切单位）失败写入 lastError 供顶部告警横幅展示。
import { create } from 'zustand'
import type { P1604Snapshot } from '../shared/types/p1604'
import * as p1604Service from '../services/p1604Service'

export interface P1604StoreState {
  /** 最新 18 通道快照（null 表示尚未获取）。 */
  snapshot: P1604Snapshot | null
  /** 是否有主动操作进行中。 */
  loading: boolean
  /** 最近一次主动操作错误信息（无错误为空串）。 */
  lastError: string
  /** 轮询一次快照（页面定时器调用）。 */
  pollSnapshot: (id: string) => Promise<void>
  /** 执行全部 16 路压力通道零点校准，成功后刷新快照。 */
  zeroCalibrate: (id: string) => Promise<void>
  /** 切换压力单位，成功后刷新快照。 */
  setUnit: (id: string, unit: string) => Promise<void>
  /** 清空错误信息（告警横幅关闭/自动消失时调用）。 */
  clearError: () => void
  /** 重置全部状态（离开页面或切换设备时调用）。 */
  reset: () => void
}

export const useP1604Store = create<P1604StoreState>((set, get) => {
  function reportError(err: unknown): void {
    const msg = err instanceof Error ? err.message : String(err)
    set({ lastError: msg })
  }

  return {
    snapshot: null,
    loading: false,
    lastError: '',

    async pollSnapshot(id) {
      try {
        const snapshot = await p1604Service.getSnapshot(id)
        set({ snapshot })
      } catch (err) {
        // 轮询失败不写入 lastError，避免设备离线/首帧未到时告警横幅闪烁
        console.debug('[p1604Store.pollSnapshot] 失败', err)
      }
    },

    async zeroCalibrate(id) {
      set({ loading: true, lastError: '' })
      try {
        await p1604Service.zeroCalibrate(id)
        await get().pollSnapshot(id)
      } catch (err) {
        reportError(err)
      } finally {
        set({ loading: false })
      }
    },

    async setUnit(id, unit) {
      set({ loading: true, lastError: '' })
      try {
        await p1604Service.setUnit(id, unit)
        await get().pollSnapshot(id)
      } catch (err) {
        reportError(err)
      } finally {
        set({ loading: false })
      }
    },

    clearError() {
      set({ lastError: '' })
    },

    reset() {
      set({ snapshot: null, loading: false, lastError: '' })
    }
  }
})
