// W497 运动控制器前端 store（Zustand）
//
// 集中维护运动控制器 Profile 列表、当前选中 ID 与各控制器的实时状态，
// 同时封装与 motionService 的所有交互（连接 / 断开 / 运动 / 急停 / 复位 / 状态查询）。
//
// 设计说明：
//   - 状态均为运行时动态获取，无需持久化，因此不使用 zustand persist 中间件；
//   - 所有异步操作统一通过 withPending 高阶函数包装，集中处理 pending/error 模板；
//   - 状态更新策略：
//       * 连接 / 断开后立即主动拉取一次状态（refreshStatus）；
//       * 运动 / 急停等操作不主动刷新状态，依赖 attachStatusListener 推送；
//       * attachStatusListener 主路径为 WS motion.status 推送（subscribeMotionStatus），
//         同时启动 500ms 轮询作为 fallback：WS 收到首帧后自动停止轮询。

import { create } from 'zustand'
import type {
  MotionControllerProfile,
  MotionControllerStatus,
  AxisName
} from '../shared/types/motion'
import * as motionService from '../services/motionService'
import { subscribeMotionStatus } from '../services/ws'

/** fallback 轮询节拍（ms）。WS motion.status 不可用时启用。 */
const STATUS_POLL_INTERVAL_MS = 500

/**
 * 运动控制器 store 状态接口。
 *
 * 包含数据字段（profiles / selectedId / statuses / pending / error）
 * 与操作方法（refresh / select / upsert / delete / connect / disconnect /
 * 运动 / 急停 / 复位 / 定义位置 / attachStatusListener / statusById / clearError）。
 */
export interface MotionStoreState {
  /** 全部运动控制器 Profile 列表。 */
  profiles: MotionControllerProfile[]
  /** 当前选中的 Profile ID（可为 null）。 */
  selectedId: string | null
  /** 各控制器的实时状态字典：id -> status。 */
  statuses: Record<string, MotionControllerStatus>
  /** 是否有异步操作进行中（用于 UI 显示 loading）。 */
  pending: boolean
  /** 最近一次错误信息（无错误时为 null）。 */
  error: string | null

  /** 刷新 Profile 列表（来自后端）。 */
  refreshProfiles: () => Promise<void>
  /** 选中指定 Profile（传 null 表示取消选中）。 */
  selectProfile: (id: string | null) => void
  /** 新增或更新 Profile，成功后自动刷新列表。 */
  upsertProfile: (profile: MotionControllerProfile) => Promise<void>
  /** 删除指定 Profile，成功后自动刷新列表。 */
  deleteProfile: (id: string) => Promise<void>
  /** 连接指定控制器，成功后立即刷新一次状态。 */
  connect: (id: string) => Promise<void>
  /** 断开指定控制器，成功后立即刷新一次状态。 */
  disconnect: (id: string) => Promise<void>
  /** 控制指定轴移动到绝对目标位置。 */
  moveTo: (id: string, axis: AxisName, position: number) => Promise<void>
  /** 控制指定轴相对当前位置移动指定增量。 */
  moveBy: (id: string, axis: AxisName, delta: number) => Promise<void>
  /** 以指定速度点动（Jog）指定轴。 */
  jog: (id: string, axis: AxisName, velocity: number) => Promise<void>
  /** 控制指定轴执行回原点（Home）操作。 */
  home: (id: string, axis: AxisName) => Promise<void>
  /** 停止指定轴运动；axis 传空字符串表示停止全部轴。 */
  stop: (id: string, axis: AxisName | '') => Promise<void>
  /** 触发指定控制器的急停。 */
  emergencyStop: (id: string) => Promise<void>
  /** 复位指定控制器的急停状态。 */
  resetEmergencyStop: (id: string) => Promise<void>
  /** 定义指定轴的当前位置为给定值。 */
  definePosition: (id: string, axis: AxisName, position: number) => Promise<void>
  /** 注册状态监听器，返回取消订阅函数（详见实现处策略说明）。 */
  attachStatusListener: () => () => void
  /** 按 ID 读取状态（非订阅场景，例如 ws.ts 路由内部调用），未找到时返回 null。 */
  statusById: (id: string) => MotionControllerStatus | null
  /** 清空 error 字段。 */
  clearError: () => void
}

/**
 * withPending 包装异步操作的标准 pending/error 模式。
 *
 * 统一处理：进入 pending=true 并清空 error → 调用 fn →
 * 异常时设置 error 为 err.message → finally 重置 pending=false。
 * 抽取此高阶函数可消除各 action 中重复的 try/catch/finally 模板。
 */
async function withPending<T>(
  set: (partial: Partial<MotionStoreState>) => void,
  fn: () => Promise<T>
): Promise<void> {
  set({ pending: true, error: null })
  try {
    await fn()
  } catch (err) {
    set({ error: err instanceof Error ? err.message : String(err) })
  } finally {
    set({ pending: false })
  }
}

/**
 * 运动控制器 store。
 *
 * - `useMotionStore.getState()` 用于非 React 上下文（如 ws.ts 路由）；
 * - `useMotionStore((s) => s.profiles)` 用于组件中订阅片段状态。
 */
