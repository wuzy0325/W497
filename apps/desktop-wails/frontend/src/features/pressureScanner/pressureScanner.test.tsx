// 压力扫描阀页面/组件单元测试
//
// 覆盖：工具函数、连接状态推导、设备信息卡片数据来源标签、通道网格/摘要渲染、
// 操作卡片调用（单位切换/零点校准）、页面与连接设置折叠区渲染。
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { P1604Snapshot } from '@/shared/types/p1604'
import { useP1604Store } from '@/stores/p1604Store'
import { useSettingsStore } from '@/stores/settingsStore'
import * as p1604Service from '@/services/p1604Service'
import { PressureScannerPage } from './PressureScannerPage'
import { PressureScannerInfoCard } from './PressureScannerInfoCard'
import { PressureOperationsCard } from './PressureOperationsCard'
import { PressureChannelGrid } from './PressureChannelGrid'
import { PressureSummaryCards } from './PressureSummaryCards'
import {
  channelTitle,
  deriveConnectionUiState,
  formatValue,
  getChannelUnit
} from './pressureUtils'

vi.mock('@/shared/wailsRuntime', () => ({
  isWailsReady: () => false,
  runtimeCall: vi.fn()
}))

vi.mock('@/services/deviceService', () => ({
  fetchDeviceRows: vi.fn().mockResolvedValue([])
}))

vi.mock('@/services/p1604Service', () => ({
  getSnapshot: vi.fn(),
  zeroCalibrate: vi.fn(),
  setUnit: vi.fn(),
  scanDevices: vi.fn()
}))

vi.mock('@/services/settingsService', () => ({
  saveCDPConfig: vi.fn().mockResolvedValue(undefined),
  saveEnvSensorConfig: vi.fn().mockResolvedValue(undefined),
  saveP1604Config: vi.fn().mockResolvedValue(undefined)
}))

const mockedService = vi.mocked(p1604Service)

const snapshot: P1604Snapshot = {
  deviceId: 'p1604-1',
  ts: 1700000000000,
  unit: 'kPa',
  values: [...Array.from({ length: 16 }, () => 1.23456), 101325, 25.67]
}

describe('pressureScanner 工具函数', () => {
  it('formatValue 格式化有限数并在无效值返回占位符', () => {
    expect(formatValue(1.23456, 3)).toBe('1.235')
    expect(formatValue(undefined, 2)).toBe('--')
    expect(formatValue(Number.NaN, 2)).toBe('--')
  })

  it('getChannelUnit 对 CH17/CH18 返回固定单位，其余跟随压力单位', () => {
    expect(getChannelUnit(0, 'kPa')).toBe('kPa')
    expect(getChannelUnit(15, 'MPa')).toBe('MPa')
    expect(getChannelUnit(16, 'kPa')).toBe('Pa')
    expect(getChannelUnit(17, 'kPa')).toBe('°C')
  })

  it('channelTitle 返回正确通道标题', () => {
    expect(channelTitle(0)).toBe('CH1')
    expect(channelTitle(15)).toBe('CH16')
    expect(channelTitle(16)).toBe('CH17 大气压力')
    expect(channelTitle(17)).toBe('CH18 大气温度')
  })
})

describe('deriveConnectionUiState', () => {
  it('mock 在线时允许点击连接真实设备并显示模拟标签', () => {
    const ui = deriveConnectionUiState('online', true, false)
    expect(ui.connButtonProps).toMatchObject({ text: '连接真实设备', disabled: false })
    expect(ui.statusTag).toEqual({ color: 'success', text: '已连接（模拟）' })
  })

  it('真实设备在线时禁用连接按钮并显示已连接', () => {
    const ui = deriveConnectionUiState('online', false, false)
    expect(ui.connButtonProps).toMatchObject({ text: '已连接', disabled: true })
    expect(ui.statusTag).toEqual({ color: 'success', text: '已连接' })
  })

  it('连接中/错误/重连/未连接状态推导正确', () => {
    expect(deriveConnectionUiState('online', false, true).connButtonProps.text).toBe('连接中...')
    expect(deriveConnectionUiState('error', false, false).connButtonProps).toMatchObject({
      text: '连接失败，点击重试',
      danger: true
    })
    expect(deriveConnectionUiState('reconnecting', false, false).statusTag.text).toBe('重连中')
    expect(deriveConnectionUiState('disconnected', false, false).statusTag.text).toBe('未连接')
    expect(deriveConnectionUiState(undefined, false, false).connButtonProps.text).toBe('立即连接')
  })
})

