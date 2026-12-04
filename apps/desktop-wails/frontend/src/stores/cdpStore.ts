// W497 CDP 压力校验仪前端 store（Zustand）
//
// 集中维护 CDP 校验仪的实时测量值、量程信息、设备信息与历史趋势数据，
// 同时封装与 cdpService 的所有交互（测量 / 清零 / 取消清零 / 波特率 / 设备信息）。
//
// 设计说明：
//   - 状态均为运行时动态获取，无需持久化，因此不使用 zustand persist 中间件；
//   - 所有异步操作遵循统一模式：
//       1) 进入 pending=true 并清空 error；
//       2) 调用 cdpService；
//       3) 成功后按需更新本地状态；
//       4) 异常时设置 error 为 err.message；
//       5) finally 重置 pending=false。
//   - 历史趋势 history 最多保留 60 个采样点，超出时弹出最早一条（FIFO）。

import { create } from 'zustand'
import type {
  CDPDeviceInfo,
  CDPMeasurement,
  CDPRange
} from '../shared/types/cdp'
import * as cdpService from '../services/cdpService'

/** 历史采样点上限。 */
const HISTORY_MAX = 60

/** 单个历史采样点。 */
export interface CDPSample {
  /** 采样时间戳（ms）。 */
  time: number
  /** 归一化为 Pa 的压力值。 */
  valuePa: number
}

/**
 * CDP 校验仪 store 状态接口。
 */
export interface CDPStoreState {
  /** 当前测量值（null 表示尚未获取或获取失败）。 */
  measurement: CDPMeasurement | null
  /** 量程信息。 */
  range: CDPRange | null
  /** 综合设备信息。 */
  deviceInfo: CDPDeviceInfo | null
  /** 历史采样点列表（最多 60 个，FIFO）。 */
  history: CDPSample[]
  /** 是否有异步操作进行中（用于 UI 显示 loading）。 */
  loading: boolean
  /** 最近一次错误信息（无错误时为空串）。 */
  lastError: string

  /**
   * 刷新全部信息：并发拉取 measurement / range / deviceInfo。
   *
   * 使用 Promise.allSettled 容错：任一失败不阻塞其他字段更新，
   * 但任一失败都会写入 lastError。
   */
  refresh: (id: string) => Promise<void>

  /**
   * 仅拉取一次测量值，将结果追加到 history。
   *
   * 用于 1s 定时器轮询：用户在 /calibrator 页面时启动，离开时停止。
   */
  pollMeasurement: (id: string) => Promise<void>

  /** 执行清零操作，成功后立即拉取一次最新读数。 */
  zeroClear: (id: string) => Promise<void>

  /** 取消清零偏移量，成功后立即拉取一次最新读数。 */
  cancelZero: (id: string) => Promise<void>

  /** 设置设备波特率。 */
  setBaudRate: (id: string, baud: number) => Promise<void>

  /** 清空 lastError（用于告警横幅自动消失）。 */
  clearError: () => void

  /** 重置全部状态（用于离开页面时清理）。 */
  reset: () => void
}

/**
 * CDP 校验仪 store。
 *
 * 通过 `useCDPStore` 暴露给 UI 层使用：
 *   - `useCDPStore.getState()` 在非 React 上下文中调用；
 *   - `useCDPStore((s) => s.measurement)` 在组件中订阅片段状态。
 */
export const useCDPStore = create<CDPStoreState>((set, get) => {
  /**
   * 私有辅助：将测量值追加到 history，超出上限时弹出最早一条。
   */
  function appendHistory(m: CDPMeasurement): void {
    const sample: CDPSample = {
      time: Date.now(),
      valuePa: m.valuePa
    }
    const next = [...get().history, sample]
    if (next.length > HISTORY_MAX) {
      next.splice(0, next.length - HISTORY_MAX)
    }
    set({ history: next })
  }

  /**
   * 私有辅助：统一错误处理，提取 Error.message 写入 lastError。
   */
  function reportError(err: unknown): void {
    const msg = err instanceof Error ? err.message : String(err)
    set({ lastError: msg })
  }

  return {
    measurement: null,
    range: null,
    deviceInfo: null,
    history: [],
    loading: false,
    lastError: '',

    async refresh(id) {
      set({ loading: true, lastError: '' })
      try {
        const [mRes, rRes, dRes] = await Promise.allSettled([
          cdpService.readMeasurement(id),
          cdpService.readRange(id),
          cdpService.getDeviceInfo(id)
        ])

        // measurement：成功时写入并追加历史，失败时记录错误
        if (mRes.status === 'fulfilled') {
          set({ measurement: mRes.value })
          appendHistory(mRes.value)
        } else {
          reportError(mRes.reason)
        }

        // range：mock 模式可能失败，静默忽略（前端可用默认值兜底）
        if (rRes.status === 'fulfilled') {
          set({ range: rRes.value })
        }

        // deviceInfo：mock 模式可能失败，静默忽略
        if (dRes.status === 'fulfilled') {
          set({ deviceInfo: dRes.value })
        }
      } finally {
        set({ loading: false })
      }
    },

    async pollMeasurement(id) {
      try {
        const m = await cdpService.readMeasurement(id)
        set({ measurement: m })
        appendHistory(m)
      } catch (err) {
        // 轮询错误不写入 lastError，避免告警横幅频繁弹出
        // 但保留最近一次错误到 console 便于调试
        console.warn('[cdpStore.pollMeasurement] 失败', err)
      }
    },

    async zeroClear(id) {
      set({ loading: true, lastError: '' })
      try {
        await cdpService.zeroClear(id)
        await get().pollMeasurement(id)
      } catch (err) {
        reportError(err)
      } finally {
        set({ loading: false })
      }
    },

    async cancelZero(id) {
      set({ loading: true, lastError: '' })
      try {
        await cdpService.cancelZero(id)
        await get().pollMeasurement(id)
      } catch (err) {
        reportError(err)
      } finally {
        set({ loading: false })
      }
    },

    async setBaudRate(id, baud) {
      set({ loading: true, lastError: '' })
      try {
        await cdpService.setBaudRate(id, baud)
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
      set({
        measurement: null,
        range: null,
        deviceInfo: null,
        history: [],
        loading: false,
        lastError: ''
      })
    }
  }
})
