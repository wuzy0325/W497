// MotionPage 单元测试（Spec add-b140-motion-driver Task 20 SubTask 20.3）
//
// 覆盖要点：
//   1. 渲染空 profiles 时显示"暂无控制器，点击新建"；
//   2. 渲染多个 profiles 时侧栏显示所有 Profile 名称；
//   3. 点击侧栏 Profile 项切换选中状态（主面板头部显示对应名称）；
//   4. 点击"急停"按钮触发 emergencyStop 调用；
//   5. Escape 键触发 emergencyStop；
//   6. 挂载时调用 refreshProfiles 和 attachStatusListener；
//   7. 主面板头部显示"连接"/"断开"/"停止"/"急停"4 个按钮；
//   8. 选中控制器后仅显示 enabled=true 的轴卡片。
//
// Mock 策略：
//   - 使用真实 motionStore，通过 setState 注入数据 + 覆盖方法为 vi.fn；
//   - 使用真实 settingsStore，通过 setState 关闭 motionEstopConfirm 简化急停测试；
//   - 使用真实 metricStore / themeStore（PidLiveChart 依赖）；
//   - mock recharts 子组件为简单 div，规避 ResponsiveContainer 在 jsdom 中无法测量尺寸；
//   - mock MotionControllerConfigDialog 为空组件，隔离其内部依赖。
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MotionPage } from './MotionPage'
import { useMotionStore } from '@/stores/motionStore'
import type { MotionStoreState } from '@/stores/motionStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { useMetricStore } from '@/stores/metricStore'
import type {
  AxisConfig,
  MotionControllerProfile,
  MotionControllerStatus
} from '@/shared/types/motion'

// ----------------------------------------------------------------------------
// 模块级 Mock
// ----------------------------------------------------------------------------

// mock recharts：所有子组件渲染为简单 div / null，避免 ResponsiveContainer 在 jsdom 中报错
vi.mock('recharts', () => ({
  ResponsiveContainer: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  LineChart: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  Line: () => <div />,
  XAxis: () => null,
  YAxis: () => null,
  CartesianGrid: () => null,
  Tooltip: () => null,
  Legend: () => null
}))

// mock MotionControllerConfigDialog：测试不关心弹窗内部，隔离其 store / 服务依赖
vi.mock('./MotionControllerConfigDialog', () => ({
  MotionControllerConfigDialog: () => null
}))

// ----------------------------------------------------------------------------
// 工厂函数
// ----------------------------------------------------------------------------

/** 构造单个轴配置（旋转轴默认参数，允许部分覆盖）。 */
const makeAxis = (overrides: Partial<AxisConfig> = {}): AxisConfig => ({
  name: 'X',
  enabled: true,
  kind: 'ROTARY',
  inverted: false,
  encoderInverted: false,
  positionSource: 'register',
  ...overrides
})

/** 构造一个完整的 MotionControllerProfile（默认仅 X 启用）。 */
const makeProfile = (
  overrides: Partial<MotionControllerProfile> = {}
): MotionControllerProfile => ({
  id: 'ctrl-1',
  name: '主控制器',
  type: 'B140-MC',
  address: '127.0.0.1',
  port: 23,
  autoConnect: false,
  axes: [
    makeAxis({ name: 'X', enabled: true }),
    makeAxis({ name: 'Y', enabled: false }),
    makeAxis({ name: 'Z', enabled: false }),
    makeAxis({ name: 'U', enabled: false })
  ],
  ...overrides
})

/** 构造已连接控制器状态（用于测试连接状态下的按钮行为）。 */
const makeConnectedStatus = (id = 'ctrl-1'): MotionControllerStatus => ({
  id,
  name: '主控制器',
  type: 'B140-MC',
  connected: true,
  emergencyStopped: false,
  axes: []
})

// ----------------------------------------------------------------------------
// motionStore 方法 Mock
// ----------------------------------------------------------------------------

