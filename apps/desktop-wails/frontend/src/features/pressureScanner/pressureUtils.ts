// W497 压力扫描阀页面共享工具函数。
import type { DeviceStatus } from '@/stores/deviceStore'
import {
  P1604_ATM_PRESSURE_INDEX,
  P1604_ATM_TEMPERATURE_INDEX
} from '@/shared/types/p1604'

/** 特殊通道（CH17 大气压 / CH18 大气温）的固定元信息。 */
const SPECIAL_CHANNELS: Record<number, { unit: string; title: string }> = {
  [P1604_ATM_PRESSURE_INDEX]: { unit: 'Pa', title: 'CH17 大气压力' },
  [P1604_ATM_TEMPERATURE_INDEX]: { unit: '°C', title: 'CH18 大气温度' }
}

/** 安全格式化数值，非有限数返回 '--'。 */
export function formatValue(v: number | undefined, precision: number): string {
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(precision) : '--'
}

/**
 * 返回通道对应的单位：CH1~CH16 跟随全局压力单位，CH17 锁定 Pa，CH18 锁定 °C。
 */
export function getChannelUnit(index: number, pressureUnit: string): string {
  return SPECIAL_CHANNELS[index]?.unit ?? pressureUnit
}

/** 返回通道显示标题。 */
export function channelTitle(index: number): string {
  return SPECIAL_CHANNELS[index]?.title ?? `CH${index + 1}`
}

/** 连接按钮显示属性。 */
export interface ConnectionButtonProps {
  text: string
  danger: boolean
  disabled: boolean
  ghost: boolean
}

/** 连接卡片 UI 状态（连接按钮 + 状态标签）。 */
export interface ConnectionUiState {
  connButtonProps: ConnectionButtonProps
  statusTag: { color: string; text: string }
}

/**
 * 根据设备状态、驱动来源与操作中标志推导连接按钮和状态标签。
 *
 * 关键规则：mock 在线时仍允许点击"连接真实设备"，避免无法从模拟模式切到真实设备；
 * 真实设备在线时连接按钮禁用显示"已连接"。
 */
export function deriveConnectionUiState(
  deviceStatus: DeviceStatus | undefined,
  isMockDriver: boolean,
  connecting: boolean
): ConnectionUiState {
  if (connecting) {
    return {
      connButtonProps: { text: '连接中...', danger: false, disabled: true, ghost: false },
      statusTag: { color: 'processing', text: '连接中' }
    }
  }
  switch (deviceStatus) {
    case 'online':
      return {
        connButtonProps: isMockDriver
          ? { text: '连接真实设备', danger: false, disabled: false, ghost: false }
          : { text: '已连接', danger: false, disabled: true, ghost: false },
        statusTag: { color: 'success', text: isMockDriver ? '已连接（模拟）' : '已连接' }
      }
    case 'connecting':
      return {
        connButtonProps: { text: '设备连接中...', danger: false, disabled: true, ghost: false },
        statusTag: { color: 'processing', text: '连接中' }
      }
    case 'reconnecting':
      return {
        connButtonProps: { text: '设备连接中...', danger: false, disabled: true, ghost: false },
        statusTag: { color: 'warning', text: '重连中' }
      }
    case 'error':
      return {
        connButtonProps: { text: '连接失败，点击重试', danger: true, disabled: false, ghost: false },
        statusTag: { color: 'error', text: '通信异常' }
      }
    case 'disconnected':
      return {
        connButtonProps: { text: '立即连接', danger: false, disabled: false, ghost: true },
        statusTag: { color: 'default', text: '未连接' }
      }
    default:
      return {
        connButtonProps: { text: '立即连接', danger: false, disabled: false, ghost: true },
        statusTag: { color: 'default', text: '未知' }
      }
  }
}
