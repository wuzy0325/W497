import { beforeEach, describe, expect, it } from 'vitest'
import { routeWSEnvelope } from './ws'
import { useMetricStore } from '@/stores/metricStore'
import { useTaskStore } from '@/stores/taskStore'

describe('routeWSEnvelope', () => {
  beforeEach(() => {
    useMetricStore.getState().reset()
    useTaskStore.getState().reset()
  })

  it('把 metric.update 的 v_calc 与 v_target 写入指标 store', () => {
    routeWSEnvelope({
      type: 'metric.update',
      data: {
        fields: {
          v_calc: 11.2,
          v_target: 12.5,
          delta_p: 8.1
        }
      }
    })

    const state = useMetricStore.getState()
    expect(state.vCalc).toBe(11.2)
    expect(state.vTarget).toBe(12.5)
    expect(state.deltaP).toBe(8.1)
  })

  it('把 task.progress 写入任务 store', () => {
    routeWSEnvelope({
      type: 'task.progress',
      data: {
        taskId: 'TASK-1',
        status: 'running',
        stage: 'waiting_stable',
        currentIndex: 2,
        total: 5,
        percent: 40,
        message: '等待稳态',
        currentAngle: 30,
        targetVelocity: 12
      }
    })

    const progress = useTaskStore.getState().progress
    expect(progress?.taskId).toBe('TASK-1')
    expect(progress?.stage).toBe('waiting_stable')
    expect(progress?.percent).toBe(40)
  })
})
