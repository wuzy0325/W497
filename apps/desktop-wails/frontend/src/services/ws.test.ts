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

    const snap = useMetricStore.getState().snapshot
    expect(snap.vCalc).toBe(11.2)
    expect(snap.vTarget).toBe(12.5)
    expect(snap.deltaP).toBe(8.1)
  })

  it('大气压只认压力扫描阀 CH1 的 env_pressure，忽略通用 pressure 字段', () => {
    routeWSEnvelope({
      type: 'metric.update',
      data: { fields: { env_pressure: 101325 } }
    })
    expect(useMetricStore.getState().snapshot.pressure).toBe(101325)

    // 温湿度计 / CDP 推送的通用 pressure 不得覆盖主仪表盘大气压
    routeWSEnvelope({
      type: 'metric.update',
      data: { fields: { pressure: 5000 } }
    })
    expect(useMetricStore.getState().snapshot.pressure).toBe(101325)
  })

  it('压力扫描阀离线或异常时清除主仪表盘大气压，避免残留旧值', () => {
    routeWSEnvelope({
      type: 'metric.update',
      data: { fields: { env_pressure: 101325 } }
    })
    expect(useMetricStore.getState().snapshot.pressure).toBe(101325)

    routeWSEnvelope({
      type: 'device.status',
      data: { id: 'p1604-1', type: 'pressure_scanner', status: 'disconnected' }
    })
    expect(useMetricStore.getState().snapshot.pressure).toBeUndefined()
  })

  it('pid.debug 把误差与 P/I/D 写入 snapshot（FR-PID-06）', () => {
    routeWSEnvelope({
      type: 'pid.debug',
      data: { e: 0.3, p: 0.18, i: 0.05, d: -0.01, u: 22.5 }
    })

    const snap = useMetricStore.getState().snapshot
    expect(snap.pidError).toBe(0.3)
    expect(snap.pidP).toBe(0.18)
    expect(snap.pidI).toBe(0.05)
    expect(snap.pidD).toBe(-0.01)
    expect(snap.pidU).toBe(22.5)
  })

  it('estop.status 触发急停 store 状态切换（FR-EXC-01/02）', () => {
    routeWSEnvelope({ type: 'estop.status', data: { active: true } })
    expect(useTaskStore.getState().estopActive).toBe(true)
    routeWSEnvelope({ type: 'estop.status', data: { active: false } })
    expect(useTaskStore.getState().estopActive).toBe(false)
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
