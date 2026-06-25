import { describe, expect, it } from 'vitest'
import { useTaskStore } from './taskStore'

describe('taskStore', () => {
  it('收到任务进度后更新运行状态', () => {
    useTaskStore.getState().reset()

    useTaskStore.getState().updateProgress({
      taskId: 'task-1',
      status: 'running',
      stage: 'sampling',
      currentIndex: 1,
      total: 5,
      percent: 20,
      message: '正在采样',
      currentAngle: 15,
      targetVelocity: 5
    })

    expect(useTaskStore.getState().running).toBe(true)
    expect(useTaskStore.getState().progress?.stage).toBe('sampling')
    expect(useTaskStore.getState().progress?.percent).toBe(20)
  })
})
