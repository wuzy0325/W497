// W497 运动控制器配置弹窗（spec add-b140-motion-driver Task 15）
//
// 提供运动控制器 Profile 的新建 / 编辑表单，采用单页面分区布局：
//   1. 基本信息区：名称、地址、端口、自动连接（型号固定为 B140-MC，UI 不再暴露选择）；
//   2. 轴配置区：X/Y/Z/U 四张轴配置卡片，2×2 网格展示。
//
// 设计要点：
//   - 使用 antd Form 管理表单状态，与 SettingsPage 风格一致；
//   - 去除 Tab 切换，基本信息与轴配置同屏展示，降低操作成本；
//   - type 字段由 BasicInfoTab 内部隐藏 Form.Item 固定为 'B140-MC'；
//   - 保存时构造 MotionControllerProfile 并调用 motionStore.upsertProfile；
//   - 编辑模式下提供删除按钮（Modal.confirm 二次确认）；
//   - 地址始终必填，端口范围 1-65535；
//   - 每个轴的 maxLimit 不小于 minLimit（自定义校验）；
//   - 弹窗关闭时销毁表单（destroyOnClose），避免上次状态残留；
//   - 表单初始值统一由 useEffect + setFieldsValue 注入（已移除 initialValues），
//     避免 destroyOnClose 重建 Form 时与 setFieldsValue 产生时序冲突（I12 修复）。
//
// 文件结构：
//   - useMotionDialogForm：私有 Hook，封装表单状态与事件处理；
//   - MotionControllerConfigDialog：对外导出的弹窗组件，仅负责渲染。

import { Button, Form, Modal, Space, Typography, message } from 'antd'
import type { FormInstance } from 'antd'
import { useEffect } from 'react'
import { useMotionStore } from '@/stores/motionStore'
import type { MotionControllerProfile } from '@/shared/types/motion'
import { AxesConfigTab } from './dialog/AxesConfigTab'
import { BasicInfoTab } from './dialog/BasicInfoTab'
import { buildInitialValues, generateId, type FormValues } from './dialog/dialogUtils'

/** 弹窗 Props。 */
export interface MotionControllerConfigDialogProps {
  /** 是否打开。 */
  open: boolean
  /** 编辑模式时传入的 Profile；新建模式为 null。 */
  profile?: MotionControllerProfile | null
  /** 关闭回调。 */
  onClose: () => void
}

/** useMotionDialogForm 返回值。 */
interface UseMotionDialogFormResult {
  /** 是否为编辑模式（profile 非空）。 */
  isEdit: boolean
  /** store 是否处理中（用于按钮 loading / disabled）。 */
  pending: boolean
  /** 保存回调：校验后构造 Profile 并调用 store.upsertProfile。 */
  handleSave: () => Promise<void>
  /** 删除回调：Modal.confirm 二次确认后调用 store.deleteProfile。 */
  handleDelete: () => void
}

/**
 * 运动控制器配置弹窗表单处理器 Hook。
 *
 * 职责：
 *   - 弹窗打开时通过 setFieldsValue 重置表单为初始值（profile 或默认值）；
 *   - 保存：校验表单 → 构造 Profile → 调用 store.upsertProfile → 检查错误 → 关闭；
 *   - 删除：Modal.confirm 二次确认 → 调用 store.deleteProfile → 检查错误 → 关闭。
 */
