// p1604Store 单元测试
//
// 覆盖：轮询成功/失败、零点校准成功/失败、切换单位成功/失败、错误清理与 reset。
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useP1604Store } from './p1604Store'
import * as p1604Service from '../services/p1604Service'
import type { P1604Snapshot } from '../shared/types/p1604'

vi.mock('../services/p1604Service', () => ({
  getSnapshot: vi.fn(),
  zeroCalibrate: vi.fn(),
  setUnit: vi.fn(),
  scanDevices: vi.fn()
}))

const mockedService = vi.mocked(p1604Service)

const sampleSnapshot: P1604Snapshot = {
  deviceId: 'p1604-1',
  ts: 1700000000000,
  unit: 'psi',
  values: Array.from({ length: 18 }, (_, i) => i)
}

describe('useP1604Store', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useP1604Store.getState().reset()
  })

  it('pollSnapshot 成功时写入最新快照', async () => {
    mockedService.getSnapshot.mockResolvedValue(sampleSnapshot)
    await useP1604Store.getState().pollSnapshot('p1604-1')
    expect(mockedService.getSnapshot).toHaveBeenCalledWith('p1604-1')
    expect(useP1604Store.getState().snapshot).toEqual(sampleSnapshot)
  })

  it('pollSnapshot 失败时不写入 lastError 且保留旧快照', async () => {
    const debugSpy = vi.spyOn(console, 'debug').mockImplementation(() => {})
    useP1604Store.setState({ snapshot: sampleSnapshot })
    mockedService.getSnapshot.mockRejectedValue(new Error('not ready'))
    await useP1604Store.getState().pollSnapshot('p1604-1')
    expect(useP1604Store.getState().snapshot).toEqual(sampleSnapshot)
    expect(useP1604Store.getState().lastError).toBe('')
    debugSpy.mockRestore()
  })

  it('zeroCalibrate 成功时先清零再刷新快照', async () => {
    mockedService.zeroCalibrate.mockResolvedValue(undefined)
    mockedService.getSnapshot.mockResolvedValue(sampleSnapshot)
    await useP1604Store.getState().zeroCalibrate('p1604-1')
    expect(mockedService.zeroCalibrate).toHaveBeenCalledWith('p1604-1')
    expect(mockedService.getSnapshot).toHaveBeenCalledWith('p1604-1')
    expect(useP1604Store.getState().loading).toBe(false)
    expect(useP1604Store.getState().lastError).toBe('')
    expect(useP1604Store.getState().snapshot).toEqual(sampleSnapshot)
  })

  it('zeroCalibrate 失败时写入 lastError 并结束 loading', async () => {
    mockedService.zeroCalibrate.mockRejectedValue(new Error('设备返回错误 N05'))
    await useP1604Store.getState().zeroCalibrate('p1604-1')
    expect(useP1604Store.getState().loading).toBe(false)
    expect(useP1604Store.getState().lastError).toContain('N05')
  })

  it('setUnit 成功时调用服务并刷新快照', async () => {
    const kPaSnapshot = { ...sampleSnapshot, unit: 'kPa' }
    mockedService.setUnit.mockResolvedValue(undefined)
    mockedService.getSnapshot.mockResolvedValue(kPaSnapshot)
    await useP1604Store.getState().setUnit('p1604-1', 'kPa')
    expect(mockedService.setUnit).toHaveBeenCalledWith('p1604-1', 'kPa')
    expect(useP1604Store.getState().snapshot?.unit).toBe('kPa')
    expect(useP1604Store.getState().lastError).toBe('')
  })

  it('setUnit 失败时写入 lastError', async () => {
    mockedService.setUnit.mockRejectedValue(new Error('不支持的压力单位'))
    await useP1604Store.getState().setUnit('p1604-1', 'bar')
    expect(useP1604Store.getState().lastError).toBe('不支持的压力单位')
    expect(useP1604Store.getState().loading).toBe(false)
  })

  it('clearError 清空错误，reset 恢复初始状态', async () => {
    useP1604Store.setState({ snapshot: sampleSnapshot, lastError: 'boom', loading: true })
    useP1604Store.getState().clearError()
    expect(useP1604Store.getState().lastError).toBe('')
    useP1604Store.getState().reset()
    expect(useP1604Store.getState().snapshot).toBeNull()
    expect(useP1604Store.getState().loading).toBe(false)
    expect(useP1604Store.getState().lastError).toBe('')
  })
})
