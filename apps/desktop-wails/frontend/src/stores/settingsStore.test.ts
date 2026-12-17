// settingsStore 单元测试（SubTask 20.6 / Task 16.8）
//
// 验证 settingsStore 新增的运动控制全局参数字段、CDP 压力校验仪配置字段、
// 温湿度计配置字段与压力扫描阀（DAQ-P-1604）配置字段：
//   - 运动控制：motionDefaultJogStep / motionDefaultSpeed / motionEstopConfirm
//   - CDP：cdpDeviceId / cdpPort / cdpAddress / cdpBaudRate / cdpAutoConnect
//   - 温湿度计：envDeviceId / envPort / envSlaveId / envBaudRate / envAutoConnect
//   - 压力扫描阀：p1604DeviceId / p1604Host / p1604Port / p1604SamplePeriodMs / p1604Unit / p1604AutoConnect
//
// 覆盖默认值、update/reset 行为，以及 zustand persist 的：
//   - partialize 仅持久化数据字段（不含方法）；
//   - localStorage 写入包含新增字段；
//   - 版本号升级至 5（新增压力扫描阀字段后的迁移标记）。
//
// 测试环境：jsdom + setup.ts 已注入同步 localStorage mock（Map 后端），
// 因此可直接使用 localStorage API，无需额外 mock。
//
// 注：update 方法在 patch 含 cdp* / env* / p1604* 字段时会异步调用 settingsService 的
// saveCDPConfig / saveEnvSensorConfig / saveP1604Config 同步磁盘文件。
// 本测试已 vi.mock 该模块避免 Wails 运行时报错。
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useSettingsStore } from './settingsStore'

// Mock settingsService 的磁盘同步方法为 noop，避免测试环境无 Wails 运行时
vi.mock('../services/settingsService', () => ({
  saveCDPConfig: vi.fn().mockResolvedValue(undefined),
  saveEnvSensorConfig: vi.fn().mockResolvedValue(undefined),
  saveP1604Config: vi.fn().mockResolvedValue(undefined)
}))

// zustand persist 写入 localStorage 的 key（与 settingsStore.ts 保持一致）
const STORAGE_KEY = 'w497-settings'

// 读取并解析 localStorage 中的持久化状态
function readPersisted(): { state: Record<string, unknown>; version: number } {
  const raw = localStorage.getItem(STORAGE_KEY)
  expect(raw).not.toBeNull()
  return JSON.parse(raw!) as { state: Record<string, unknown>; version: number }
}

