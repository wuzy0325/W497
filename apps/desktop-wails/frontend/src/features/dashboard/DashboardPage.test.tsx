import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { DashboardPage } from './DashboardPage'

vi.mock('@/services/testService', () => ({
  startTask: vi.fn(async () => ({ taskId: 'task-1', code: 'T001' })),
  stopTask: vi.fn(async () => undefined)
}))

describe('DashboardPage', () => {
  it('提供 Mock 测试启动入口', async () => {
    render(<DashboardPage />)

    fireEvent.click(screen.getByRole('button', { name: '启动 Mock 测试' }))

    await waitFor(() => {
      expect(screen.getByText(/已启动任务/)).toBeInTheDocument()
    })
  })
})
