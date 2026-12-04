// W497 温湿度计连接配置折叠区子组件
//
// 职责：
//   - 直接在温湿度计页内修改 env* 参数（串口/从站/波特率/自动连接），保存后写
//     settingsStore + 同步磁盘文件；
//   - 提供"立即连接/断开"按钮，调用后端 ConnectionService 运行时切换真实/mock 驱动，
//     让用户修改串口/从站/波特率后无需重启应用即可生效。
//
// 按钮状态化设计（解决"看不出当前连接情况"痛点）：
//   - 订阅 deviceStore 中该 deviceId 的实时 status，按钮文案/样式随 status 变化：
//     online → "已连接" + 禁用连接按钮 + 启用断开按钮
//     connecting/reconnecting → "设备连接中..." + loading
//     error → "连接失败，点击重试" + danger 红色
//     disconnected → "立即连接" + ghost
//   - 连接后不立即弹 success，等待 1.5s 让 device.status 事件到达后再根据实际 status
//     给反馈——避免"Register 成功但握手失败"时误导用户以为已连接。

import { Button, Collapse, Form, Input, InputNumber, Select, Space, Switch, Tag, Tooltip, message } from 'antd'
import { useMemo, useState } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { useDeviceStore, type DeviceStatus } from '@/stores/deviceStore'
import {
  ENV_BAUD_RATES,
  ENV_DEFAULT_DEVICE_ID,
  ENV_SLAVE_ID_MAX,
  ENV_SLAVE_ID_MIN
} from '@/shared/types/envSensor'
import * as connectionService from '@/services/connectionService'
import { isWailsReady } from '@/shared/wailsRuntime'
import type { ConnFormValues } from './types'

/** 等待 device.status 事件到达后读取最新 status 的窗口期。
 *  后端 manager 的 watch goroutine 500ms 轮询设备 status，1.5s 内能看到首次握手结果。
 */
const STATUS_STABLE_MS = 1500