describe('useSettingsStore - 运动控制全局参数持久化', () => {
  beforeEach(() => {
    // 清空 localStorage 并重置 store 至默认值，保证测试用例间隔离
    localStorage.clear()
    useSettingsStore.getState().reset()
  })

  it('默认值正确：jogStep=1, speed=10, estopConfirm=true', () => {
    const state = useSettingsStore.getState()
    expect(state.motionDefaultJogStep).toBe(1)
    expect(state.motionDefaultSpeed).toBe(10)
    expect(state.motionEstopConfirm).toBe(true)
  })

  it('update 更新 motionDefaultJogStep 字段值', () => {
    useSettingsStore.getState().update({ motionDefaultJogStep: 5 })
    expect(useSettingsStore.getState().motionDefaultJogStep).toBe(5)
    // 其他字段保持默认
    expect(useSettingsStore.getState().motionDefaultSpeed).toBe(10)
  })

  it('update 更新 motionDefaultSpeed 字段值', () => {
    useSettingsStore.getState().update({ motionDefaultSpeed: 25 })
    expect(useSettingsStore.getState().motionDefaultSpeed).toBe(25)
  })

  it('update 切换 motionEstopConfirm 布尔字段', () => {
    expect(useSettingsStore.getState().motionEstopConfirm).toBe(true)
    useSettingsStore.getState().update({ motionEstopConfirm: false })
    expect(useSettingsStore.getState().motionEstopConfirm).toBe(false)
  })

  it('reset 恢复所有运动控制字段为默认值', () => {
    // 先将字段改为非默认值
    useSettingsStore.getState().update({
      motionDefaultJogStep: 9,
      motionDefaultSpeed: 99,
      motionEstopConfirm: false
    })
    // 执行 reset
    useSettingsStore.getState().reset()

    const state = useSettingsStore.getState()
    expect(state.motionDefaultJogStep).toBe(1)
    expect(state.motionDefaultSpeed).toBe(10)
    expect(state.motionEstopConfirm).toBe(true)
  })

  it('partialize 仅持久化数据字段，不持久化 update/reset 方法', () => {
    // 触发一次写入（update 会经 persist 同步写入 localStorage）
    useSettingsStore.getState().update({ motionDefaultJogStep: 3 })
    const parsed = readPersisted()

    // 数据字段被持久化（含新增运动控制字段与既有字段）
    expect(parsed.state.motionDefaultJogStep).toBe(3)
    expect(parsed.state.motionDefaultSpeed).toBe(10)
    expect(parsed.state.motionEstopConfirm).toBe(true)
    expect(parsed.state.stableEps).toBe(0.2)
    expect(parsed.state.pidKp).toBe(0.6)

    // 方法不应出现在持久化结果中
    expect(parsed.state.update).toBeUndefined()
    expect(parsed.state.reset).toBeUndefined()
  })

  it('调用 update 后 localStorage 写入包含新增运动控制字段', () => {
    useSettingsStore.getState().update({
      motionDefaultJogStep: 7,
      motionDefaultSpeed: 42,
      motionEstopConfirm: false
    })

    const parsed = readPersisted()
    expect(parsed.state.motionDefaultJogStep).toBe(7)
    expect(parsed.state.motionDefaultSpeed).toBe(42)
    expect(parsed.state.motionEstopConfirm).toBe(false)
  })

  it('persist 版本号为 5（新增压力扫描阀字段后升级）', () => {
    // 触发写入以获取持久化负载
    useSettingsStore.getState().update({ motionDefaultJogStep: 2 })
    const parsed = readPersisted()
    expect(parsed.version).toBe(5)
  })

  it('CDP 字段默认值正确：cdpDeviceId=cdp-1, cdpPort=COM8, cdpAddress=001, cdpBaudRate=4800, cdpAutoConnect=false', () => {
    const state = useSettingsStore.getState()
    expect(state.cdpDeviceId).toBe('cdp-1')
    expect(state.cdpPort).toBe('COM8')
    expect(state.cdpAddress).toBe('001')
    expect(state.cdpBaudRate).toBe(4800)
    expect(state.cdpAutoConnect).toBe(false)
  })

  it('update 更新 CDP 字段值后 partialize 同步写入 localStorage', () => {
    useSettingsStore.getState().update({
      cdpDeviceId: 'cdp-2',
      cdpPort: 'COM9',
      cdpAddress: '002',
      cdpBaudRate: 9600,
      cdpAutoConnect: true
    })

    const parsed = readPersisted()
    expect(parsed.state.cdpDeviceId).toBe('cdp-2')
    expect(parsed.state.cdpPort).toBe('COM9')
    expect(parsed.state.cdpAddress).toBe('002')
    expect(parsed.state.cdpBaudRate).toBe(9600)
    expect(parsed.state.cdpAutoConnect).toBe(true)
  })

  it('reset 恢复 CDP 字段为默认值', () => {
    useSettingsStore.getState().update({
      cdpDeviceId: 'cdp-2',
      cdpPort: 'COM9',
      cdpAddress: '002',
      cdpBaudRate: 9600,
      cdpAutoConnect: true
    })
    useSettingsStore.getState().reset()

    const state = useSettingsStore.getState()
    expect(state.cdpDeviceId).toBe('cdp-1')
    expect(state.cdpPort).toBe('COM8')
    expect(state.cdpAddress).toBe('001')
    expect(state.cdpBaudRate).toBe(4800)
    expect(state.cdpAutoConnect).toBe(false)
  })

  it('温湿度计字段默认值正确：envDeviceId=env-1, envPort=COM11, envSlaveId=240, envBaudRate=19200, envAutoConnect=false', () => {
    const state = useSettingsStore.getState()
    expect(state.envDeviceId).toBe('env-1')
    expect(state.envPort).toBe('COM11')
    expect(state.envSlaveId).toBe(240)
    expect(state.envBaudRate).toBe(19200)
    expect(state.envAutoConnect).toBe(false)
  })

  it('update 更新温湿度计字段值后 partialize 同步写入 localStorage', () => {
    useSettingsStore.getState().update({
      envDeviceId: 'env-2',
      envPort: 'COM12',
      envSlaveId: 100,
      envBaudRate: 9600,
      envAutoConnect: true
    })

    const parsed = readPersisted()
    expect(parsed.state.envDeviceId).toBe('env-2')
    expect(parsed.state.envPort).toBe('COM12')
    expect(parsed.state.envSlaveId).toBe(100)
    expect(parsed.state.envBaudRate).toBe(9600)
    expect(parsed.state.envAutoConnect).toBe(true)
  })

  it('reset 恢复温湿度计字段为默认值', () => {
    useSettingsStore.getState().update({
      envDeviceId: 'env-2',
      envPort: 'COM12',
      envSlaveId: 100,
      envBaudRate: 9600,
      envAutoConnect: true
    })
    useSettingsStore.getState().reset()

    const state = useSettingsStore.getState()
    expect(state.envDeviceId).toBe('env-1')
    expect(state.envPort).toBe('COM11')
    expect(state.envSlaveId).toBe(240)
    expect(state.envBaudRate).toBe(19200)
    expect(state.envAutoConnect).toBe(false)
  })

  it('压力扫描阀字段默认值正确：p1604DeviceId=p1604-1, host=192.168.3.101, port=9000, period=100, unit=psi, autoConnect=false', () => {
    const state = useSettingsStore.getState()
    expect(state.p1604DeviceId).toBe('p1604-1')
    expect(state.p1604Host).toBe('192.168.3.101')
    expect(state.p1604Port).toBe(9000)
    expect(state.p1604SamplePeriodMs).toBe(100)
    expect(state.p1604Unit).toBe('psi')
    expect(state.p1604AutoConnect).toBe(false)
  })

  it('update 更新压力扫描阀字段值后 partialize 同步写入 localStorage', () => {
    useSettingsStore.getState().update({
      p1604DeviceId: 'p1604-2',
      p1604Host: '192.168.3.102',
      p1604Port: 9100,
      p1604SamplePeriodMs: 20,
      p1604Unit: 'kPa',
      p1604AutoConnect: true
    })

    const parsed = readPersisted()
    expect(parsed.state.p1604DeviceId).toBe('p1604-2')
    expect(parsed.state.p1604Host).toBe('192.168.3.102')
    expect(parsed.state.p1604Port).toBe(9100)
    expect(parsed.state.p1604SamplePeriodMs).toBe(20)
    expect(parsed.state.p1604Unit).toBe('kPa')
    expect(parsed.state.p1604AutoConnect).toBe(true)
  })

  it('reset 恢复压力扫描阀字段为默认值', () => {
    useSettingsStore.getState().update({
      p1604DeviceId: 'p1604-2',
      p1604Host: '192.168.3.102',
      p1604Port: 9100,
      p1604SamplePeriodMs: 20,
      p1604Unit: 'kPa',
      p1604AutoConnect: true
    })
    useSettingsStore.getState().reset()

    const state = useSettingsStore.getState()
    expect(state.p1604DeviceId).toBe('p1604-1')
    expect(state.p1604Host).toBe('192.168.3.101')
    expect(state.p1604Port).toBe(9000)
    expect(state.p1604SamplePeriodMs).toBe(100)
    expect(state.p1604Unit).toBe('psi')
    expect(state.p1604AutoConnect).toBe(false)
  })
})
