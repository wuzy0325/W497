// MotionControllerConfigDialog 单元测试（Spec add-b140-motion-driver Task 20 SubTask 20.4）
//
// 覆盖要点：
//   1. 打开新建模式弹窗：标题显示"新建运动控制器"，表单为空（或默认值）
//   2. 打开编辑模式弹窗：标题显示"编辑运动控制器"，表单预填 profile 字段
//   3. 填写名称后点击保存：调用 upsertProfile，参数包含 name 和生成的 id（新建模式）
//   4. 编辑模式点击保存：调用 upsertProfile，参数包含原 id
//   5. 编辑模式点击删除：弹出 Modal.confirm 二次确认
//   6. 点击取消按钮：调用 onClose
//   7. 新建模式不显示删除按钮
//
// Mock 策略：
//   - 使用真实 motionStore，通过 setState 注入受控方法（upsertProfile / deleteProfile 为 vi.fn）
//   - 不 mock antd，让其正常渲染（Modal / Tabs 在 jsdom 中可工作）
//   - mock crypto.randomUUID 返回固定值便于断言新建模式生成的 id
//   - afterEach 中清理 document.body.innerHTML，移除 antd Portal 残留（Modal / message / Modal.confirm）
//
// 注意：W497 项目运动控制仅使用 B140 一种型号，前端不再暴露型号选择 UI，
// 因此不再测试型号切换联动端口 / SIMULATED-MC 地址禁用等场景。

