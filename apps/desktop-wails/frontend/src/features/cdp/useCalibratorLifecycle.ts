// W497 CDP 压力校验仪页面生命周期 hook
//
// 集中维护 CalibratorPage 的副作用，使主组件函数仅负责布局渲染。
//
// 关键设计（修复原 useEffect 注释与依赖不一致的问题）：
//   - 订阅 effect 依赖 [deviceId]：deviceId 变化时重新订阅，
//     cleanup 仅取消订阅（清理定时器），不清空历史，避免 UI 闪烁；
//   - 卸载 effect 使用空依赖数组：仅在组件真正卸载时执行 reset()，
//     清空 store 避免下次进入页面看到陈旧数据；
//   - 错误自动消失 effect 依赖 [lastError]：lastError 变化时启动 3s 定时器。
//
// 三类 effect 职责分离，避免在 deviceId 变化时误清空历史曲线。

import { useEffect, useRef } from 'react'
import { useCDPStore } from '@/stores/cdpStore'
import { ERROR_AUTO_DISMISS_MS, POLL_INTERVAL_MS } from './calibratorUtils'

/**
 * useCalibratorLifecycle 管理 CDP 校验仪页面的订阅、轮询与卸载清理。
 *
 * @param deviceId 当前 CDP 设备 ID（来自 settingsStore.cdpDeviceId）
 * @returns lastError - 当前最近一次错误信息（用于顶部 Alert 横幅）
 */
export function useCalibratorLifecycle(deviceId: string): string {
  // store 字段与方法（按需订阅，避免无关重渲染）
  const lastError = useCDPStore((s) => s.lastError)
  const refresh = useCDPStore((s) => s.refresh)
  const pollMeasurement = useCDPStore((s) => s.pollMeasurement)
  const clearError = useCDPStore((s) => s.clearError)
  const reset = useCDPStore((s) => s.reset)

  // 定时器引用，便于 cleanup 时清理
  const pollTimerRef = useRef<number | null>(null)
  const errorTimerRef = useRef<number | null>(null)

  // deviceId 变化时重新订阅：立即 refresh 一次 + 启动 1s 轮询定时器
  // cleanup 仅取消订阅（清理定时器），不清空历史，避免 deviceId 切换造成 UI 闪烁
  useEffect(() => {
    void refresh(deviceId)

    pollTimerRef.current = window.setInterval(() => {
      void pollMeasurement(deviceId)
    }, POLL_INTERVAL_MS)

    return () => {
      if (pollTimerRef.current !== null) {
        window.clearInterval(pollTimerRef.current)
        pollTimerRef.current = null
      }
    }
  }, [deviceId, refresh, pollMeasurement])

  // lastError 变化时启动 3s 自动消失定时器
  useEffect(() => {
    if (!lastError) return
    if (errorTimerRef.current !== null) {
      window.clearTimeout(errorTimerRef.current)
    }
    errorTimerRef.current = window.setTimeout(() => {
      clearError()
      errorTimerRef.current = null
    }, ERROR_AUTO_DISMISS_MS)

    return () => {
      if (errorTimerRef.current !== null) {
        window.clearTimeout(errorTimerRef.current)
        errorTimerRef.current = null
      }
    }
  }, [lastError, clearError])

  // 组件真正卸载时清空 store，避免下次进入页面看到陈旧数据
  // 使用空依赖数组：仅在 unmount 时执行，不在 deviceId 变化时触发
  useEffect(() => {
    return () => {
      if (pollTimerRef.current !== null) {
        window.clearInterval(pollTimerRef.current)
        pollTimerRef.current = null
      }
      if (errorTimerRef.current !== null) {
        window.clearTimeout(errorTimerRef.current)
        errorTimerRef.current = null
      }
      reset()
    }
  }, [reset])

  return lastError
}