/** refreshProfiles：挂载时调用，需返回 resolved Promise。 */
const mockRefreshProfiles = vi.fn().mockResolvedValue(undefined)
/** attachStatusListener：挂载时调用，需返回取消订阅函数。 */
const mockAttachStatusListener = vi.fn().mockReturnValue(() => {})
/** connect：autoConnect Profile 挂载时可能调用。 */
const mockConnect = vi.fn().mockResolvedValue(undefined)
const mockDisconnect = vi.fn().mockResolvedValue(undefined)
const mockStop = vi.fn().mockResolvedValue(undefined)
const mockEmergencyStop = vi.fn().mockResolvedValue(undefined)
const mockMoveTo = vi.fn().mockResolvedValue(undefined)
const mockMoveBy = vi.fn().mockResolvedValue(undefined)
const mockDefinePosition = vi.fn().mockResolvedValue(undefined)
/** statusById：默认返回 null（未连接），单测可按需 mockReturnValueOnce 覆盖。 */
const mockStatusById = vi.fn().mockReturnValue(null)

/**
 * 将 motionStore 重置为受控状态：清空数据 + 覆盖所有方法为 vi.fn。
 * 这样可以隔离 motionService / WS 调用，同时保留 store 的响应式订阅能力。
 */
const resetMotionStore = (overrides: Partial<MotionStoreState> = {}): void => {
  useMotionStore.setState({
    profiles: [],
    selectedId: null,
    statuses: {},
    pending: false,
    error: null,
    refreshProfiles: mockRefreshProfiles,
    selectProfile: vi.fn(),
    upsertProfile: vi.fn().mockResolvedValue(undefined),
    deleteProfile: vi.fn().mockResolvedValue(undefined),
    connect: mockConnect,
    disconnect: mockDisconnect,
    moveTo: mockMoveTo,
    moveBy: mockMoveBy,
    jog: vi.fn().mockResolvedValue(undefined),
    home: vi.fn().mockResolvedValue(undefined),
    stop: mockStop,
    emergencyStop: mockEmergencyStop,
    resetEmergencyStop: vi.fn().mockResolvedValue(undefined),
    definePosition: mockDefinePosition,
    attachStatusListener: mockAttachStatusListener,
    statusById: mockStatusById,
    clearError: vi.fn(),
    ...overrides
  })
}

// ----------------------------------------------------------------------------
// 测试套件
// ----------------------------------------------------------------------------

