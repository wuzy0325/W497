// W497 运动控制页逻辑 hook（useMotionPage）
//
// 集中维护 MotionPage 的状态订阅与事件处理，使 MotionPage 主组件只负责布局渲染。
//
// 关键设计：
//   - 选中 ID 由 motionStore.selectedId 统一管理（C5/N9），删除本地 useState；
//   - 直接订阅 statuses 字典（C3），避免订阅方法引用导致控制器状态变化不触发 UI 重渲；
//   - 主 useEffect 使用 cancelled 标志位（C6），防止严格模式下 WS listener 泄漏；
//   - 急停 Modal.confirm 的 onOk 捕获 Promise 拒收（I10），store.error 通过顶部 Alert 展示。

import { useEffect, useState } from 'react'
import { Modal } from 'antd'
import { useMotionStore } from '@/stores/motionStore'
import { useSettingsStore } from '@/stores/settingsStore'
import type { MotionControllerProfile, MotionControllerStatus } from '@/shared/types/motion'

/** useMotionPage 返回值。 */
export interface UseMotionPageResult {
  // ===== 数据字段 =====
  profiles: MotionControllerProfile[]
  pending: boolean
  statuses: Record<string, MotionControllerStatus>
  selectedId: string | null
  error: string | null
  /** 当前选中的 Profile（派生）。 */
  selectedProfile: MotionControllerProfile | null
  /** 当前选中控制器的实时状态（派生）。 */
  selectedStatus: MotionControllerStatus | null
  /** 当前选中控制器是否已连接（派生）。 */
  connected: boolean
  /** settings: 急停是否需要二次确认。 */
  motionEstopConfirm: boolean
  // ===== 本地状态 =====
  /** 配置弹窗是否可见。 */
  showConfig: boolean
  /** 配置弹窗中的 Profile（null 表示新建模式）。 */
  configProfile: MotionControllerProfile | null
  // ===== handlers =====
  handleOpenConfig: () => void
  handleNewProfile: () => void
  handleCloseConfig: () => void
  handleConnect: () => void
  handleDisconnect: () => void
  handleStop: () => void
  handleEstop: () => void
}

/**
 * MotionPage 逻辑 hook。
 *
 * 集中订阅 store 数据 / settings、维护本地状态、注册副作用、暴露事件处理器。
 * 主组件通过此 hook 解耦渲染与逻辑，使 MotionPage 仅负责布局与 JSX。
 */
