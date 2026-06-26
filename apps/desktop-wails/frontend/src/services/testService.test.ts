import { beforeEach, describe, expect, it, vi } from 'vitest'
import { startTask, stopTask, type StartTaskRequest } from './testService'

describe('testService', () => {
  const byName = vi.fn()

  beforeEach(() => {
    byName.mockReset()
    Object.defineProperty(window, 'wails', {
      configurable: true,
      value: {
        Call: {
          ByName: byName
        }
      }
    })
  })

  it('通过 Wails 运行时启动测试任务', async () => {
    const req: StartTaskRequest = {
      name: '自动测试',
      operator: 'OP',
      dutSn: 'DUT-1',
      targetVelocity: 12,
      points: [0, 15, 30]
    }
    byName.mockResolvedValueOnce({ taskId: 'TASK-1', code: 'TASK-1' })

    const resp = await startTask(req)

    expect(resp.taskId).toBe('TASK-1')
    expect(byName).toHaveBeenCalledWith('w497/desktop-wails/adapters/inbound/wails.TestService.StartTask', req)
  })

  it('通过 Wails 运行时停止测试任务', async () => {
    byName.mockResolvedValueOnce(undefined)

    await stopTask()

    expect(byName).toHaveBeenCalledWith('w497/desktop-wails/adapters/inbound/wails.TestService.StopTask')
  })
})