export const useMotionStore = create<MotionStoreState>((set, get) => {
  /**
   * 私有方法：拉取一次所有控制器的实时状态写入 statuses 字典。
   * 失败时静默忽略，避免轮询场景下污染 error 字段。
   */
  async function refreshStatus(): Promise<void> {
    try {
      const list = await motionService.getStatus()
      const next: Record<string, MotionControllerStatus> = {}
      for (const s of list) {
        next[s.id] = s
      }
      set({ statuses: next })
    } catch {
      // 静默忽略：状态轮询失败不阻塞业务流程
    }
  }

  return {
    profiles: [],
    selectedId: null,
    statuses: {},
    pending: false,
    error: null,

    // refreshProfiles 保留自定义实现：需要根据列表变化重算 selectedId。
    async refreshProfiles() {
      set({ pending: true, error: null })
      try {
        const list = await motionService.listProfiles()
        const currentSelected = get().selectedId
        // 若当前 selectedId 不在新列表中，则自动选中第一个（列表为空时为 null）
        const stillExists =
          currentSelected !== null && list.some((p) => p.id === currentSelected)
        const nextSelected = stillExists ? currentSelected : (list[0]?.id ?? null)
        set({ profiles: list, selectedId: nextSelected })
      } catch (err) {
        set({ error: err instanceof Error ? err.message : String(err) })
      } finally {
        set({ pending: false })
      }
    },

    selectProfile(id) {
      set({ selectedId: id })
    },

    async upsertProfile(profile) {
      await withPending(set, async () => {
        await motionService.upsertProfile(profile)
        await get().refreshProfiles()
      })
    },

    async deleteProfile(id) {
      await withPending(set, async () => {
        await motionService.deleteProfile(id)
        await get().refreshProfiles()
      })
    },

    async connect(id) {
      await withPending(set, async () => {
        await motionService.connect(id)
        await refreshStatus()
      })
    },

    async disconnect(id) {
      await withPending(set, async () => {
        await motionService.disconnect(id)
        await refreshStatus()
      })
    },

    async moveTo(id, axis, position) {
      // 不主动刷新 status，依赖 attachStatusListener 推送
      await withPending(set, () => motionService.moveTo(id, axis, position))
    },

    async moveBy(id, axis, delta) {
      await withPending(set, () => motionService.moveBy(id, axis, delta))
    },

    async jog(id, axis, velocity) {
      await withPending(set, () => motionService.jog(id, axis, velocity))
    },

    async home(id, axis) {
      await withPending(set, () => motionService.home(id, axis))
    },

    async stop(id, axis) {
      await withPending(set, () => motionService.stop(id, axis))
    },

    async emergencyStop(id) {
      await withPending(set, () => motionService.emergencyStop(id))
    },

    async resetEmergencyStop(id) {
      await withPending(set, () => motionService.resetEmergencyStop(id))
    },

    async definePosition(id, axis, position) {
      await withPending(set, () => motionService.definePosition(id, axis, position))
    },

    attachStatusListener() {
      // 实现策略：WS 推送为主路径，500ms 轮询作为 fallback。
      //   - 启动后立即拉取一次状态，保证 UI 有初始数据；
      //   - 同时启动 500ms 轮询，作为 WS 未就绪时的 fallback；
      //   - 收到首帧 WS 推送后停止轮询，避免重复请求；
      //   - cancelled 标志位防止 unsubscribe 后异步回写状态。
      let cancelled = false
      let pollTimer: number | null = null

      // 将控制器状态数组写入 statuses 字典的统一辅助函数
      const applyStatuses = (list: MotionControllerStatus[]): void => {
        if (cancelled) return
        const next: Record<string, MotionControllerStatus> = {}
        for (const s of list) {
          next[s.id] = s
        }
        set({ statuses: next })
      }

      // WS 订阅：收到 motion.status 推送后写入状态并停止 fallback 轮询
      const unsubscribeWS = subscribeMotionStatus((controllers) => {
        if (pollTimer !== null) {
          window.clearInterval(pollTimer)
          pollTimer = null
        }
        applyStatuses(controllers)
      })

      // Fallback 轮询：WS 不可用 / 未推送 motion.status 时持续拉取状态
      const tick = async (): Promise<void> => {
        if (cancelled || pollTimer === null) return
        try {
          const list = await motionService.getStatus()
          if (cancelled || pollTimer === null) return
          applyStatuses(list)
        } catch {
          // 轮询失败静默忽略，下一次定时器会重试
        }
      }

      // 先启动 500ms 轮询定时器，再立即触发一次拉取。
      // pollTimer 先赋值确保 tick 内部 `pollTimer === null` 检查通过；
      // WS 收到首帧后会清除 pollTimer，轮询自然停止。
      pollTimer = window.setInterval(() => void tick(), STATUS_POLL_INTERVAL_MS)
      void tick()

      // 返回 unsubscribe 函数：同时取消 WS 订阅与清理轮询定时器
      return () => {
        cancelled = true
        unsubscribeWS()
        if (pollTimer !== null) {
          window.clearInterval(pollTimer)
          pollTimer = null
        }
      }
    },

    statusById(id) {
      return get().statuses[id] ?? null
    },

    clearError() {
      set({ error: null })
    }
  }
})

/**
 * 按 ID 订阅单个控制器的实时状态（推荐用法）。
 *
 * 不推荐用 useMotionStore((s) => s.statusById) 订阅方法引用：
 * 函数引用永不变，即使 statuses 字典更新也不触发组件重渲。
 * statusById 方法本身保留，供非订阅场景使用（如 useMotionStore.getState().statusById(id)）。
 */
export function useMotionStatus(id: string | null): MotionControllerStatus | null {
  return useMotionStore((s) => (id ? s.statuses[id] ?? null : null))
}