function useMotionDialogForm(
  form: FormInstance<FormValues>,
  profile: MotionControllerProfile | null | undefined,
  open: boolean,
  onClose: () => void
): UseMotionDialogFormResult {
  const isEdit = Boolean(profile)
  const upsertProfile = useMotionStore((s) => s.upsertProfile)
  const deleteProfile = useMotionStore((s) => s.deleteProfile)
  const pending = useMotionStore((s) => s.pending)

  // 弹窗打开时重置表单为初始值（profile 或默认值）
  // 不使用 Form initialValues，避免 destroyOnClose 重建 Form 时与之产生时序冲突（I12）
  useEffect(() => {
    if (open) {
      form.setFieldsValue(buildInitialValues(profile))
    }
  }, [open, profile, form])

  /** 保存：校验表单后构造 Profile 并调用 store.upsertProfile。 */
  const handleSave = async (): Promise<void> => {
    let values: FormValues
    try {
      values = await form.validateFields()
    } catch {
      // 校验失败：antd 在字段下方内联展示错误，无需额外提示
      return
    }
    const nextProfile: MotionControllerProfile = {
      id: profile?.id ?? generateId(),
      name: values.name,
      type: values.type,
      address: values.address,
      port: values.port,
      autoConnect: values.autoConnect,
      axes: values.axes
    }
    await upsertProfile(nextProfile)
    // store 通过 error 字段返回错误（不抛异常），此处显式检查
    const storeError = useMotionStore.getState().error
    if (storeError) {
      void message.error(storeError)
      return
    }
    void message.success(isEdit ? '控制器配置已更新' : '控制器配置已创建')
    onClose()
  }

  /** 删除：Modal.confirm 二次确认后调用 store.deleteProfile。 */
  const handleDelete = (): void => {
    if (!profile) return
    const profileId = profile.id
    const profileName = profile.name
    Modal.confirm({
      title: '删除控制器配置',
      content: `确定要删除控制器「${profileName}」吗？此操作不可恢复。`,
      okText: '删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        await deleteProfile(profileId)
        const storeError = useMotionStore.getState().error
        if (storeError) {
          void message.error(storeError)
          return
        }
        void message.success('控制器配置已删除')
        onClose()
      }
    })
  }

  return { isEdit, pending, handleSave, handleDelete }
}

/**
 * 运动控制器配置弹窗组件。
 *
 * 用于新建或编辑运动控制器 Profile：
 *   - 通过 `open` 控制显隐；
 *   - 通过 `profile` 区分新建（null）/ 编辑（非 null）模式；
 *   - 保存或删除成功后调用 `onClose` 关闭。
 */
export function MotionControllerConfigDialog(props: MotionControllerConfigDialogProps): JSX.Element {
  const { open, profile, onClose } = props
  const [form] = Form.useForm<FormValues>()
  const { isEdit, pending, handleSave, handleDelete } = useMotionDialogForm(
    form,
    profile,
    open,
    onClose
  )

  return (
    <Modal
      title={isEdit ? '编辑运动控制器' : '新建运动控制器'}
      open={open}
      onCancel={onClose}
      width={960}
      destroyOnClose
      footer={
        <Space>
          {isEdit && (
            <Button danger onClick={handleDelete} disabled={pending}>
              删除
            </Button>
          )}
          <Button onClick={onClose}>取消</Button>
          <Button type="primary" loading={pending} onClick={() => void handleSave()}>
            保存
          </Button>
        </Space>
      }
    >
      <Form<FormValues> form={form} layout="vertical">
        {/* 基本信息区 */}
        <div style={{ marginBottom: 16 }}>
          <Typography.Text
            style={{
              fontSize: 11,
              color: '#8c8c8c',
              fontWeight: 700,
              letterSpacing: '0.06em',
              textTransform: 'uppercase'
            }}
          >
            基本信息
          </Typography.Text>
          <div style={{ marginTop: 8 }}>
            <BasicInfoTab />
          </div>
        </div>

        {/* 轴配置区 */}
        <div>
          <Typography.Text
            style={{
              fontSize: 11,
              color: '#8c8c8c',
              fontWeight: 700,
              letterSpacing: '0.06em',
              textTransform: 'uppercase'
            }}
          >
            轴配置
          </Typography.Text>
          <div style={{ marginTop: 8 }}>
            <AxesConfigTab form={form} />
          </div>
        </div>
      </Form>
    </Modal>
  )
}
