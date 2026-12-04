import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  emergencyStop,
  jog,
  moveTo,
  resetEmergencyStop,
  setControlMode,
  setPidGains,
  startTask,
  stopTask,
  type StartTaskRequest
} from './testService'

const SVC_TASK = 'w497/desktop-wails/adapters/inbound/wails.TestService'
const SVC_DEVICE = 'w497/desktop-wails/adapters/inbound/wails.DeviceService'

// W497 现已统一依赖官方 @wailsio/runtime 包（参考成熟项目 daq-p1604），
// runtimeCall 直接委托 Call.ByName，不再手搓 window.wails 探测。
// 因此此处直接 mock @wailsio/runtime 模块本身。
const byName = vi.hoisted(() => vi.fn())

vi.mock('@wailsio/runtime', () => ({
  Call: {
    ByName: byName
  }
}))

describe('testService', () => {
  beforeEach(() => {
    byName.mockReset()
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
    expect(byName).toHaveBeenCalledWith(`${SVC_TASK}.StartTask`, req)
  })

  it('通过 Wails 运行时停止测试任务', async () => {
    byName.mockResolvedValueOnce(undefined)

    await stopTask()

    expect(byName).toHaveBeenCalledWith(`${SVC_TASK}.StopTask`)
  })

  it('setPidGains 透传 kp/ki/kd 对象到后端', async () => {
    byName.mockResolvedValueOnce(undefined)
    await setPidGains({ kp: 0.6, ki: 0.4, kd: 0.05 })
    expect(byName).toHaveBeenCalledWith(`${SVC_TASK}.SetPidGains`, {
      kp: 0.6,
      ki: 0.4,
      kd: 0.05
    })
  })

  it('setControlMode(auto) 时不下发 manualOutput', async () => {
    byName.mockResolvedValueOnce(undefined)
    await setControlMode('auto')
    expect(byName).toHaveBeenCalledWith(`${SVC_TASK}.SetControlMode`, {
      mode: 'auto',
      manualOutput: undefined
    })
  })

  it('setControlMode(manual) 携带 manualOutput', async () => {
    byName.mockResolvedValueOnce(undefined)
    await setControlMode('manual', 25)
    expect(byName).toHaveBeenCalledWith(`${SVC_TASK}.SetControlMode`, {
      mode: 'manual',
      manualOutput: 25
    })
  })

  it('jog 透传 axisId 与 deltaDeg', async () => {
    byName.mockResolvedValueOnce(undefined)
    await jog({ axisId: 'motion-1.axis0', deltaDeg: -1 })
    expect(byName).toHaveBeenCalledWith(`${SVC_DEVICE}.Jog`, {
      axisId: 'motion-1.axis0',
      deltaDeg: -1
    })
  })

  it('moveTo 以对象形式传 axisId/angleDeg', async () => {
    byName.mockResolvedValueOnce(undefined)
    await moveTo('motion-1.axis0', 45)
    expect(byName).toHaveBeenCalledWith(`${SVC_DEVICE}.MoveTo`, {
      axisId: 'motion-1.axis0',
      angleDeg: 45
    })
  })

  it('emergencyStop 不带参数', async () => {
    byName.mockResolvedValueOnce(undefined)
    await emergencyStop()
    expect(byName).toHaveBeenCalledWith(`${SVC_DEVICE}.EmergencyStop`)
  })

  it('resetEmergencyStop 不带参数', async () => {
    byName.mockResolvedValueOnce(undefined)
    await resetEmergencyStop()
    expect(byName).toHaveBeenCalledWith(`${SVC_DEVICE}.ResetEmergencyStop`)
  })
})
