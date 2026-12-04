// W497 CDP 操作卡片交互逻辑 hook
//
// 集中维护 CDPOperationsCard 的：
//   - store / settings 订阅；
//   - baudSelected 状态（默认取自 settingsStore.cdpBaudRate）；
//   - 清零 / 取消清零 / 波特率切换的 Modal.confirm + message 提示。
//
// 抽离目的：让 CDPOperationsCard 组件函数仅负责 JSX 渲染，控制在 60 行以内。
//
// 同时修复：
//   - N7：baudSelected 默认值改为 settingsStore.cdpBaudRate，不再硬编码 4800；
//   - I15：catch 子句使用 toErrorMessage 替代 (err as Error).message 断言。

import { useEffect, useState } from 'react'
import { Modal, message } from 'antd'
import { useCDPStore } from '@/stores/cdpStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { toErrorMessage } from '@/shared/errors'

/** useCDPOperations 返回值。 */
export interface UseCDPOperationsResult {
  /** 是否有异步操作进行中（用于按钮 loading）。 */
  loading: boolean
  /** 当前选中的波特率。 */
  baudSelected: number
  /** 切换波特率：调用 setBaudRate，成功后更新本地选中值。 */
  handleBaudChange: (baud: number) => Promise<void>
  /** 触发清零确认弹窗。 */
  handleZeroClear: () => void
  /** 触发取消清零确认弹窗。 */
  handleCancelZero: () => void
}

/**
 * useCDPOperations 封装 CDP 操作卡片的所有交互逻辑。
 *
 * @param deviceId CDP 设备 ID
 */
export function useCDPOperations(deviceId: string): UseCDPOperationsResult {
  // store 字段与方法
  const loading = useCDPStore((s) => s.loading)
  const deviceInfo = useCDPStore((s) => s.deviceInfo)
  const zeroClear = useCDPStore((s) => s.zeroClear)
  const cancelZero = useCDPStore((s) => s.cancelZero)
  const setBaudRate = useCDPStore((s) => s.setBaudRate)

  // 波特率默认值取自 settingsStore.cdpBaudRate（修复原 N7 硬编码 4800）
  const cdpBaudRate = useSettingsStore((s) => s.cdpBaudRate)
  const [baudSelected, setBaudSelected] = useState<number>(cdpBaudRate)

  // 设备真实波特率拉取成功后同步本地选中值
  useEffect(() => {
    if (deviceInfo?.baudRate && deviceInfo.baudRate > 0) {
      setBaudSelected(deviceInfo.baudRate)
    }
  }, [deviceInfo?.baudRate])

  // 处理「清零」：弹 Modal.confirm 二次确认
  const handleZeroClear = (): void => {
    Modal.confirm({
      title: '确认执行清零？',
      content: '清零操作会将当前压力值作为零点偏移。请确认当前压力源已稳定在零位。',
      okText: '执行清零',
      cancelText: '取消',
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await zeroClear(deviceId)
          void message.success('清零成功')
        } catch (err) {
          // store 已经写入 lastError，这里仅提示
          void message.error(`清零失败：${toErrorMessage(err)}`)
        }
      }
    })
  }

  // 处理「取消清零」：弹 Modal.confirm 二次确认
  const handleCancelZero = (): void => {
    Modal.confirm({
      title: '确认取消清零偏移？',
      content: '此操作会清除当前的零点偏移量，恢复到设备的原始零点。',
      okText: '取消清零',
      cancelText: '关闭',
      onOk: async () => {
        try {
          await cancelZero(deviceId)
          void message.success('已取消清零偏移')
        } catch (err) {
          void message.error(`取消清零失败：${toErrorMessage(err)}`)
        }
      }
    })
  }

  // 处理「波特率切换」：调用 setBaudRate，成功后更新本地选中值
  const handleBaudChange = async (baud: number): Promise<void> => {
    try {
      await setBaudRate(deviceId, baud)
      setBaudSelected(baud)
      void message.success(`波特率已切换至 ${baud}`)
    } catch (err) {
      void message.error(`波特率切换失败：${toErrorMessage(err)}`)
    }
  }

  return {
    loading,
    baudSelected,
    handleBaudChange,
    handleZeroClear,
    handleCancelZero
  }
}
