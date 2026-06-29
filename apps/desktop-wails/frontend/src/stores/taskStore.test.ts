import { describe, expect, it, beforeEach } from 'vitest'
import { useTaskStore } from './taskStore'

describe('useTaskStore', () => {
  beforeEach(() => {
    useTaskStore.getState().reset()
  })

  it('保存任务进度并更新时间戳', () => {
    useTaskStore.getState().updateProgress({
      taskId: 'TASK-1',
      status: 'running',
      stage: 'sampling',
      currentIndex: 1,
      total: 3,
      percent: 33.3,
      message: '正在采样',
      currentAngle: 15,
      targetVelocity: 12
    })

    const state = useTaskStore.getState()
    expect(state.progress?.taskId).toBe('TASK-1')
    expect(state.progress?.stage).toBe('sampling')
    expect(state.progress?.percent).toBe(33.3)
    expect(state.updatedAt).toEqual(expect.any(Number))
  })

  it('保存最近事件并限制数量（最多 200 条）', () => {
    for (let i = 0; i < 205; i += 1) {
      useTaskStore.getState().appendEvent({
        taskId: 'TASK-1',
        level: 'info',
        message: `事件 ${i}`,
        time: `2026-06-26T00:00:${i.toString().padStart(3, '0')}Z`
      })
    }

    const events = useTaskStore.getState().events
    expect(events).toHaveLength(200)
    // 保留最近 200 条 → 从索引 5 开始
    expect(events[0].message).toBe('事件 5')
    expect(events[199].message).toBe('事件 204')
  })

  it('维护全局急停状态（FR-EXC-01/02）', () => {
    expect(useTaskStore.getState().estopActive).toBe(false)
    useTaskStore.getState().setEstopActive(true)
    expect(useTaskStore.getState().estopActive).toBe(true)
    useTaskStore.getState().reset()
    expect(useTaskStore.getState().estopActive).toBe(false)
  })
})