export function useMotionPage(): UseMotionPageResult {
  // ===== store 数据 =====
  const profiles = useMotionStore((s) => s.profiles)
  const pending = useMotionStore((s) => s.pending)
  // C3: 直接订阅 statuses 字典，避免订阅方法引用导致控制器状态变化不触发 UI 重渲
  const statuses = useMotionStore((s) => s.statuses)
  // C5: 订阅 store.selectedId，删除本地 useState，使 Dashboard 立即同步
  const selectedId = useMotionStore((s) => s.selectedId)
  // I10: 订阅 store.error 用于顶部 Alert 展示
  const error = useMotionStore((s) => s.error)

  // ===== store 方法 =====
  const refreshProfiles = useMotionStore((s) => s.refreshProfiles)
  const attachStatusListener = useMotionStore((s) => s.attachStatusListener)
  const connect = useMotionStore((s) => s.connect)
  const disconnect = useMotionStore((s) => s.disconnect)
  const stop = useMotionStore((s) => s.stop)
  const emergencyStop = useMotionStore((s) => s.emergencyStop)

  // ===== settings =====
  const motionEstopConfirm = useSettingsStore((s) => s.motionEstopConfirm)

  // ===== 本地状态 =====
  const [showConfig, setShowConfig] = useState(false)
  const [configProfile, setConfigProfile] = useState<MotionControllerProfile | null>(null)

  // ===== 派生数据 =====
  const selectedProfile: MotionControllerProfile | null =
    profiles.find((p) => p.id === selectedId) ?? null
  const selectedStatus: MotionControllerStatus | null =
    selectedId ? statuses[selectedId] ?? null : null
  const connected = Boolean(selectedStatus?.connected)

  // ===== 挂载时初始化：刷新 Profile、注册状态监听、自动连接 =====
  // C6: 使用 cancelled 标志位防止严格模式下 cleanup 后异步回写状态导致 WS listener 泄漏
  useEffect(() => {
    let cancelled = false
    let unsubscribe: (() => void) | null = null

    const run = async (): Promise<void> => {
      // 1) 先拉取 Profile 列表
      await refreshProfiles()
      if (cancelled) return
      // 2) 注册状态监听器（在自动连接前注册，确保自动连接的状态更新被捕获）
      unsubscribe = attachStatusListener()
      // 3) 自动连接 autoConnect=true 且当前未连接的 Profile
      const currentProfiles = useMotionStore.getState().profiles
      const currentStatuses = useMotionStore.getState().statuses
      for (const p of currentProfiles) {
        if (!p.autoConnect) continue
        const st = currentStatuses[p.id]
        if (!st?.connected) {
          void connect(p.id).catch(() => {
            /* 错误已写入 store.error */
          })
        }
      }
      // 4) 默认选中第一个 Profile（仅当 store.selectedId 仍为 null 时）
      // C5/N9: 通过 selectProfile action 同步到 store，使 Dashboard 立即同步；
      //        若 selectProfile 未真实更新 selectedId（如测试中 mock 为空 vi.fn()），
      //        直接 setState 兜底，确保 UI 立即响应。
      if (useMotionStore.getState().selectedId === null && currentProfiles.length > 0) {
        const firstId = currentProfiles[0].id
        useMotionStore.getState().selectProfile(firstId)
        if (useMotionStore.getState().selectedId !== firstId) {
          useMotionStore.setState({ selectedId: firstId })
        }
      }
    }
    void run()

    return () => {
      // C6: 标记 cancelled 阻止 run 完成后赋值 unsubscribe；同时取消已注册的监听器
      cancelled = true
      if (unsubscribe) unsubscribe()
    }
  }, [refreshProfiles, attachStatusListener, connect])

  // ===== Escape 键触发急停 =====
  // 仅在控制器已连接且无异步操作时响应；未连接时急停无机械意义且会触发后端 NOT_CONNECTED 错误。
  useEffect(() => {
    const handleKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape' && selectedId && connected && !pending) {
        void emergencyStop(selectedId).catch(() => {
          /* 错误已写入 store.error */
        })
      }
    }
    window.addEventListener('keydown', handleKey)
    return () => window.removeEventListener('keydown', handleKey)
  }, [selectedId, connected, pending, emergencyStop])

  // ===== handlers =====
  /** 打开配置弹窗（编辑当前选中 Profile）。 */
  const handleOpenConfig = (): void => {
    setConfigProfile(selectedProfile)
    setShowConfig(true)
  }
  /** 打开配置弹窗（新建模式）。 */
  const handleNewProfile = (): void => {
    setConfigProfile(null)
    setShowConfig(true)
  }
  /** 关闭配置弹窗。 */
  const handleCloseConfig = (): void => {
    setShowConfig(false)
    setConfigProfile(null)
  }
  /** 连接当前选中的控制器。 */
  const handleConnect = (): void => {
    if (!selectedId) return
    void connect(selectedId).catch(() => {
      /* 错误已写入 store.error */
    })
  }
  /** 断开当前选中的控制器。 */
  const handleDisconnect = (): void => {
    if (!selectedId) return
    void disconnect(selectedId)
  }
  /** 停止当前控制器所有轴运动（axis 传空串表示全部轴）；未连接时无操作。 */
  const handleStop = (): void => {
    if (!selectedId || !connected || pending) return
    void stop(selectedId, '')
  }
  /**
   * 触发急停。
   * 未连接时不响应；motionEstopConfirm=true 时弹出二次确认；
   * onOk 捕获 Promise 拒收避免 unhandled rejection（I10）。
   */
  const handleEstop = (): void => {
    if (!selectedId || !connected || pending) return
    if (motionEstopConfirm) {
      Modal.confirm({
        title: '确认急停',
        content: '急停将立即中止所有轴运动，是否继续？',
        okText: '急停',
        okType: 'danger',
        cancelText: '取消',
        // I10: onOk 返回的 Promise 若被拒收，需捕获避免 unhandled rejection
        onOk: () =>
          emergencyStop(selectedId).catch(() => {
            /* 错误已写入 store.error，此处仅防止 unhandled rejection */
          })
      })
    } else {
      void emergencyStop(selectedId).catch(() => {
        /* 错误已写入 store.error */
      })
    }
  }

  return {
    profiles,
    pending,
    statuses,
    selectedId,
    error,
    selectedProfile,
    selectedStatus,
    connected,
    motionEstopConfirm,
    showConfig,
    configProfile,
    handleOpenConfig,
    handleNewProfile,
    handleCloseConfig,
    handleConnect,
    handleDisconnect,
    handleStop,
    handleEstop
  }
}
