// W497 CDP 压力校验仪前端服务（前端 → Wails 后端）
//
// 通过共享的 Wails 运行时封装 `runtimeCall` 调用后端 CDPService 暴露的方法，
// 覆盖实时测量、清零/取消清零、波特率切换、量程/版本/传感器类型查询等场景。
//
// 设计说明：
//   - 运行时调用统一抽取到 ../shared/wailsRuntime.ts，避免与 motionService / testService
//     重复实现 Call.ByName 探测逻辑；
//   - 所有方法均通过变参形式调用 `runtimeCall<T>(SVC, methodName, ...args)`，
//     由 Wails 运行时完成 JSON 序列化并转发至后端；
//   - 类型定义统一来自 `../shared/types/cdp`，与后端 Go 类型字段对齐。

import type {
  CDPDeviceInfo,
  CDPMeasurement,
  CDPRange
} from '../shared/types/cdp'
import { runtimeCall } from '../shared/wailsRuntime'

// 后端 CDPService 在 Wails 路由中的服务名前缀
const SVC_CDP = 'w497/desktop-wails/adapters/inbound/wails.CDPService'

// ============================================================================
// 测量与操作 API
// ============================================================================

/**
 * 读取当前压力测量值。
 *
 * @param id 设备唯一标识（默认 "cdp-1"）。
 * @returns 测量值 DTO，含原始数值、单位与归一化 Pa 值。
 */
export function readMeasurement(id: string): Promise<CDPMeasurement> {
  return runtimeCall<CDPMeasurement>(SVC_CDP, 'CDPReadMeasurement', id)
}

/**
 * 执行清零操作。
 *
 * 当当前压力偏差小于 2% FS 时生效，用于扣除零位偏移。
 *
 * @param id 设备唯一标识。
 */
export function zeroClear(id: string): Promise<void> {
  return runtimeCall<void>(SVC_CDP, 'CDPZeroClear', id)
}

/**
 * 取消清零偏移量，恢复原始零位。
 *
 * @param id 设备唯一标识。
 */
export function cancelZero(id: string): Promise<void> {
  return runtimeCall<void>(SVC_CDP, 'CDPCancelZero', id)
}

/**
 * 设置设备波特率。
 *
 * 允许值：4800 / 9600 / 19200 / 38400 / 115200。
 * 注意：更改后需重新创建客户端连接才能以新波特率通信。
 *
 * @param id   设备唯一标识。
 * @param baud 波特率数值。
 */
export function setBaudRate(id: string, baud: number): Promise<void> {
  return runtimeCall<void>(SVC_CDP, 'CDPSetBaudRate', id, baud)
}

// ============================================================================
// 协议级查询 API
// ============================================================================

/**
 * 读取量程信息。
 *
 * 注意：mock 模式下后端会返回错误，前端应回退到默认值。
 *
 * @param id 设备唯一标识。
 */
export function readRange(id: string): Promise<CDPRange> {
  return runtimeCall<CDPRange>(SVC_CDP, 'CDPReadRange', id)
}

/**
 * 读取软件版本号。
 *
 * @param id 设备唯一标识。
 */
export function readSoftwareVersion(id: string): Promise<string> {
  return runtimeCall<string>(SVC_CDP, 'CDPReadSoftwareVersion', id)
}

/**
 * 读取传感器类型（"A"/"D"/"G"）。
 *
 * @param id 设备唯一标识。
 */
export function readSensorType(id: string): Promise<string> {
  return runtimeCall<string>(SVC_CDP, 'CDPReadSensorType', id)
}

/**
 * 并发查询多个协议字段，合并为综合设备信息。
 *
 * 后端通过 sync.WaitGroup 并发执行 4 个协议查询，单次约 2s 而非 8s。
 * 任一查询失败时该字段为空但其他字段仍填充。
 *
 * @param id 设备唯一标识。
 */
export function getDeviceInfo(id: string): Promise<CDPDeviceInfo> {
  return runtimeCall<CDPDeviceInfo>(SVC_CDP, 'CDPGetDeviceInfo', id)
}
