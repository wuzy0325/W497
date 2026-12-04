// W497 运动控制器 store 单元测试
//
// 测试策略：
//   - 通过 vi.mock 替换整个 motionService 模块与 ws.subscribeMotionStatus，
//     使 store 与真实 Wails 运行时 / WebSocket 解耦；
//   - 每个用例前重置 store 状态与 mock 调用记录，保证用例间隔离；
//   - attachStatusListener 相关用例使用 vi.useFakeTimers 控制 500ms 轮询节拍。
import { describe, expect, it, beforeEach, vi } from 'vitest'
import type { MotionControllerProfile, MotionControllerStatus } from '@/shared/types/motion'
import * as motionService from '@/services/motionService'
import { subscribeMotionStatus } from '@/services/ws'
import { useMotionStore } from './motionStore'

// Mock motionService 模块：全部方法替换为 vi.fn()，具体返回值在 beforeEach 中设置
vi.mock('@/services/motionService', () => ({
  listProfiles: vi.fn(),
  upsertProfile: vi.fn(),
  deleteProfile: vi.fn(),
  connect: vi.fn(),
  disconnect: vi.fn(),
  moveTo: vi.fn(),
  moveBy: vi.fn(),
  jog: vi.fn(),
  home: vi.fn(),
  stop: vi.fn(),
  emergencyStop: vi.fn(),
  resetEmergencyStop: vi.fn(),
  definePosition: vi.fn(),
  getStatus: vi.fn()
}))

// Mock ws 模块：subscribeMotionStatus 替换为 vi.fn()，返回一个空的 unsubscribe
vi.mock('@/services/ws', () => ({
  subscribeMotionStatus: vi.fn()
}))

// 测试用 Profile 数据（与后端 MotionControllerProfile 字段对齐）
const mockProfile: MotionControllerProfile = {
  id: 'ctrl-1',
  name: '主控制器',
  type: 'B140-MC',
  address: '127.0.0.1',
  port: 23,
  autoConnect: false,
  axes: []
}

// 测试用 Status 数据（与后端 MotionControllerStatus 字段对齐）
const mockStatus: MotionControllerStatus = {
  id: 'ctrl-1',
  name: '主控制器',
  type: 'B140-MC',
  connected: true,
  emergencyStopped: false,
  axes: []
}

