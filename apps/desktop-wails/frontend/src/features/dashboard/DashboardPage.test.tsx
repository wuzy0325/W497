import { describe, expect, it, vi, beforeEach } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { DashboardPage } from './DashboardPage'
import { useTaskStore } from '@/stores/taskStore'

vi.mock('@/services/testService', () => ({
  startTask: vi.fn().mockResolvedValue({ taskId: 'TASK-1', code: 'TASK-1' }),
  stopTask: vi.fn().mockResolvedValue(undefined)
}))

describe('DashboardPage 自动测试控制', () => {
  beforeEach(() => {
    useTaskStore.getState().reset()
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
        points: [0, 15, 30]
      }))
    })
  })
})