describe('压力扫描阀组件', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useP1604Store.getState().reset()
    useSettingsStore.getState().reset()
  })

  afterEach(() => {
    useP1604Store.getState().reset()
  })

  it('PressureScannerInfoCard 按实际驱动显示数据来源标签', () => {
    const { rerender } = render(
      <PressureScannerInfoCard deviceId="p1604-1" status="online" driver="mock" />
    )
    expect(screen.getByText('模拟数据')).toBeInTheDocument()
    expect(screen.getAllByText(/DAQ-P-1604/).length).toBeGreaterThan(0)

    rerender(<PressureScannerInfoCard deviceId="p1604-1" status="online" driver="p1604" />)
    expect(screen.getByText('真实设备')).toBeInTheDocument()

    rerender(<PressureScannerInfoCard deviceId="p1604-1" status="disconnected" driver={undefined} />)
    expect(screen.getByText('未知来源')).toBeInTheDocument()
  })

  it('PressureChannelGrid 与 PressureSummaryCards 渲染 18 通道快照', () => {
    useP1604Store.setState({ snapshot })
    const { container } = render(
      <>
        <PressureSummaryCards />
        <PressureChannelGrid />
      </>
    )
    expect(screen.getByText('CH17 大气压力')).toBeInTheDocument()
    expect(screen.getByText('CH18 大气温度')).toBeInTheDocument()
    // AntD Statistic 将数字拆分为整数/小数 span，用整体文本断言避免依赖内部 DOM 结构
    const text = container.textContent ?? ''
    expect(text).toContain('101,325')
    expect(text).toContain('25.67')
    expect(text.split('1.235').length - 1).toBe(16)
    expect(text).toContain('kPa')
    expect(screen.getAllByText('CH1').length).toBeGreaterThan(0)
  })

  it('PressureOperationsCard 支持应用单位与零点校准', async () => {
    useP1604Store.setState({ snapshot })
    mockedService.setUnit.mockResolvedValue(undefined)
    mockedService.zeroCalibrate.mockResolvedValue(undefined)
    mockedService.getSnapshot.mockResolvedValue(snapshot)
    render(<PressureOperationsCard deviceId="p1604-1" />)

    fireEvent.click(screen.getByRole('button', { name: '应用单位' }))
    await waitFor(() => {
      expect(mockedService.setUnit).toHaveBeenCalledWith('p1604-1', 'kPa')
    })

    fireEvent.click(screen.getByRole('button', { name: '零点校准（h）' }))
    fireEvent.click(await screen.findByRole('button', { name: '确认校零' }))
    await waitFor(() => {
      expect(mockedService.zeroCalibrate).toHaveBeenCalledWith('p1604-1')
    })
  })

  it('PressureScannerPage 渲染主布局并可展开连接设置', () => {
    render(<PressureScannerPage />)
    expect(screen.getByText('压力扫描阀（DAQ-P-1604）')).toBeInTheDocument()
    expect(screen.getByText('设备操作')).toBeInTheDocument()
    expect(screen.getByText(/压力通道 CH1~CH16/)).toBeInTheDocument()

    fireEvent.click(screen.getByText(/连接设置（设备 IP/))
    expect(screen.getByText('扫描发现设备')).toBeInTheDocument()
    expect(screen.getByText('保存连接设置')).toBeInTheDocument()
  })
})