describe('useMotionStore', () => {
  beforeEach(() => {
    // 重置所有 mock 调用记录与返回值
    vi.resetAllMocks()
    // 重置 store 状态到初始值，避免用例间状态泄漏
    useMotionStore.setState({
      profiles: [],
      selectedId: null,
      statuses: {},
      pending: false,
      error: null
    })
    // 设置 motionService 各方法的默认返回值
    vi.mocked(motionService.listProfiles).mockResolvedValue([])
    vi.mocked(motionService.upsertProfile).mockResolvedValue(undefined)
    vi.mocked(motionService.deleteProfile).mockResolvedValue(undefined)
    vi.mocked(motionService.connect).mockResolvedValue(undefined)
    vi.mocked(motionService.disconnect).mockResolvedValue(undefined)
    vi.mocked(motionService.moveTo).mockResolvedValue(undefined)
    vi.mocked(motionService.moveBy).mockResolvedValue(undefined)
    vi.mocked(motionService.jog).mockResolvedValue(undefined)
    vi.mocked(motionService.home).mockResolvedValue(undefined)
    vi.mocked(motionService.stop).mockResolvedValue(undefined)
    vi.mocked(motionService.emergencyStop).mockResolvedValue(undefined)
    vi.mocked(motionService.resetEmergencyStop).mockResolvedValue(undefined)
    vi.mocked(motionService.definePosition).mockResolvedValue(undefined)
    vi.mocked(motionService.getStatus).mockResolvedValue([])
    // subscribeMotionStatus 默认返回一个空的 unsubscribe 函数
    vi.mocked(subscribeMotionStatus).mockReturnValue(vi.fn())
  })

  it('refreshProfiles 拉取 Profile 列表后自动选中第一个', async () => {
    vi.mocked(motionService.listProfiles).mockResolvedValueOnce([mockProfile])
    await useMotionStore.getState().refreshProfiles()
    const state = useMotionStore.getState()
    expect(state.profiles).toHaveLength(1)
    expect(state.selectedId).toBe('ctrl-1')
    expect(state.pending).toBe(false)
    expect(state.error).toBe(null)
  })

  it('refreshProfiles 空列表时 selectedId 为 null', async () => {
    vi.mocked(motionService.listProfiles).mockResolvedValueOnce([])
    await useMotionStore.getState().refreshProfiles()
    const state = useMotionStore.getState()
    expect(state.profiles).toHaveLength(0)
    expect(state.selectedId).toBe(null)
  })

  it('refreshProfiles 当 selectedId 仍在新列表中时保持不变', async () => {
    // 预置 selectedId，使其在新列表中仍存在
    useMotionStore.setState({ selectedId: 'ctrl-1' })
    vi.mocked(motionService.listProfiles).mockResolvedValueOnce([mockProfile])
    await useMotionStore.getState().refreshProfiles()
    expect(useMotionStore.getState().selectedId).toBe('ctrl-1')
  })

  it('connect 调用 motionService.connect 后立即调用 getStatus 更新 statuses', async () => {
    vi.mocked(motionService.connect).mockResolvedValueOnce(undefined)
    vi.mocked(motionService.getStatus).mockResolvedValueOnce([mockStatus])
    await useMotionStore.getState().connect('ctrl-1')
    // 验证 connect 透传 id
    expect(motionService.connect).toHaveBeenCalledWith('ctrl-1')
    // 验证 connect 成功后立即调用了一次 getStatus
    expect(motionService.getStatus).toHaveBeenCalledTimes(1)
    // 验证 statuses 字典已写入
    expect(useMotionStore.getState().statuses['ctrl-1']).toEqual(mockStatus)
  })

  it('connect 失败时设置 error 字段', async () => {
    vi.mocked(motionService.connect).mockRejectedValueOnce(new Error('连接失败'))
    await useMotionStore.getState().connect('ctrl-1')
    const state = useMotionStore.getState()
    expect(state.error).toBe('连接失败')
    // finally 块确保 pending 重置
    expect(state.pending).toBe(false)
  })

  it('moveTo 透传 id/axis/position 到 motionService.moveTo', async () => {
    await useMotionStore.getState().moveTo('ctrl-1', 'X', 45)
    expect(motionService.moveTo).toHaveBeenCalledWith('ctrl-1', 'X', 45)
  })

  it('emergencyStop 调用 motionService.emergencyStop', async () => {
    await useMotionStore.getState().emergencyStop('ctrl-1')
    expect(motionService.emergencyStop).toHaveBeenCalledWith('ctrl-1')
  })

  it('upsertProfile 调用 motionService.upsertProfile 后触发 refreshProfiles', async () => {
    vi.mocked(motionService.listProfiles).mockResolvedValueOnce([mockProfile])
    await useMotionStore.getState().upsertProfile(mockProfile)
    // 验证 upsertProfile 透传 profile
    expect(motionService.upsertProfile).toHaveBeenCalledWith(mockProfile)
    // 验证随后触发了一次 listProfiles（refreshProfiles 内部调用）
    expect(motionService.listProfiles).toHaveBeenCalledTimes(1)
    // 验证 profiles 已被刷新
    expect(useMotionStore.getState().profiles).toHaveLength(1)
  })

  it('deleteProfile 调用 motionService.deleteProfile 后触发 refreshProfiles', async () => {
    vi.mocked(motionService.listProfiles).mockResolvedValueOnce([])
    await useMotionStore.getState().deleteProfile('ctrl-1')
    // 验证 deleteProfile 透传 id
    expect(motionService.deleteProfile).toHaveBeenCalledWith('ctrl-1')
    // 验证随后触发了一次 listProfiles（refreshProfiles 内部调用）
    expect(motionService.listProfiles).toHaveBeenCalledTimes(1)
  })

  it('attachStatusListener 启动后通过 fallback 轮询调用 getStatus', async () => {
    vi.useFakeTimers()
    vi.mocked(motionService.getStatus).mockResolvedValue([])
    const unsub = useMotionStore.getState().attachStatusListener()
    // 推进 500ms 触发首次 interval 轮询（tick 内部调用 getStatus）
    await vi.advanceTimersByTimeAsync(500)
    expect(motionService.getStatus).toHaveBeenCalled()
    unsub()
    vi.useRealTimers()
  })

  it('attachStatusListener 收到 WS 推送后写入 statuses 并停止轮询', async () => {
    vi.useFakeTimers()
    // 捕获 WS listener，便于在测试中模拟后端推送
    let wsListener: ((controllers: MotionControllerStatus[]) => void) | null = null
    vi.mocked(subscribeMotionStatus).mockImplementation((listener) => {
      wsListener = listener
      return vi.fn()
    })
    vi.mocked(motionService.getStatus).mockResolvedValue([])

    const unsub = useMotionStore.getState().attachStatusListener()
    expect(wsListener).not.toBeNull()

    // 等待 attach 时立即触发的首次 fallback 拉取完成，再清空调用记录；
    // 后续断言只关注“收到 WS 首帧后是否还会继续轮询”。
    await vi.advanceTimersByTimeAsync(0)
    vi.mocked(motionService.getStatus).mockClear()

    // 模拟 WS 推送一帧控制器状态
    wsListener!([mockStatus])
    // 验证 statuses 字典已写入推送数据
    expect(useMotionStore.getState().statuses['ctrl-1']).toEqual(mockStatus)

    // 推进较长时间，验证 WS 收到首帧后轮询已停止（getStatus 不应被调用）
    await vi.advanceTimersByTimeAsync(2000)
    expect(motionService.getStatus).not.toHaveBeenCalled()

    unsub()
    vi.useRealTimers()
  })

  it('attachStatusListener 返回的 unsubscribe 函数可正常调用', () => {
    vi.useFakeTimers()
    const unsub = useMotionStore.getState().attachStatusListener()
    // unsubscribe 应同时取消 WS 订阅与清理轮询定时器，不抛错
    expect(() => unsub()).not.toThrow()
    vi.useRealTimers()
  })

  it('statusById 返回对应控制器状态，未找到时返回 null', () => {
    useMotionStore.setState({ statuses: { 'ctrl-1': mockStatus } })
    expect(useMotionStore.getState().statusById('ctrl-1')).toEqual(mockStatus)
    expect(useMotionStore.getState().statusById('unknown')).toBe(null)
  })

  it('clearError 清空 error 字段', () => {
    useMotionStore.setState({ error: '发生错误' })
    useMotionStore.getState().clearError()
    expect(useMotionStore.getState().error).toBe(null)
  })

  it('异步操作期间 pending 状态正确切换', async () => {
    // 使用受控 Promise 暂停 connect，以便在 pending 期间断言状态
    let resolveConnect!: () => void
    vi.mocked(motionService.connect).mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveConnect = resolve
      })
    )
    vi.mocked(motionService.getStatus).mockResolvedValue([])

    const promise = useMotionStore.getState().connect('ctrl-1')
    // connect 同步设置 pending=true 后进入 await，此时 pending 应为 true
    expect(useMotionStore.getState().pending).toBe(true)

    resolveConnect()
    await promise
    // finally 块重置 pending=false
    expect(useMotionStore.getState().pending).toBe(false)
  })
})
