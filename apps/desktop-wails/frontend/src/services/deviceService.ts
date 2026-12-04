// W497 设备前端服务（前端 → Wails 后端）
//
// 通过 Wails 运行时调用后端 DeviceService 暴露的方法，主动拉取设备列表
// 用于页面进入时同步当前状态到 deviceStore，避免依赖 WS 事件增量更新导致
// 首次进入页面时 deviceStore.list 为空、状态显示 undefined。
//
// 设计说明：
//   - 复用 shared/wailsRuntime 的 runtimeCall，与 settingsService / connectionService 同模式
//   - DeviceDTO 字段与后端 DeviceService.List 返回值对齐
//   - 调用方负责将 DeviceDTO[] 转换为 DeviceRow[] 写入 deviceStore

import { runtimeCall } from '../shared/wailsRuntime'
import type { DeviceStatus } from '@/stores/deviceStore'

// 后端 DeviceService 在 Wails 路由中的服务名前缀
const SVC_DEVICE = 'w497/desktop-wails/adapters/inbound/wails.DeviceService'

// 后端返回的设备 DTO（与 DevicesPage 中的 DeviceDTO 对齐）
export interface DeviceDTO {
  id: string
  type: string
  status: string
  driver: string
}

/**
 * 拉取当前所有设备的最新状态。
 *
 * 用于页面进入时主动同步 deviceStore，避免依赖 WS device.status 事件
 * 增量更新导致首次进入页面时状态为空。
 *
 * @returns 设备列表（id / type / status）
 */
export function listDevices(): Promise<DeviceDTO[]> {
  return runtimeCall<DeviceDTO[]>(SVC_DEVICE, 'List')
}

/**
 * 拉取设备列表并转换 deviceStore.DeviceRow[] 格式。
 *
 * 便捷封装：调用 listDevices 后将 status 字段强类型化为 DeviceStatus，
 * 缺失时兜底为 'disconnected'。
 *
 * @returns DeviceRow[] 可直接写入 deviceStore.setList
 */
export async function fetchDeviceRows(): Promise<{
  id: string
  type: string
  status: DeviceStatus
  driver: string
}[]> {
  const list = await listDevices()
  return list.map((d) => ({
    id: d.id,
    type: d.type,
    status: (d.status as DeviceStatus) ?? 'disconnected',
    driver: d.driver ?? ''
  }))
}
