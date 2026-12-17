// W497 运行时连接切换前端服务（前端 → Wails 后端）
//
// 通过 Wails 运行时 `Call.ByName` 调用后端 ConnectionService 暴露的方法，
// 让用户在 EnvSensorPage / CalibratorPage 修改串口/从站/波特率后无需重启应用
// 即可立即切换真实/mock 驱动。
//
// 设计说明：
//   - 统一复用 shared/wailsRuntime 的 runtimeCall，避免各 service 重复实现运行时探测；
//   - 与 settingsService.ts 同模式：参数顺序与后端 ConnectionService 方法严格对齐；
//   - 失败时由调用方在 try/catch 中处理，本服务不吞错；
//   - 后端 Connect 失败会自动回退 mock 并返回错误，调用方需明确提示用户"已回退"。

import { runtimeCall } from '../shared/wailsRuntime'

// 后端 ConnectionService 在 Wails 路由中的服务名前缀
const SVC_CONNECTION = 'w497/desktop-wails/adapters/inbound/wails.ConnectionService'

/**
 * 立即以真实驱动连接温湿度计（HMP60/HMP110 Modbus RTU）。
 *
 * 内部行为：Close 当前设备 + Register 真实 env_sensor 驱动；
 * 真实驱动注册失败时后端自动回退 mock 并返回错误，调用方应明确提示用户。
 *
 * @param deviceId 温湿度计设备 ID（与 settings.envDeviceId 一致）
 * @param port     串口号（如 "COM11"）
 * @param slaveId  Modbus 从站地址（1..247）
 * @param baudRate 波特率（19200 等）
 */
export function envSensorConnect(
  deviceId: string,
  port: string,
  slaveId: number,
  baudRate: number
): Promise<void> {
  return runtimeCall<void>(
    SVC_CONNECTION,
    'EnvSensorConnect',
    deviceId,
    port,
    slaveId,
    baudRate
  )
}

/**
 * 切换温湿度计到 mock 模式（运行时"断开真实设备"）。
 *
 * 内部行为：Close 当前设备 + Register mock 驱动，让前端 EnvPanel 仍有数据源。
 * 不会真正"断开"设备槽位，因为 Dashboard EnvPanel 依赖该设备 ID 推送数据。
 *
 * @param deviceId 温湿度计设备 ID
 */
export function envSensorDisconnect(deviceId: string): Promise<void> {
  return runtimeCall<void>(SVC_CONNECTION, 'EnvSensorDisconnect', deviceId)
}

/**
 * 立即以真实驱动连接 CDP 压力校验仪。
 *
 * 内部行为：Close 当前设备 + Register 真实 cdp 驱动；
 * 真实驱动注册失败时后端自动回退 mock 并返回错误。
 *
 * @param deviceId CDP 设备 ID（与 settings.cdpDeviceId 一致）
 * @param port     串口号（如 "COM8"）
 * @param address  CDP 模块地址（如 "001"）
 * @param baudRate 波特率（4800 等）
 */
export function cdpConnect(
  deviceId: string,
  port: string,
  address: string,
  baudRate: number
): Promise<void> {
  return runtimeCall<void>(
    SVC_CONNECTION,
    'CDPConnect',
    deviceId,
    port,
    address,
    baudRate
  )
}

/**
 * 切换 CDP 到 mock 模式（运行时"断开真实设备"）。
 *
 * 内部行为：Close 当前设备 + Register mock 驱动。校验仪页面仍有数据源，
 * 适用于无硬件联调。注意：这不是真正的离线，设备状态仍为 online（mock）。
 *
 * @param deviceId CDP 设备 ID
 */
export function cdpDisconnect(deviceId: string): Promise<void> {
  return runtimeCall<void>(SVC_CONNECTION, 'CDPDisconnect', deviceId)
}

/**
 * 彻底断开 CDP（真正离线，不回退 mock）。
 *
 * 内部行为：仅 Close 当前设备，不重新注册 mock 驱动；设备从管理器移除，
 * 前端状态指示灯转为"未连接"，校验仪页面不再有数据源。
 *
 * @param deviceId CDP 设备 ID
 */
export function cdpForceDisconnect(deviceId: string): Promise<void> {
  return runtimeCall<void>(SVC_CONNECTION, 'CDPForceDisconnect', deviceId)
}

/**
 * 立即以真实驱动连接 DAQ-P-1604 压力扫描阀。
 *
 * 内部行为：Close 当前设备 + Register 真实 p1604 驱动（TCP 握手 + 启动数据流）；
 * 真实驱动注册失败时保持未连接状态并返回错误。
 *
 * @param deviceId       压力扫描阀设备 ID（与 settings.p1604DeviceId 一致）
 * @param host           设备 IP（如 "192.168.3.101"）
 * @param port           TCP 端口（默认 9000）
 * @param samplePeriodMs 数据流采样周期（毫秒，10..1000）
 * @param unit           压力单位（psi / Pa / kPa / MPa / kgf/cm²）
 */
export function p1604Connect(
  deviceId: string,
  host: string,
  port: number,
  samplePeriodMs: number,
  unit: string
): Promise<void> {
  return runtimeCall<void>(
    SVC_CONNECTION,
    'P1604Connect',
    deviceId,
    host,
    port,
    samplePeriodMs,
    unit
  )
}

/**
 * 切换压力扫描阀到 mock 模式（运行时"断开真实设备"）。
 *
 * 内部行为：Close 当前设备 + Register mock 驱动，让压力扫描阀页面仍有 18 通道模拟数据源。
 *
 * @param deviceId 压力扫描阀设备 ID
 */
export function p1604Disconnect(deviceId: string): Promise<void> {
  return runtimeCall<void>(SVC_CONNECTION, 'P1604Disconnect', deviceId)
}