export function EnvConnectionConfigCard(): JSX.Element {
  const settings = useSettingsStore()
  const [form] = Form.useForm<ConnFormValues>()
  // 连接/断开进行中标志：用于按钮 loading 状态
  const [connecting, setConnecting] = useState(false)
  const [disconnecting, setDisconnecting] = useState(false)

  // 当前 deviceId（与主组件一致：优先 settings，兜底默认值）
  const deviceId = settings.envDeviceId || ENV_DEFAULT_DEVICE_ID
  // 订阅实时设备状态：按钮文案/样式依据此值变化
  // useDeviceStore 选择器返回的是 string | undefined，每次 status 变化都会触发重渲染
  const deviceStatus = useDeviceStore(
    (s) => s.list.find((d) => d.id === deviceId)?.status
  )

  const handleSave = (values: ConnFormValues): void => {
    // settingsStore.update 检测到 env* 字段会自动调用 settingsService.saveEnvSensorConfig
    // 将配置写入 %APPDATA%/W497/env-sensor-settings.json，供后端 App.Startup 下次启动读取
    settings.update(values)
    void message.success('连接设置已保存，重启应用后生效')
  }

  /** 等待 device.status 事件到达后读取最新 status。
   *  通过 store.getState() 读取避免 stale closure（useEffect 闭包中的 deviceStatus 可能过期）。
   */
  const waitStatusStable = async (): Promise<DeviceStatus | undefined> => {
    await new Promise((resolve) => setTimeout(resolve, STATUS_STABLE_MS))
    return useDeviceStore.getState().list.find((d) => d.id === deviceId)?.status
  }

  /** 立即连接：使用表单当前值调用后端 ConnectionService.EnvSensorConnect。
   *  后端行为：Close 当前 ID 设备 + Register 真实 env_sensor 驱动；失败不回退 mock，保持未连接状态并返回错误。
   *  注意：deviceId 使用 settings.envDeviceId（已注册 ID），不取表单值——
   *  改 deviceId 需重启生效，避免 ID 不一致导致 Dashboard EnvPanel 找不到设备。
   *  使用 validateFields 而非 getFieldsValue：触发 Antd 表单校验，非法输入直接在
   *  字段下显示红框错误，不调用后端，避免无效请求与不直观的后端报错。
   *
   *  反馈策略：后端 Register 成功只代表"串口已打开 + 驱动已注册"，不代表握手成功。
   *  连接后等待 1.5s 让 device.status 事件到达，根据实际 status 给反馈：
   *    - online → 真实驱动已建立通信
   *    - error → 真实驱动握手失败（串口/从站/波特率/硬件问题）
   *    - 其他 → 请求已发送，状态未稳定
   */
  const handleConnect = async (): Promise<void> => {
    if (!isWailsReady()) {
      void message.warning('Wails 运行时未就绪，请在桌面应用中操作')
      return
    }
    // validateFields 返回 Promise<Values>，校验失败时 reject，Antd 自动在字段下显示错误
    let values: ConnFormValues
    try {
      values = await form.validateFields()
    } catch {
      // 校验失败：Antd 已在字段下显示红框错误，无需额外 message
      return
    }
    setConnecting(true)
    try {
      // 后端 Register 成功只代表"驱动已注册"，不代表握手成功；等待 status 稳定后再给反馈
      await connectionService.envSensorConnect(
        deviceId,
        values.envPort,
        values.envSlaveId,
        values.envBaudRate
      )
      // 等待 device.status 事件到达，根据实际 status 给准确反馈
      const finalStatus = await waitStatusStable()
      if (finalStatus === 'online') {
        void message.success(`已连接真实设备（${values.envPort} / 从站 ${values.envSlaveId}）`)
        // 连接成功后同步表单值到 settings，避免用户还需点"保存"
        settings.update(values)
      } else if (finalStatus === 'error') {
        void message.error(
          '设备通信异常：真实驱动已注册但握手失败，请检查串口号/从站地址/波特率/硬件连接'
        )
      } else {
        void message.info('连接请求已发送，设备状态尚未稳定，请观察右上角设备状态指示灯')
      }
    } catch (err) {
      // 后端 Register 失败时保持未连接状态并返回错误，直接展示给用户
      void message.error(`连接失败：${err instanceof Error ? err.message : String(err)}`)
    } finally {
      setConnecting(false)
    }
  }

  /** 立即断开：切换到 mock 驱动，让前端仍有数据源（不真正"断开"设备槽位）。 */
  const handleDisconnect = async (): Promise<void> => {
    if (!isWailsReady()) {
      void message.warning('Wails 运行时未就绪，请在桌面应用中操作')
      return
    }
    setDisconnecting(true)
    try {
      await connectionService.envSensorDisconnect(deviceId)
      // mock 驱动通常会立即 online，等待短暂时间确认状态
      const finalStatus = await waitStatusStable()
      if (finalStatus === 'online') {
        void message.success('已切换到模拟数据模式')
      } else {
        void message.info('已发送切换到模拟模式请求')
      }
    } catch (err) {
      void message.error(`断开失败：${err instanceof Error ? err.message : String(err)}`)
    } finally {
      setDisconnecting(false)
    }
  }

  // 连接按钮 props：根据 connecting + deviceStatus 推导文案/样式/禁用状态
  // connecting=true 优先级最高（用户刚点了连接，等待后端返回 + status 稳定）
  const connButtonProps = useMemo<{ text: string; danger: boolean; disabled: boolean; ghost: boolean }>(() => {
    if (connecting) return { text: '连接中...', danger: false, disabled: true, ghost: false }
    switch (deviceStatus) {
      case 'online':
        return { text: '已连接', danger: false, disabled: true, ghost: false }
      case 'connecting':
      case 'reconnecting':
        return { text: '设备连接中...', danger: false, disabled: true, ghost: false }
      case 'error':
        return { text: '连接失败，点击重试', danger: true, disabled: false, ghost: false }
      case 'disconnected':
      default:
        return { text: '立即连接', danger: false, disabled: false, ghost: true }
    }
  }, [connecting, deviceStatus])

  // 断开按钮 props：connecting/disconnecting 时禁用；其他状态均允许点击
  // - online：切到 mock（正常使用）
  // - error/undefined：连接失败后切 mock 恢复数据源（用户重试无果时的兜底）
  // - disconnected：幂等无副作用
  const disconnButtonDisabled = connecting || disconnecting

  // 状态指示灯：在 Collapse 标题右侧展示当前设备实时状态
  // 与按钮状态化同源（deviceStatus），让用户不展开折叠区也能一眼看到连接情况
  const statusTag = useMemo<{ color: string; text: string }>(() => {
    switch (deviceStatus) {
      case 'online':
        return { color: 'success', text: '已连接' }
      case 'connecting':
        return { color: 'processing', text: '连接中' }
      case 'reconnecting':
        return { color: 'warning', text: '重连中' }
      case 'error':
        return { color: 'error', text: '通信异常' }
      case 'disconnected':
        return { color: 'default', text: '未连接' }
      default:
        return { color: 'default', text: '未知' }
    }
  }, [deviceStatus])

  return (
    <Collapse
      defaultActiveKey={[]}
      items={[
        {
          key: 'conn',
          label: (
            <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
              <span>连接设置（串口号 / Modbus 从站地址 / 波特率 / 自动连接）</span>
              <Tag color={statusTag.color} style={{ margin: 0 }}>
                {statusTag.text}
              </Tag>
            </div>
          ),
          children: (
            <Form<ConnFormValues>
              form={form}
              layout="vertical"
              initialValues={{
                envDeviceId: settings.envDeviceId,
                envPort: settings.envPort,
                envSlaveId: settings.envSlaveId,
                envBaudRate: settings.envBaudRate,
                envAutoConnect: settings.envAutoConnect
              }}
              onFinish={handleSave}
            >
              <div
                style={{
                  display: 'grid',
                  gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))',
                  gap: 12
                }}
              >
                <Form.Item
                  label="设备 ID"
                  name="envDeviceId"
                  rules={[{ required: true, message: '请输入设备 ID' }]}
                  tooltip="与后端注册的设备 ID 一致，本页面与 Dashboard EnvPanel 通过该 ID 关联。修改设备 ID 后需重启应用生效，故此处锁定不可编辑；如需修改请到系统设置页改后重启"
                >
                  <Input placeholder="env-1" disabled />
                </Form.Item>
                <Form.Item
                  label="串口号"
                  name="envPort"
                  rules={[{ required: true, message: '请输入串口号' }]}
                >
                  <Input placeholder="COM11" />
                </Form.Item>
                <Form.Item
                  label="Modbus 从站地址"
                  name="envSlaveId"
                  rules={[
                    { required: true, message: '请输入从站地址' },
                    {
                      type: 'number',
                      min: ENV_SLAVE_ID_MIN,
                      max: ENV_SLAVE_ID_MAX,
                      message: `从站地址范围 ${ENV_SLAVE_ID_MIN}..${ENV_SLAVE_ID_MAX}`
                    }
                  ]}
                  tooltip={`HMP60/HMP110 出厂默认 240，合法范围 ${ENV_SLAVE_ID_MIN}..${ENV_SLAVE_ID_MAX}`}
                >
                  <InputNumber
                    min={ENV_SLAVE_ID_MIN}
                    max={ENV_SLAVE_ID_MAX}
                    precision={0}
                    style={{ width: '100%' }}
                  />
                </Form.Item>
                <Form.Item
                  label="波特率"
                  name="envBaudRate"
                  rules={[{ required: true, message: '请选择波特率' }]}
                >
                  <Select<number>
                    options={ENV_BAUD_RATES.map((b) => ({ value: b, label: `${b} bps` }))}
                  />
                </Form.Item>
                <Form.Item
                  label="启动自动连接"
                  name="envAutoConnect"
                  valuePropName="checked"
                  tooltip="开启后应用启动时会按上述串口/从站/波特率注册真实 env_sensor 驱动（Modbus RTU 19200 8N2）；关闭则注册 mock 驱动（无硬件时联调）"
                >
                  <Switch />
                </Form.Item>
              </div>
              <Space>
                <Button type="primary" htmlType="submit">
                  保存连接设置
                </Button>
                <Tooltip title="使用当前表单中的串口/从站/波特率立即连接真实设备；连接后等待 1.5s 根据设备实际状态反馈结果">
                  <Button
                    type="primary"
                    ghost={connButtonProps.ghost}
                    danger={connButtonProps.danger}
                    loading={connecting || deviceStatus === 'connecting' || deviceStatus === 'reconnecting'}
                    disabled={connButtonProps.disabled}
                    onClick={handleConnect}
                  >
                    {connButtonProps.text}
                  </Button>
                </Tooltip>
                <Tooltip title="切换到模拟数据模式（不真正断开设备槽位，Dashboard EnvPanel 仍有数据源）">
                  <Button
                    danger
                    ghost
                    loading={disconnecting}
                    disabled={disconnButtonDisabled}
                    onClick={handleDisconnect}
                  >
                    断开
                  </Button>
                </Tooltip>
                <Button onClick={() => form.resetFields()}>重置</Button>
              </Space>
            </Form>
          )
        }
      ]}
    />
  )
}