import { describe, expect, it, beforeEach, afterEach, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { message } from 'antd'
import { MotionControllerConfigDialog } from './MotionControllerConfigDialog'

// mock 掉 antd 全局 message：真实 message 会在 document.body 创建 Portal，
// 测试 afterEach 清空 body 时 antd 的异步卸载会抛 jsdom NotFoundError。
// 这里只替换 message，Modal / Form 等仍使用真实实现。
vi.mock('antd', async (importOriginal) => {
  const actual = await importOriginal<typeof import('antd')>()
  return {
    ...actual,
    message: {
      success: vi.fn(),
      error: vi.fn(),
      warning: vi.fn(),
      info: vi.fn(),
      destroy: vi.fn()
    }
  }
})
import { useMotionStore } from '@/stores/motionStore'
import type { MotionStoreState } from '@/stores/motionStore'
import type { MotionControllerProfile } from '@/shared/types/motion'

// ----------------------------------------------------------------------------
// 测试数据
// ----------------------------------------------------------------------------

/** 编辑模式测试用 Profile（与后端 MotionControllerProfile 字段对齐）。 */
const mockProfile: MotionControllerProfile = {
  id: 'ctrl-existing',
  name: '已存在控制器',
  type: 'B140-MC',
  address: '192.168.1.100',
  port: 23,
  autoConnect: false,
  axes: [
    { name: 'X', enabled: true, kind: 'ROTARY', inverted: false, encoderInverted: false, positionSource: 'register' },
    { name: 'Y', enabled: false, kind: 'ROTARY', inverted: false, encoderInverted: false, positionSource: 'register' },
    { name: 'Z', enabled: false, kind: 'ROTARY', inverted: false, encoderInverted: false, positionSource: 'register' },
    { name: 'U', enabled: false, kind: 'ROTARY', inverted: false, encoderInverted: false, positionSource: 'register' }
  ]
}

/** 新建模式下 crypto.randomUUID 返回的固定 UUID，便于断言。 */
const MOCK_NEW_ID = '00000000-0000-0000-0000-000000000000'

// ----------------------------------------------------------------------------
// motionStore 方法 Mock
// ----------------------------------------------------------------------------

/** upsertProfile：保存按钮触发，需返回 resolved Promise。 */
const mockUpsertProfile = vi.fn().mockResolvedValue(undefined)
/** deleteProfile：删除确认后触发，需返回 resolved Promise。 */
const mockDeleteProfile = vi.fn().mockResolvedValue(undefined)

/**
 * 重置 motionStore 到受控状态：清空数据 + 覆盖关键方法为 vi.fn。
 * 保留 store 的响应式订阅能力，同时隔离 motionService / WS 调用。
 */
const resetMotionStore = (overrides: Partial<MotionStoreState> = {}): void => {
  useMotionStore.setState({
    profiles: [],
    selectedId: null,
    statuses: {},
    pending: false,
    error: null,
    upsertProfile: mockUpsertProfile,
    deleteProfile: mockDeleteProfile,
    ...overrides
  })
}

// ----------------------------------------------------------------------------
// 辅助函数
// ----------------------------------------------------------------------------

/**
 * 通过 Form.Item 的 label 文本查找其关联的 input 元素。
 *
 * antd InputNumber 是复合控件，Form.Item 生成的 htmlFor 可能无法
 * 通过 getByLabelText 直接关联到内部 input，因此通过 DOM 结构遍历查找：
 * label → .ant-form-item → input
 */
const getInputByLabel = (labelText: string): HTMLInputElement => {
  const label = screen.getByText(labelText)
  const formItem = label.closest('.ant-form-item')
  if (!formItem) {
    throw new Error(`未找到标签 "${labelText}" 对应的 Form.Item`)
  }
  const input = formItem.querySelector('input')
  if (!input) {
    throw new Error(`未找到标签 "${labelText}" 对应的 input 元素`)
  }
  return input as HTMLInputElement
}

// ----------------------------------------------------------------------------
// 测试套件
// ----------------------------------------------------------------------------

describe('MotionControllerConfigDialog', () => {
  beforeEach(() => {
    // 恢复上一个用例的 spyOn（如 crypto.randomUUID）
    vi.restoreAllMocks()
    // 清空 mock 调用记录（mockUpsertProfile / mockDeleteProfile 为模块级 vi.fn，不被 restoreAllMocks 影响）
    vi.clearAllMocks()
    // 重置 motionStore 到受控状态
    resetMotionStore()
    // Mock crypto.randomUUID 返回固定值，便于新建模式断言生成的 id
    vi.spyOn(crypto, 'randomUUID').mockReturnValue(MOCK_NEW_ID)
  })

  afterEach(() => {
    vi.restoreAllMocks()
    // 清理 antd Portal 残留（Modal / message / Modal.confirm 渲染到 document.body 的元素）
    // testing-library 的 cleanup 仅移除 render 容器，不会清理 Portal 内容
    document.body.innerHTML = ''
  })

  it('打开新建模式弹窗：标题显示"新建运动控制器"，表单为空（默认值）', async () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={null} onClose={onClose} />)

    // 标题显示"新建运动控制器"
    expect(screen.getByText('新建运动控制器')).toBeInTheDocument()

    // 名称字段为空
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('')
    })

    // 端口默认为 B140-MC 的默认端口 23
    // 注：antd InputNumber 内部 input.value 始终为字符串，故断言字符串
    await waitFor(() => {
      expect(getInputByLabel('端口')).toHaveValue('23')
    })
  })

  it('打开编辑模式弹窗：标题显示"编辑运动控制器"，表单预填 profile 字段', async () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={mockProfile} onClose={onClose} />)

    // 标题显示"编辑运动控制器"
    expect(screen.getByText('编辑运动控制器')).toBeInTheDocument()

    // 名称预填
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('已存在控制器')
    })

    // 地址预填
    await waitFor(() => {
      expect(screen.getByLabelText('地址（IP / 主机名）')).toHaveValue('192.168.1.100')
    })

    // 端口预填（antd InputNumber 内部 input.value 始终为字符串）
    await waitFor(() => {
      expect(getInputByLabel('端口')).toHaveValue('23')
    })
  })

  it('填写名称后点击保存：调用 upsertProfile，参数包含 name 和生成的 id（新建模式）', async () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={null} onClose={onClose} />)

    // 等待表单初始化
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('')
    })

    // 填写名称（必填）
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '新控制器' } })
    // 填写地址（B140-MC 类型下必填）
    fireEvent.change(screen.getByLabelText('地址（IP / 主机名）'), { target: { value: '192.168.1.1' } })

    // 等待表单状态更新
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('新控制器')
    })

    // 点击保存
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }))

    // 验证 upsertProfile 被调用，参数包含 name 和生成的 id
    await waitFor(() => {
      expect(mockUpsertProfile).toHaveBeenCalledWith(
        expect.objectContaining({
          id: MOCK_NEW_ID,
          name: '新控制器'
        })
      )
    })

    // 回归：轴名未注册为 Form.Item，validateFields 曾丢弃 axes[].name，
    // 导致后端收到空轴名、连接时报「b140: 未知的运动轴 ""」
    const saved = mockUpsertProfile.mock.calls[0][0] as MotionControllerProfile
    expect(saved.axes.map((a) => a.name)).toEqual(['X', 'Y', 'Z', 'U'])
  })

  it('编辑模式点击保存：调用 upsertProfile，参数包含原 id', async () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={mockProfile} onClose={onClose} />)

    // 等待表单预填完成
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('已存在控制器')
    })

    // 点击保存
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }))

    // 验证 upsertProfile 被调用，参数包含原 id（非新生成的 uuid）
    await waitFor(() => {
      expect(mockUpsertProfile).toHaveBeenCalledWith(
        expect.objectContaining({
          id: 'ctrl-existing'
        })
      )
    })

    // 回归：编辑保存后轴名仍保持 X/Y/Z/U，不应被 validateFields 丢弃
    const saved = mockUpsertProfile.mock.calls[0][0] as MotionControllerProfile
    expect(saved.axes.map((a) => a.name)).toEqual(['X', 'Y', 'Z', 'U'])
  })

  it('编辑模式点击删除：弹出 Modal.confirm 二次确认', async () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={mockProfile} onClose={onClose} />)

    // 等待弹窗初始化
    await waitFor(() => {
      expect(screen.getByText('编辑运动控制器')).toBeInTheDocument()
    })

    // 点击 footer 中的删除按钮
    fireEvent.click(screen.getByRole('button', { name: /删\s*除/ }))

    // 验证 Modal.confirm 弹出，标题"删除控制器配置"出现在 body 中
    // 注：antd Modal.confirm 渲染到 Portal，且与原 Modal 标题可能使用相同 id，
    // 直接用 getByText 可能匹配多个元素，故通过 .ant-modal-confirm-title 精确定位
    await waitFor(() => {
      const confirmTitle = document.querySelector('.ant-modal-confirm-title')
      expect(confirmTitle).not.toBeNull()
      expect(confirmTitle).toHaveTextContent('删除控制器配置')
    })
  })

  it('点击取消按钮：调用 onClose', () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={null} onClose={onClose} />)

    // 点击取消按钮（footer 中的）
    fireEvent.click(screen.getByRole('button', { name: /取\s*消/ }))

    // 验证 onClose 被调用
    expect(onClose).toHaveBeenCalled()
  })

  it('新建模式不显示删除按钮', () => {
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={null} onClose={onClose} />)

    // 验证不显示删除按钮（仅编辑模式才有）
    expect(screen.queryByRole('button', { name: /删\s*除/ })).not.toBeInTheDocument()
  })

  // ----------------------------------------------------------------------------
  // 失败场景测试（I5/N6）：验证 upsertProfile 失败后 message.error 渲染错误信息
  // ----------------------------------------------------------------------------

  it('upsertProfile 失败时显示错误提示', async () => {
    // 模拟 store.upsertProfile 失败：设置 store.error 并 resolve（与 withPending 行为一致）
    // 生产代码中 store.upsertProfile 通过 withPending 捕获 service 异常并写入 store.error，
    // 此处直接复现该最终状态，以聚焦验证 handleSave 检查 storeError 后调用 message.error 的契约。
    mockUpsertProfile.mockImplementationOnce(async () => {
      useMotionStore.setState({ error: 'upsert 失败' })
    })
    // 监听 antd message.error：直接断言方法调用，规避 Portal 在 jsdom 中渲染时序不稳定的问题
    // mock 掉真实渲染，避免 antd message Portal 在 afterEach 清理 body 时
    // 触发 "The node to be removed is not a child of this node" 的 jsdom 异常
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never)
    const onClose = vi.fn()
    render(<MotionControllerConfigDialog open={true} profile={null} onClose={onClose} />)

    // 等待表单初始化
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('')
    })

    // 填写名称与地址（B140-MC 类型下地址必填）
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '新控制器' } })
    fireEvent.change(screen.getByLabelText('地址（IP / 主机名）'), { target: { value: '192.168.1.1' } })

    // 等待表单状态更新
    await waitFor(() => {
      expect(screen.getByLabelText('名称')).toHaveValue('新控制器')
    })

    // 点击保存
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }))

    // 验证 upsertProfile 被调用（确认 handleSave 执行到 await upsertProfile 步骤）
    await waitFor(() => {
      expect(mockUpsertProfile).toHaveBeenCalledTimes(1)
    })

    // 验证 message.error 被调用，参数为 store.error（与 withPending 写入的 error 一致）
    await waitFor(() => {
      expect(messageErrorSpy).toHaveBeenCalledWith('upsert 失败')
    })

    // 验证 onClose 未被调用（保存失败时不应关闭弹窗）
    expect(onClose).not.toHaveBeenCalled()
  })
})
