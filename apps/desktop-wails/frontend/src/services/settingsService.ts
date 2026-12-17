// W497 设置前端服务（前端 → Wails 后端）
//
// 通过 Wails 运行时 `Call.ByName` 调用后端 SettingsService 暴露的方法，
// 将前端 settingsStore 中的 CDP / 温湿度计 / 压力扫描阀配置同步到磁盘文件
// （%APPDATA%/W497/cdp-settings.json / env-sensor-settings.json / p1604-settings.json），
// 以便后端 App.Startup 在下次启动时读取并按 autoConnect 注册真实/mock 设备。
//
// 设计说明：
//   - 统一复用 shared/wailsRuntime 的 runtimeCall，避免各 service 重复实现运行时探测；
//   - Wails v3 默认不支持直接传递 struct（部分版本支持），为兼容性使用拆参形式；
//   - 字段顺序与后端 SettingsService.SaveCDPConfigFields / SaveEnvSensorConfigFields 严格对齐。

import { runtimeCall } from '../shared/wailsRuntime'

// 后端 SettingsService 在 Wails 路由中的服务名前缀
const SVC_SETTINGS = 'w497/desktop-wails/adapters/inbound/wails.SettingsService'

// CDP 配置参数接口（与 settingsStore 字段对齐）。
export interface CDPSettingsParams {
  cdpDeviceId: string
  cdpPort: string
  cdpAddress: string
  cdpBaudRate: number
  cdpAutoConnect: boolean
}

/**
 * 将 CDP 配置保存到磁盘文件（%APPDATA%/W497/cdp-settings.json）。
 *
 * 后端 App.Startup 下次启动时会读取该文件，按 cdpAutoConnect 决定
 * 注册真实 CDP 驱动还是 mock 驱动。
 *
 * @param params CDP 配置参数。
 */
export function saveCDPConfig(params: CDPSettingsParams): Promise<void> {
  return runtimeCall<void>(
    SVC_SETTINGS,
    'SaveCDPConfigFields',
    params.cdpDeviceId,
    params.cdpPort,
    params.cdpAddress,
    params.cdpBaudRate,
    params.cdpAutoConnect
  )
}

// 温湿度计配置参数接口（与 settingsStore 字段对齐）。
export interface EnvSensorSettingsParams {
  envDeviceId: string
  envPort: string
  envSlaveId: number
  envBaudRate: number
  envAutoConnect: boolean
}

/**
 * 将温湿度计配置保存到磁盘文件（%APPDATA%/W497/env-sensor-settings.json）。
 *
 * 后端 App.Startup 下次启动时会读取该文件，按 envAutoConnect 决定
 * 注册真实 env_sensor 驱动（Modbus RTU）还是 mock 驱动。
 *
 * @param params 温湿度计配置参数。
 */
export function saveEnvSensorConfig(params: EnvSensorSettingsParams): Promise<void> {
  return runtimeCall<void>(
    SVC_SETTINGS,
    'SaveEnvSensorConfigFields',
    params.envDeviceId,
    params.envPort,
    params.envSlaveId,
    params.envBaudRate,
    params.envAutoConnect
  )
}

// DAQ-P-1604 压力扫描阀配置参数接口（与 settingsStore 字段对齐）。
export interface P1604SettingsParams {
  p1604DeviceId: string
  p1604Host: string
  p1604Port: number
  p1604SamplePeriodMs: number
  p1604Unit: string
  p1604AutoConnect: boolean
}

/**
 * 将压力扫描阀配置保存到磁盘文件（%APPDATA%/W497/p1604-settings.json）。
 *
 * 后端 App.Startup 下次启动时会读取该文件，按 p1604AutoConnect 决定
 * 注册真实 p1604 驱动（TCP 数据流）还是 mock 驱动。
 *
 * @param params 压力扫描阀配置参数。
 */
export function saveP1604Config(params: P1604SettingsParams): Promise<void> {
  return runtimeCall<void>(
    SVC_SETTINGS,
    'SaveP1604ConfigFields',
    params.p1604DeviceId,
    params.p1604Host,
    params.p1604Port,
    params.p1604SamplePeriodMs,
    params.p1604Unit,
    params.p1604AutoConnect
  )
}
