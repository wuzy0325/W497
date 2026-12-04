// settingsStore: 集中维护测试任务的可配置阈值（FR-AUTO-05/06/07/08、TBD-03）
//
// 这些参数原本散落在 DashboardPage 中硬编码，违反"单一信息源"。
// 改为 store 集中维护并在 /settings 页面提供编辑入口。
//
// 持久化：使用 zustand 的 persist 中间件写入 localStorage，
// 避免用户在 /settings 页改完后因刷新/重启进程而丢失。
//
// CDP 配置同步（spec add-cdp-pressure-calibrator Task 17）：
//   - update 方法在 patch 包含 cdp* 字段时，异步调用 settingsService.saveCDPConfig
//     将配置同步到磁盘文件 %APPDATA%/W497/cdp-settings.json；
//   - 后端 App.Startup 启动时读取该文件，按 cdpAutoConnect 决定注册真实/mock CDP；
//   - 同步失败不回滚 store 状态（前端 UI 立即生效，磁盘文件下次再同步），
//     但弹 message.error 让用户感知，避免静默吞错导致下次重启配置丢失。
//
// 温湿度计配置同步（对齐 CDP 模式）：
//   - update 方法在 patch 包含 env* 字段时，异步调用 settingsService.saveEnvSensorConfig
//     将配置同步到磁盘文件 %APPDATA%/W497/env-sensor-settings.json；
//   - 后端 App.Startup 启动时读取该文件，按 envAutoConnect 决定注册真实/mock env_sensor；
//   - 失败处理与 CDP 一致：不回滚 store 状态，弹 message.error 提示用户。
import { create } from 'zustand'
import { persist, createJSONStorage } from 'zustand/middleware'
import { message } from 'antd'
import * as settingsService from '../services/settingsService'

export interface SettingsState {
  // 稳态判定（FR-AUTO-05/06/07）
  stableEps: number       // 稳态容忍度 m/s
  stableKeepS: number     // 稳态保持时长 s
  stableTimeoutS: number  // 稳态超时 s
  // 采样窗口（FR-AUTO-08）
  sampleWindowS: number   // s
  // 合格判据（FR-RPT-01 / TBD-04）
  passThreshold: number   // 允差 ±% / 单位 m/s
  // 安装半径（TBD-03，影响线速度换算）
  radiusM: number         // m
  // PID 默认参数（FR-PID-01）
  pidKp: number
  pidKi: number
  pidKd: number
  // 运动控制全局参数（FR-MOT-04）
  motionDefaultJogStep: number    // 默认 jog 步长（°），点动操作时的单步位移量
  motionDefaultSpeed: number      // 默认定位速度（°/s），绝对定位时的角速度
  motionEstopConfirm: boolean     // 急停前是否需要二次确认，避免误触急停

  // CDP 压力校验仪配置（spec add-cdp-pressure-calibrator Task 16）
  cdpDeviceId: string         // CDP 设备 ID（与后端注册的 ID 一致，默认 'cdp-1'）
  cdpPort: string             // CDP 串口号（如 'COM8'）
  cdpAddress: string          // CDP 模块地址（如 '001'）
  cdpBaudRate: number         // CDP 波特率（默认 4800）
  cdpAutoConnect: boolean     // 启动时是否自动注册真实 CDP 设备（false 时注册 mock）

  // 温湿度计配置（HMP60/HMP110 Modbus RTU，对齐 CDP 模式）
  envDeviceId: string         // 温湿度计设备 ID（与后端注册的 ID 一致，默认 'env-1'）
  envPort: string             // 串口号（如 'COM11'）
  envSlaveId: number          // Modbus 从站地址（1..247，默认 240）
  envBaudRate: number         // 波特率（默认 19200）
  envAutoConnect: boolean     // 启动时是否自动注册真实驱动（false 时注册 mock）

  update: (patch: Partial<SettingsState>) => void
  reset: () => void
}

