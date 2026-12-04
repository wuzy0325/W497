// MotionSummaryPanel 单元测试（Spec add-b140-motion-driver Task 20 SubTask 20.5）
//
// 覆盖要点：
//   1. 无 Profile / 无启用轴时展示 Empty 提示，引导用户前往 /motion 配置；
//   2. 自动选用 selectedProfile 的首个 enabled 轴；
//   3. jog 调用 axisId 形如 `${selectedId}.${axisName.toLowerCase()}`；
//   4. 当前角度从 metricStore.snapshot.angle 读取并经 formatNumber 渲染。
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MotionSummaryPanel } from './MotionSummaryPanel'
import { useMotionStore } from '@/stores/motionStore'
import { useMetricStore } from '@/stores/metricStore'
import type { AxisConfig, MotionControllerProfile } from '@/shared/types/motion'

// Mock testService：MotionSummaryPanel 仅使用 jog，其余导出不需要
vi.mock('@/services/testService', () => ({
  jog: vi.fn().mockResolvedValue(undefined)
}))

/** 构造单个轴配置（旋转轴默认参数，允许部分覆盖） */
const makeAxis = (overrides: Partial<AxisConfig> = {}): AxisConfig => ({
  name: 'X',
  enabled: true,
  kind: 'ROTARY',
  inverted: false,
  encoderInverted: false,
  positionSource: 'register',
  ...overrides
})

/** 构造一个完整的 MotionControllerProfile（默认 X 启用，Y/Z/U 禁用） */
const makeProfile = (overrides: Partial<MotionControllerProfile> = {}): MotionControllerProfile => ({
  id: 'ctrl-1',
  name: '主控制器',
  type: 'B140-MC',
  address: '127.0.0.1',
  port: 23,
  autoConnect: false,
  axes: [
    makeAxis({ name: 'X', enabled: true }),
    makeAxis({ name: 'Y', enabled: false }),
    makeAxis({ name: 'Z', enabled: false }),
    makeAxis({ name: 'U', enabled: false })
  ],
  ...overrides
})

describe('MotionSummaryPanel', () => {
  beforeEach(() => {
    // 重置 motionStore 到初始空状态（保留 store 方法）
    useMotionStore.setState({
      profiles: [],
      selectedId: null,
      statuses: {},
      pending: false,
      error: null
    })
    // 重置 metricStore 快照与趋势
    useMetricStore.getState().reset()
    // 清空 mock 调用记录（保留 mockResolvedValue 实现）
    vi.clearAllMocks()
  })

  it('无 Profile 时显示 Empty 提示', () => {
    // motionStore 默认 profiles=[] / selectedId=null
    render(<MotionSummaryPanel />)

    expect(
      screen.getByText('请先在 /motion 页面配置控制器并启用至少一根轴')
    ).toBeInTheDocument()
  })

  it('有 Profile 但所有轴都 disabled 时显示 Empty 提示', () => {
    useMotionStore.setState({
      profiles: [
        makeProfile({
          axes: [
            makeAxis({ name: 'X', enabled: false }),
            makeAxis({ name: 'Y', enabled: false }),
            makeAxis({ name: 'Z', enabled: false }),
            makeAxis({ name: 'U', enabled: false })
          ]
        })
      ],
      selectedId: 'ctrl-1'
    })

    render(<MotionSummaryPanel />)

    expect(
      screen.getByText('请先在 /motion 页面配置控制器并启用至少一根轴')
    ).toBeInTheDocument()
  })

  it('首个启用轴为 X 时渲染 4 个 jog 按钮', () => {
    useMotionStore.setState({
      profiles: [makeProfile()],
      selectedId: 'ctrl-1'
    })

    render(<MotionSummaryPanel />)

    // 4 个步进按钮：−10° / −1° / +1° / +10°（负号为 Unicode U+2212）
    expect(screen.getByRole('button', { name: '−10°' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '−1°' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '+1°' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '+10°' })).toBeInTheDocument()
  })

  it('点击 +10° 按钮调用 jog，axisId 为 ${selectedId}.x（小写）', async () => {
    useMotionStore.setState({
      profiles: [makeProfile()],
      selectedId: 'ctrl-1'
    })
    const { jog } = await import('@/services/testService')

    render(<MotionSummaryPanel />)
    fireEvent.click(screen.getByRole('button', { name: '+10°' }))

    await waitFor(() => {
      expect(jog).toHaveBeenCalledWith({
        axisId: 'ctrl-1.x',
        deltaDeg: 10
      })
    })
  })

  it('点击 −1° 按钮调用 jog，axisId 为 ${selectedId}.x，deltaDeg 为 -1', async () => {
    useMotionStore.setState({
      profiles: [makeProfile()],
      selectedId: 'ctrl-1'
    })
    const { jog } = await import('@/services/testService')

    render(<MotionSummaryPanel />)
    fireEvent.click(screen.getByRole('button', { name: '−1°' }))

    await waitFor(() => {
      expect(jog).toHaveBeenCalledWith({
        axisId: 'ctrl-1.x',
        deltaDeg: -1
      })
    })
  })

  it('首个启用轴为 U（X/Y/Z 都 disabled）时，axisId 应使用 .u 后缀', async () => {
    useMotionStore.setState({
      profiles: [
        makeProfile({
          axes: [
            makeAxis({ name: 'X', enabled: false }),
            makeAxis({ name: 'Y', enabled: false }),
            makeAxis({ name: 'Z', enabled: false }),
            makeAxis({ name: 'U', enabled: true })
          ]
        })
      ],
      selectedId: 'ctrl-1'
    })
    const { jog } = await import('@/services/testService')

    render(<MotionSummaryPanel />)
    fireEvent.click(screen.getByRole('button', { name: '+1°' }))

    await waitFor(() => {
      expect(jog).toHaveBeenCalledWith({
        axisId: 'ctrl-1.u',
        deltaDeg: 1
      })
    })
  })

  it('当前角度从 metricStore 读取并显示', () => {
    useMotionStore.setState({
      profiles: [makeProfile()],
      selectedId: 'ctrl-1'
    })
    // metricStore.update 增量写入 snapshot.angle
    useMetricStore.getState().update({ angle: 123.456 })

    render(<MotionSummaryPanel />)

    // formatNumber 使用 toFixed(2) → "123.46"
    // 外层 span 的直接文本节点为 "123.46"，"°" 在嵌套 span 中不影响匹配
    expect(screen.getByText('123.46')).toBeInTheDocument()
  })

  // ----------------------------------------------------------------------------
  // 失败场景测试（I5/N6）：验证 jog 失败后 message.error 渲染错误信息
  // ----------------------------------------------------------------------------

  it('jog 失败时显示错误提示', async () => {
    useMotionStore.setState({
      profiles: [makeProfile()],
      selectedId: 'ctrl-1'
    })
    const { jog } = await import('@/services/testService')
    // 让 jog 返回 rejected promise，模拟点动失败
    // MotionSummaryPanel.handleJog 在 catch 中调用 message.error(err.message)
    vi.mocked(jog).mockRejectedValueOnce(new Error('jog 失败'))

    render(<MotionSummaryPanel />)
    fireEvent.click(screen.getByRole('button', { name: '+10°' }))

    // 验证 message.error 渲染了错误信息（antd message 通过 Portal 挂载到 document.body）
    await waitFor(() => {
      const msg = document.querySelector('.ant-message-error')
      expect(msg).not.toBeNull()
      expect(msg).toHaveTextContent('jog 失败')
    })
  })
})