describe('MotionPage', () => {
  beforeEach(() => {
    // 清空 mock 调用记录（保留 mockResolvedValue / mockReturnValue 实现）
    vi.clearAllMocks()

    // 重置 motionStore 到受控状态
    resetMotionStore()

    // 关闭急停二次确认，简化急停按钮点击测试
    useSettingsStore.setState({ motionEstopConfirm: false })

    // 重置 metricStore 快照，避免上一个测试的曲线数据残留
    useMetricStore.getState().reset()
  })

  it('渲染空 profiles 时显示"暂无控制器，点击新建"', () => {
    render(<MotionPage />)

    expect(screen.getByText('暂无控制器，点击新建')).toBeInTheDocument()
  })

  it('渲染多个 profiles 时侧栏显示所有 Profile 名称', async () => {
    resetMotionStore({
      profiles: [
        makeProfile({ id: 'c1', name: '控制器A' }),
        makeProfile({ id: 'c2', name: '控制器B' })
      ]
    })

    render(<MotionPage />)

    // 等待挂载 useEffect 完成（refreshProfiles resolved 后自动选中第一个）
    await waitFor(() => {
      expect(mockRefreshProfiles).toHaveBeenCalled()
    })

    // 侧栏应同时显示两个 Profile 名称
    expect(screen.getByText('控制器B')).toBeInTheDocument()
    // 控制器A 被自动选中，会同时出现在侧栏和主面板头部，使用 getAllByText 兼容
    expect(screen.getAllByText('控制器A').length).toBeGreaterThan(0)
  })

  it('点击侧栏 Profile 项切换选中状态（主面板头部显示对应名称）', async () => {
    resetMotionStore({
      profiles: [
        makeProfile({ id: 'c1', name: '控制器A' }),
        makeProfile({ id: 'c2', name: '控制器B' })
      ]
    })

    render(<MotionPage />)

    // 等待自动选中第一个 Profile（主面板头部 h3 显示"控制器A"）
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // 点击侧栏中的"控制器B"（此时它仅在侧栏出现，唯一匹配）
    fireEvent.click(screen.getByText('控制器B'))

    // 主面板头部应切换为"控制器B"
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器B')
    })
  })

  it('点击"急停"按钮触发 emergencyStop 调用', async () => {
    resetMotionStore({
      profiles: [makeProfile({ id: 'c1', name: '控制器A' })],
      statuses: { c1: makeConnectedStatus('c1') }
    })

    render(<MotionPage />)

    // 等待自动选中（急停按钮在未选中时 disabled）
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // 点击急停按钮（motionEstopConfirm=false，直接调用 emergencyStop）
    // antd 会在两个中文字符之间插入空格（"急 停"），使用正则兼容
    fireEvent.click(screen.getByRole('button', { name: /急\s*停/ }))

    await waitFor(() => {
      expect(mockEmergencyStop).toHaveBeenCalledWith('c1')
    })
  })

  it('Escape 键触发 emergencyStop', async () => {
    resetMotionStore({
      profiles: [makeProfile({ id: 'c1', name: '控制器A' })],
      statuses: { c1: makeConnectedStatus('c1') }
    })

    render(<MotionPage />)

    // 等待自动选中（Escape 处理器需要 selectedId 非空才会触发急停）
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // 模拟按下 Escape 键
    fireEvent.keyDown(window, { key: 'Escape' })

    await waitFor(() => {
      expect(mockEmergencyStop).toHaveBeenCalledWith('c1')
    })
  })

  it('挂载时调用 refreshProfiles 和 attachStatusListener', async () => {
    render(<MotionPage />)

    await waitFor(() => {
      expect(mockRefreshProfiles).toHaveBeenCalledTimes(1)
      expect(mockAttachStatusListener).toHaveBeenCalledTimes(1)
    })
  })

  it('未连接时头部仅显示"连接"切换按钮，"停止"/"急停"禁用', async () => {
    // 使用全部轴 disabled 的 Profile，避免 AxisCard 中的"停止"按钮干扰匹配
    resetMotionStore({
      profiles: [
        makeProfile({
          id: 'c1',
          name: '控制器A',
          axes: [
            makeAxis({ name: 'X', enabled: false }),
            makeAxis({ name: 'Y', enabled: false }),
            makeAxis({ name: 'Z', enabled: false }),
            makeAxis({ name: 'U', enabled: false })
          ]
        })
      ]
    })

    render(<MotionPage />)

    // 等待自动选中后主面板渲染
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // antd 会在两个中文字符之间插入空格（"连 接"等），使用正则兼容
    expect(screen.getByRole('button', { name: /连\s*接/ })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /断\s*开/ })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /停\s*止/ })).toBeDisabled()
    expect(screen.getByRole('button', { name: /急\s*停/ })).toBeDisabled()
  })

  it('已连接时切换按钮显示"断开"，点击触发 disconnect，"停止"/"急停"可用', async () => {
    // 使用全部轴 disabled 的 Profile，避免 AxisCard 中的"停止"按钮干扰匹配
    resetMotionStore({
      profiles: [
        makeProfile({
          id: 'c1',
          name: '控制器A',
          axes: [
            makeAxis({ name: 'X', enabled: false }),
            makeAxis({ name: 'Y', enabled: false }),
            makeAxis({ name: 'Z', enabled: false }),
            makeAxis({ name: 'U', enabled: false })
          ]
        })
      ],
      statuses: { c1: makeConnectedStatus('c1') }
    })

    render(<MotionPage />)

    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    const toggle = screen.getByRole('button', { name: /断\s*开/ })
    expect(toggle).toBeEnabled()
    expect(screen.queryByRole('button', { name: /连\s*接/ })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /停\s*止/ })).toBeEnabled()
    expect(screen.getByRole('button', { name: /急\s*停/ })).toBeEnabled()

    fireEvent.click(toggle)
    await waitFor(() => {
      expect(mockDisconnect).toHaveBeenCalledWith('c1')
    })
  })

  it('未连接时急停按钮与 Escape 键均不响应', async () => {
    resetMotionStore({
      profiles: [makeProfile({ id: 'c1', name: '控制器A' })]
    })

    render(<MotionPage />)

    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    const estop = screen.getByRole('button', { name: /急\s*停/ })
    expect(estop).toBeDisabled()
    fireEvent.click(estop)
    fireEvent.keyDown(window, { key: 'Escape' })
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(mockEmergencyStop).not.toHaveBeenCalled()
  })

  it('选中控制器后仅显示 enabled=true 的轴卡片', async () => {
    resetMotionStore({
      profiles: [
        makeProfile({
          id: 'c1',
          name: '控制器A',
          axes: [
            makeAxis({ name: 'X', enabled: true }),
            makeAxis({ name: 'Y', enabled: true }),
            makeAxis({ name: 'Z', enabled: false }),
            makeAxis({ name: 'U', enabled: false })
          ]
        })
      ]
    })

    render(<MotionPage />)

    // 等待自动选中
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // 仅 X / Y 轴卡片渲染（轴标题形如"轴 X"）
    expect(screen.getByText('轴 X')).toBeInTheDocument()
    expect(screen.getByText('轴 Y')).toBeInTheDocument()
    expect(screen.queryByText('轴 Z')).not.toBeInTheDocument()
    expect(screen.queryByText('轴 U')).not.toBeInTheDocument()
  })

  // ----------------------------------------------------------------------------
  // 失败场景测试（I5/N6）：验证 store.error 被设置后，顶部 Alert 正确渲染错误信息
  // ----------------------------------------------------------------------------

  it('点击急停失败时显示错误提示', async () => {
    // 模拟 store.emergencyStop 失败：设置 store.error 并 resolve（与 withPending 行为一致）
    // 生产代码中 store.emergencyStop 通过 withPending 捕获 service 异常并写入 store.error，
    // 此处直接复现该最终状态，以聚焦验证 MotionPage 顶部 Alert 的错误展示契约。
    mockEmergencyStop.mockImplementationOnce(async () => {
      useMotionStore.setState({ error: '急停失败' })
    })
    resetMotionStore({
      profiles: [makeProfile({ id: 'c1', name: '控制器A' })],
      statuses: { c1: makeConnectedStatus('c1') }
    })

    render(<MotionPage />)

    // 等待自动选中（急停按钮在未选中时 disabled）
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // 点击急停按钮（motionEstopConfirm=false，直接调用 emergencyStop）
    fireEvent.click(screen.getByRole('button', { name: /急\s*停/ }))

    // 等待 store.error 被设置后顶部 Alert 渲染错误信息
    await waitFor(() => {
      expect(screen.getByText('操作错误')).toBeInTheDocument()
      expect(screen.getByText('急停失败')).toBeInTheDocument()
    })
  })

  it('连接控制器失败时显示错误提示', async () => {
    // 模拟 store.connect 失败：设置 store.error 并 resolve（与 withPending 行为一致）
    mockConnect.mockImplementationOnce(async () => {
      useMotionStore.setState({ error: '连接失败' })
    })
    resetMotionStore({
      profiles: [makeProfile({ id: 'c1', name: '控制器A' })]
    })

    render(<MotionPage />)

    // 等待自动选中
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('控制器A')
    })

    // 点击连接按钮
    fireEvent.click(screen.getByRole('button', { name: /连\s*接/ }))

    // 等待 store.error 被设置后顶部 Alert 渲染错误信息
    await waitFor(() => {
      expect(screen.getByText('操作错误')).toBeInTheDocument()
      expect(screen.getByText('连接失败')).toBeInTheDocument()
    })
  })
})