// 默认值（可在 /settings 页修改）
const DEFAULTS = {
  stableEps: 0.2,
  stableKeepS: 3,
  stableTimeoutS: 30,
  sampleWindowS: 10,
  passThreshold: 5,
  radiusM: 0.001,
  pidKp: 0.6,
  pidKi: 0.4,
  pidKd: 0.05,
  // 运动控制全局参数默认值（FR-MOT-04）
  motionDefaultJogStep: 1,    // 默认 jog 步长 1°
  motionDefaultSpeed: 10,     // 默认定位速度 10°/s
  motionEstopConfirm: true,   // 默认开启急停二次确认
  // CDP 压力校验仪默认值（与后端 cdp.DefaultBaudRate/DefaultAddress 对齐）
  cdpDeviceId: 'cdp-1',
  cdpPort: 'COM8',
  cdpAddress: '001',
  cdpBaudRate: 4800,
  cdpAutoConnect: false,       // 默认 mock 模式，避免无设备时启动报错
  // 温湿度计默认值（与后端 envsensor.DefaultBaudRate/DefaultSlaveID 对齐）
  envDeviceId: 'env-1',
  envPort: 'COM11',
  envSlaveId: 240,
  envBaudRate: 19200,
  envAutoConnect: false        // 默认 mock 模式，避免无设备时启动报错
}

export const useSettingsStore = create<SettingsState>()(
  persist(
    (set, get) => ({
      ...DEFAULTS,
      update: (patch) => {
        set((s) => ({ ...s, ...patch }))
        // 若 patch 包含任一 cdp* 字段，异步同步到磁盘文件，
        // 供后端 App.Startup 下次启动时读取并按 cdpAutoConnect 注册真实/mock CDP 设备
        const hasCDPFields = Object.keys(patch).some((k) => k.startsWith('cdp'))
        if (hasCDPFields) {
          const s = get()
          void settingsService
            .saveCDPConfig({
              cdpDeviceId: s.cdpDeviceId,
              cdpPort: s.cdpPort,
              cdpAddress: s.cdpAddress,
              cdpBaudRate: s.cdpBaudRate,
              cdpAutoConnect: s.cdpAutoConnect
            })
            .catch((err) => {
              // 同步失败不回滚 store 状态（前端 UI 立即生效，磁盘文件下次再同步），
              // 但必须弹 message.error 让用户感知——原实现仅 console.warn 会被吞掉，
              // 导致用户以为保存成功但文件根本没写，下次重启配置丢失。
              console.error('[settingsStore] CDP 配置同步到磁盘失败', err)
              void message.error(`CDP 配置保存到磁盘失败：${err instanceof Error ? err.message : String(err)}`)
            })
        }
        // 温湿度计配置同步（与 CDP 同模式）
        const hasEnvFields = Object.keys(patch).some((k) => k.startsWith('env'))
        if (hasEnvFields) {
          const s = get()
          void settingsService
            .saveEnvSensorConfig({
              envDeviceId: s.envDeviceId,
              envPort: s.envPort,
              envSlaveId: s.envSlaveId,
              envBaudRate: s.envBaudRate,
              envAutoConnect: s.envAutoConnect
            })
            .catch((err) => {
              // 与 CDP 同模式：弹 message.error 让用户感知保存失败
              console.error('[settingsStore] 温湿度计配置同步到磁盘失败', err)
              void message.error(`温湿度计配置保存到磁盘失败：${err instanceof Error ? err.message : String(err)}`)
            })
        }
      },
      reset: () => set({ ...DEFAULTS })
    }),
    {
      name: 'w497-settings',
      storage: createJSONStorage(() => localStorage),
      // 仅持久化数据字段，不持久化方法
      partialize: (s) => ({
        stableEps: s.stableEps,
        stableKeepS: s.stableKeepS,
        stableTimeoutS: s.stableTimeoutS,
        sampleWindowS: s.sampleWindowS,
        passThreshold: s.passThreshold,
        radiusM: s.radiusM,
        pidKp: s.pidKp,
        pidKi: s.pidKi,
        pidKd: s.pidKd,
        // 运动控制全局参数（FR-MOT-04）
        motionDefaultJogStep: s.motionDefaultJogStep,
        motionDefaultSpeed: s.motionDefaultSpeed,
        motionEstopConfirm: s.motionEstopConfirm,
        // CDP 压力校验仪配置（spec add-cdp-pressure-calibrator Task 16）
        cdpDeviceId: s.cdpDeviceId,
        cdpPort: s.cdpPort,
        cdpAddress: s.cdpAddress,
        cdpBaudRate: s.cdpBaudRate,
        cdpAutoConnect: s.cdpAutoConnect,
        // 温湿度计配置
        envDeviceId: s.envDeviceId,
        envPort: s.envPort,
        envSlaveId: s.envSlaveId,
        envBaudRate: s.envBaudRate,
        envAutoConnect: s.envAutoConnect
      }),
      // 版本号升至 4：新增温湿度计配置字段，zustand persist 会自动合并旧数据
      version: 4
    }
  )
)
