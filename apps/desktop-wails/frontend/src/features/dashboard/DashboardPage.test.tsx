import { describe, expect, it, vi, beforeEach } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { DashboardPage } from './DashboardPage'
import { useTaskStore } from '@/stores/taskStore'
import { useMetricStore } from '@/stores/metricStore'

// Mock 所有 service 函数（jog/setControlMode/setPidGains 在 PID/jog/手动按钮触发时被调用）
vi.mock('@/services/testService', () => ({
  startTask: vi.fn().mockResolvedValue({ taskId: 'TASK-1', code: 'TASK-1' }),
  stopTask: vi.fn().mockResolvedValue(undefined),
  setPidGains: vi.fn().mockResolvedValue(undefined),
  setControlMode: vi.fn().mockResolvedValue(undefined),
  jog: vi.fn().mockResolvedValue(undefined),
  moveTo: vi.fn().mockResolvedValue(undefined),
  emergencyStop: vi.fn().mockResolvedValue(undefined),
  resetEmergencyStop: vi.fn().mockResolvedValue(undefined)
}))

describe('DashboardPage 自动测试控制', () => {
  beforeEach(() => {
    useTaskStore.getState().reset()
    useMetricStore.getState().reset()
  })

  it('展示任务启动表单和实时进度', () => {
    useTaskStore.getState().updateProgress({
      taskId: 'TASK-1',
      status: 'running',
      stage: 'sampling',
      currentIndex: 1,
      total: 3,
      percent: 33,
      message: '正在采样',
      currentAngle: 15,
      targetVelocity: 12
    })

    render(<DashboardPage />)

    expect(screen.getByLabelText('操作员')).toBeInTheDocument()
    expect(screen.getByLabelText('DUT SN')).toBeInTheDocument()
    expect(screen.getByText('正在采样')).toBeInTheDocument()
    expect(screen.getByText('sampling')).toBeInTheDocument()
  })

  it('点击开始测试时调用测试服务', async () => {
    const { startTask } = await import('@/services/testService')
    render(<DashboardPage />)

    fireEvent.change(screen.getByLabelText('操作员'), { target: { value: 'OP-1' } })
    fireEvent.change(screen.getByLabelText('DUT SN'), { target: { value: 'DUT-001' } })
    fireEvent.click(screen.getByRole('button', { name: '开始测试' }))

    await waitFor(() => {
      expect(startTask).toHaveBeenCalledWith(expect.objectContaining({
        operator: 'OP-1',
        dutSn: 'DUT-001',
        targetVelocity: 12,
        points: [0, 15, 30, 45, 60]
      }))
    })
  })

  it('大气压显示为 kPa（PRD §2.2 单位规范）', () => {
    // 后端推送 Pa 单位；前端应换算为 kPa 展示
    useMetricStore.getState().update({ pressure: 101325 })
    render(<DashboardPage />)
    // 101325 Pa → 101.33 kPa
    expect(screen.getByText('kPa')).toBeInTheDocument()
    expect(screen.getByText('101.33')).toBeInTheDocument()
  })

  it('表单拒绝负角度点位', async () => {
    render(<DashboardPage />)
    const input = screen.getByLabelText(/测试点位/)
    fireEvent.change(input, { target: { value: '0,-15,30' } })
    fireEvent.click(screen.getByRole('button', { name: '开始测试' }))
    await waitFor(() => {
      expect(screen.getByText(/不允许负角度/)).toBeInTheDocument()
    })
  })
})
