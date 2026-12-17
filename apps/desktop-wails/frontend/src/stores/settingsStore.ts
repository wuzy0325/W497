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
//
// 压力扫描阀（DAQ-P-1604）配置同步（对齐 CDP/env 模式）：
//   - update 方法在 patch 包含 p1604* 字段时，异步调用 settingsService.saveP1604Config
//     将配置同步到磁盘文件 %APPDATA%/W497/p1604-settings.json；
//   - 后端 App.Startup 启动时读取该文件，按 p1604AutoConnect 决定注册真实/mock p1604。
import { create } from 'zustand'
import { persist, createJSONStorage } from 'zustand/middleware'
import { message } from 'antd'
import * as settingsService from '../services/settingsService'
import {
  P1604_DEFAULT_DEVICE_ID,
  P1604_DEFAULT_HOST,
  P1604_DEFAULT_PORT,
  P1604_DEFAULT_SAMPLE_PERIOD_MS,
  P1604_DEFAULT_UNIT,
  type P1604PressureUnit
} from '../shared/types/p1604'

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

  // 压力扫描阀（DAQ-P-1604）配置（对齐 CDP/env 模式）
  p1604DeviceId: string              // 设备 ID（默认 'p1604-1'）
  p1604Host: string                  // 设备 IP（默认 '192.168.3.101'）
  p1604Port: number                  // TCP 端口（默认 9000）
  p1604SamplePeriodMs: number        // 数据流采样周期 ms（默认 100）
  p1604Unit: P1604PressureUnit       // 压力单位（默认 'psi'）
  p1604AutoConnect: boolean          // 启动时是否自动注册真实驱动（false 时注册 mock）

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
  envAutoConnect: false,       // 默认 mock 模式，避免无设备时启动报错
  // 压力扫描阀（DAQ-P-1604）默认值（复用 shared/types/p1604 常量，与后端 p1604.Default* 对齐）
  p1604DeviceId: P1604_DEFAULT_DEVICE_ID,
  p1604Host: P1604_DEFAULT_HOST,
  p1604Port: P1604_DEFAULT_PORT,
  p1604SamplePeriodMs: P1604_DEFAULT_SAMPLE_PERIOD_MS,
  p1604Unit: P1604_DEFAULT_UNIT as P1604PressureUnit,
  p1604AutoConnect: false      // 默认 mock 模式，避免无设备时启动报错
}

/** 配置字段变更后需要异步同步到磁盘的配置分组描述。 */
interface DiskSyncSpec {
  /** 字段前缀（patch key 以该前缀开头即触发同步）。 */
  prefix: string
  /** 日志与错误提示中的配置名称。 */
  label: string
  /** 将当前完整 store 状态写入后端配置文件。 */
  save: (state: SettingsState) => Promise<void>
}

/** 磁盘同步配置分组：CDP / 温湿度计 / 压力扫描阀（顺序与原实现一致）。 */
const DISK_SYNCS: DiskSyncSpec[] = [
  {
    prefix: 'cdp',
    label: 'CDP 配置',
    save: (s) =>
      settingsService.saveCDPConfig({
        cdpDeviceId: s.cdpDeviceId,
        cdpPort: s.cdpPort,
        cdpAddress: s.cdpAddress,
        cdpBaudRate: s.cdpBaudRate,
        cdpAutoConnect: s.cdpAutoConnect
      })
  },
  {
    prefix: 'env',
    label: '温湿度计配置',
    save: (s) =>
      settingsService.saveEnvSensorConfig({
        envDeviceId: s.envDeviceId,
        envPort: s.envPort,
        envSlaveId: s.envSlaveId,
        envBaudRate: s.envBaudRate,
        envAutoConnect: s.envAutoConnect
      })
  },
  {
    prefix: 'p1604',
    label: '压力扫描阀配置',
    save: (s) =>
      settingsService.saveP1604Config({
        p1604DeviceId: s.p1604DeviceId,
        p1604Host: s.p1604Host,
        p1604Port: s.p1604Port,
        p1604SamplePeriodMs: s.p1604SamplePeriodMs,
        p1604Unit: s.p1604Unit,
        p1604AutoConnect: s.p1604AutoConnect
      })
  }
]

export const useSettingsStore = create<SettingsState>()(
  persist(
    (set, get) => ({
      ...DEFAULTS,
      update: (patch) => {
        set((s) => ({ ...s, ...patch }))
        const changedKeys = Object.keys(patch)
        const state = get()
        // 若 patch 包含某设备分组的字段，异步同步完整配置到磁盘文件，
        // 供后端 App.Startup 下次启动时读取并按 autoConnect 注册真实/mock 驱动。
        for (const sync of DISK_SYNCS) {
          if (!changedKeys.some((k) => k.startsWith(sync.prefix))) continue
          void sync.save(state).catch((err) => {
            // 同步失败不回滚 store 状态（前端 UI 立即生效，磁盘文件下次再同步），
            // 但必须弹 message.error 让用户感知，避免配置静默丢失。
            console.error(`[settingsStore] ${sync.label}同步到磁盘失败`, err)
            void message.error(
              `${sync.label}保存到磁盘失败：${err instanceof Error ? err.message : String(err)}`
            )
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
        envAutoConnect: s.envAutoConnect,
        // 压力扫描阀（DAQ-P-1604）配置
        p1604DeviceId: s.p1604DeviceId,
        p1604Host: s.p1604Host,
        p1604Port: s.p1604Port,
        p1604SamplePeriodMs: s.p1604SamplePeriodMs,
        p1604Unit: s.p1604Unit,
        p1604AutoConnect: s.p1604AutoConnect
      }),
      // 版本号升至 5：新增压力扫描阀配置字段，zustand persist 会自动合并旧数据
      version: 5
    }
  )
)
