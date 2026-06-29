// HistoryPage 单元测试
//
// 覆盖：
//   - 首次挂载调用 listTasks
//   - 行内"导出"按钮调用 exportTask
//   - 行内"详情"按钮调用 getTaskDetail 并展开抽屉
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { HistoryPage } from './HistoryPage'

vi.mock('@/services/reportService', () => ({
  listTasks: vi.fn(),
  getTaskDetail: vi.fn(),
  exportTask: vi.fn()
}))

import {
  listTasks,
  getTaskDetail,
  exportTask
} from '@/services/reportService'

const fakeTask = {
  id: 'task-001',
  code: 'T-001',
  name: 'Mock 测试',
  operator: '张三',
  dutSn: 'DUT-001',
  status: 'completed',
  conclusion: 'pass',
  createdAt: '2026-06-28T09:00:00Z',
  startAt: '2026-06-28T09:00:00Z',
  endAt: '2026-06-28T09:15:00Z',
  pointCount: 2,
  targetVelocity: 5.0
}

const fakeDetail = {
  summary: fakeTask,
  points: [
    {
      pointIndex: 0,
      angleDeg: 0,
      displacementM: 0,
      vCalcAvg: 4.98,
      vDUTAvg: 5.01,
      devAbs: 0.03,
      devRel: 0.006,
      stddev: 0.02,
      sampleCount: 5,
      stableState: 'stable',
      passed: true
    }
  ]
}

describe('HistoryPage', () => {
  beforeEach(() => {
    vi.mocked(listTasks).mockResolvedValue([fakeTask])
    vi.mocked(getTaskDetail).mockResolvedValue(fakeDetail)
    vi.mocked(exportTask).mockResolvedValue({
      outputPath: 'C:/tmp/report.xlsx',
      sizeBytes: 1024
    })
  })

  it('挂载时拉取任务列表并展示任务编号', async () => {
    render(<HistoryPage />)
    await waitFor(() => {
      expect(listTasks).toHaveBeenCalled()
      expect(screen.getByText('T-001')).toBeInTheDocument()
    })
  })

  it('点击"导出 Excel"按钮调用 exportTask', async () => {
    render(<HistoryPage />)
    const exportBtn = await screen.findByRole('button', { name: /导出 Excel/ })
    fireEvent.click(exportBtn)
    await waitFor(() => {
      expect(exportTask).toHaveBeenCalledWith('task-001')
    })
  })

  it('点击"详情"按钮调用 getTaskDetail 并展开抽屉', async () => {
    render(<HistoryPage />)
    // AntD 5 会在两个中文字之间插入空格，使用正则兼容
    const detailBtn = await screen.findByRole('button', { name: /详\s*情/ })
    fireEvent.click(detailBtn)
    await waitFor(() => {
      expect(getTaskDetail).toHaveBeenCalledWith('task-001')
      // 抽屉标题应出现
      expect(screen.getByText(/任务详情：T-001/)).toBeInTheDocument()
    })
  })
})
