// motionService 单元测试（SubTask 20.1）
//
// 通过 mock @wailsio/runtime 的 Call.ByName（即 runtimeCall 实际委托的入口），
// 验证 motionService 暴露的 14 个方法是否：
//   1. 调用了正确的后端 Wails 方法名（前缀 + MotionXxx）；
//   2. 以正确的参数序列与顺序透传业务参数；
//   3. 返回值正确回传给调用方。
//
// 说明：W497 现已统一依赖官方 @wailsio/runtime 包（参考成熟项目 daq-p1604 的
// @wailsio/runtime + bridge 模式），runtimeCall 直接委托 Call.ByName，
// 不再手搓 window.wails 探测。因此此处直接 mock @wailsio/runtime 模块本身。
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  AxisName,
  MotionControllerProfile,
  MotionControllerStatus
} from '../shared/types/motion'
import {
  connect,
  definePosition,
  deleteProfile,
  disconnect,
  emergencyStop,
  getStatus,
  home,
  jog,
  listProfiles,
  moveBy,
  moveTo,
  resetEmergencyStop,
  stop,
  upsertProfile
} from './motionService'

// 后端 MotionService 在 Wails 路由中的服务名前缀（与 motionService.ts 保持一致）
const SVC_MOTION = 'w497/desktop-wails/adapters/inbound/wails.MotionService'

// 用 vi.hoisted 确保在 vi.mock 工厂函数执行前就创建好 mock，
// 并在测试中通过同一引用断言方法名与参数透传。
const byName = vi.hoisted(() => vi.fn())

vi.mock('@wailsio/runtime', () => ({
  Call: {
    ByName: byName
  }
}))

describe('motionService', () => {
  beforeEach(() => {
    byName.mockReset()
  })

  // ---- SubTask 12.3: Profile 管理 ----

  it('listProfiles 调用 MotionListProfiles 且无参数，返回 Profile 数组', async () => {
    const profiles: MotionControllerProfile[] = [
      {
        id: 'mc-1',
        name: 'B140',
        type: 'B140-MC',
        address: '192.168.1.10',
        port: 23,
        autoConnect: false,
        axes: []
      }
    ]
    byName.mockResolvedValueOnce(profiles)

    const result = await listProfiles()

    expect(result).toEqual(profiles)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionListProfiles`)
  })

  it('upsertProfile 调用 MotionUpsertProfile 并透传 profile 对象', async () => {
    byName.mockResolvedValueOnce(undefined)
    const profile: MotionControllerProfile = {
      id: 'mc-1',
      name: 'B140',
      type: 'B140-MC',
      address: '192.168.1.10',
      port: 23,
      autoConnect: true,
      axes: []
    }

    await upsertProfile(profile)

    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionUpsertProfile`, profile)
  })

  it('deleteProfile 调用 MotionDeleteProfile 透传 id 字符串', async () => {
    byName.mockResolvedValueOnce(undefined)
    await deleteProfile('mc-1')
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionDeleteProfile`, 'mc-1')
  })

  // ---- SubTask 12.4: 连接管理 ----

  it('connect 调用 MotionConnect 透传 id', async () => {
    byName.mockResolvedValueOnce(undefined)
    await connect('mc-1')
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionConnect`, 'mc-1')
  })

  it('disconnect 调用 MotionDisconnect 透传 id', async () => {
    byName.mockResolvedValueOnce(undefined)
    await disconnect('mc-1')
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionDisconnect`, 'mc-1')
  })

  // ---- SubTask 12.5: 运动控制 ----

  it('moveTo 调用 MotionMoveTo 透传 (id, axis, position) 三个参数', async () => {
    byName.mockResolvedValueOnce(undefined)
    const axis: AxisName = 'X'
    await moveTo('mc-1', axis, 45)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionMoveTo`, 'mc-1', axis, 45)
  })

  it('moveBy 调用 MotionMoveBy 透传 (id, axis, delta) 三个参数', async () => {
    byName.mockResolvedValueOnce(undefined)
    const axis: AxisName = 'Y'
    await moveBy('mc-1', axis, -1.5)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionMoveBy`, 'mc-1', axis, -1.5)
  })

  it('jog 调用 MotionJog 透传 (id, axis, velocity) 三个参数', async () => {
    byName.mockResolvedValueOnce(undefined)
    const axis: AxisName = 'Z'
    await jog('mc-1', axis, 10)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionJog`, 'mc-1', axis, 10)
  })

  // ---- SubTask 12.6: 其他操作（回原点 / 停止 / 急停 / 复位 / 定义位置） ----

  it('home 调用 MotionHome 透传 (id, axis)', async () => {
    byName.mockResolvedValueOnce(undefined)
    const axis: AxisName = 'U'
    await home('mc-1', axis)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionHome`, 'mc-1', axis)
  })

  it('stop 调用 MotionStop 透传 (id, axis)', async () => {
    byName.mockResolvedValueOnce(undefined)
    const axis: AxisName = 'X'
    await stop('mc-1', axis)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionStop`, 'mc-1', axis)
  })

  it('stop 支持空字符串表示停止全部轴（AxisName | "" 分支）', async () => {
    byName.mockResolvedValueOnce(undefined)
    await stop('mc-1', '')
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionStop`, 'mc-1', '')
  })

  it('emergencyStop 调用 MotionEmergencyStop 仅透传 id', async () => {
    byName.mockResolvedValueOnce(undefined)
    await emergencyStop('mc-1')
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionEmergencyStop`, 'mc-1')
  })

  it('resetEmergencyStop 调用 MotionResetEmergencyStop 仅透传 id', async () => {
    byName.mockResolvedValueOnce(undefined)
    await resetEmergencyStop('mc-1')
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionResetEmergencyStop`, 'mc-1')
  })

  it('definePosition 调用 MotionDefinePosition 透传 (id, axis, position)', async () => {
    byName.mockResolvedValueOnce(undefined)
    const axis: AxisName = 'X'
    await definePosition('mc-1', axis, 0)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionDefinePosition`, 'mc-1', axis, 0)
  })

  // ---- SubTask 12.7: 状态查询 ----

  it('getStatus 调用 MotionGetStatus 无参数，返回状态数组', async () => {
    const statuses: MotionControllerStatus[] = [
      {
        id: 'mc-1',
        name: 'B140',
        type: 'B140-MC',
        connected: true,
        emergencyStopped: false,
        axes: []
      }
    ]
    byName.mockResolvedValueOnce(statuses)

    const result = await getStatus()

    expect(result).toEqual(statuses)
    expect(byName).toHaveBeenCalledWith(`${SVC_MOTION}.MotionGetStatus`)
  })
})
