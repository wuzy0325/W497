// W497 CDP 连接设置折叠区（位于校验仪页顶部）
//
// 目的：让操作者在"压力校验仪"页面内即可直接修改连接参数，
// 不必再跳转到系统设置页。字段与 settingsStore 的 cdp* 字段严格对齐。
//
// 两种生效方式：
//   1. "保存连接设置"：写入 localStorage + 同步 %APPDATA%/W497/cdp-settings.json，
//      供后端 App.Startup 下次启动读取——需重启应用生效；
//   2. "立即连接 / 切到模拟 / 完全断开"：调用后端 ConnectionService 的
//      CDPConnect / CDPDisconnect / CDPForceDisconnect，运行时 Close + Register
//      切换真实/mock 驱动或彻底离线——无需重启即时生效。
//
// 保存链路：form -> settingsStore.update -> 持久化 localStorage
//           + 异步调用 SaveCDPConfig 写入 %APPDATA%/W497/cdp-settings.json。
// 立即连接链路：form.getFieldsValue -> connectionService.cdpConnect
//           -> 后端 ConnectionService.CDPConnect -> device.Manager.Close + Register。
import { Button, Collapse, Form, Input, Select, Space, Switch, Tag, Tooltip, message } from 'antd'
import { useMemo, useState } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { useDeviceStore, type DeviceStatus } from '@/stores/deviceStore'
import { CDP_BAUD_RATES, CDP_DEFAULT_DEVICE_ID } from '@/shared/types/cdp'
import * as connectionService from '@/services/connectionService'
import { isWailsReady } from '@/shared/wailsRuntime'

interface ConnFormValues {
  cdpDeviceId: string
  cdpPort: string
  cdpAddress: string
  cdpBaudRate: number
  cdpAutoConnect: boolean
}

/** 校验仪页顶部的 CDP 连接设置折叠区。
 *
 *  按钮状态化设计（与 EnvConnectionConfigCard 一致，解决"看不出当前连接情况"痛点）：
 *    - 订阅 deviceStore 中该 deviceId 的实时 status，按钮文案/样式随 status 变化
 *    - online → "已连接" + 禁用连接按钮 + 启用断开按钮
 *    - connecting/reconnecting → "设备连接中..." + loading
 *    - error → "连接失败，点击重试" + danger 红色
 *    - disconnected → "立即连接" + ghost
 *  连接后等待 1.5s 让 device.status 事件到达，根据实际 status 给反馈——
 *  避免"Register 成功但握手失败"时误导用户以为已连接。
 */
export function CDPConnectionConfigCard(): JSX.Element {
  const settings = useSettingsStore()
  const [form] = Form.useForm<ConnFormValues>()
  // 连接/断开进行中标志：用于按钮 loading 状态
  const [connecting, setConnecting] = useState(false)
  const [disconnecting, setDisconnecting] = useState(false)
  const [forceDisconnecting, setForceDisconnecting] = useState(false)

  // 当前 deviceId（与校验仪页一致：优先 settings，兜底默认值）
  const deviceId = settings.cdpDeviceId || CDP_DEFAULT_DEVICE_ID
  // 订阅实时设备状态：按钮文案/样式依据此值变化
  const deviceStatus = useDeviceStore(
    (s) => s.list.find((d) => d.id === deviceId)?.status
  )

  const handleSave = (values: ConnFormValues): void => {
    // settings.update 检测到 cdp* 字段会自动同步到后端 cdp-settings.json
    settings.update(values)
    void message.success('连接设置已保存,重启应用后生效')
  }

  /** 等待 device.status 事件到达后读取最新 status。
   *  后端 manager 的 watch goroutine 500ms 轮询设备 status，1.5s 内能看到首次握手结果。
   *  通过 store.getState() 读取避免 stale closure。
   */
  const waitStatusStable = async (): Promise<DeviceStatus | undefined> => {
    await new Promise((resolve) => setTimeout(resolve, 1500))
    return useDeviceStore.getState().list.find((d) => d.id === deviceId)?.status
  }

  /** 立即连接：使用表单当前值调用后端 ConnectionService.CDPConnect。
   *  后端行为：Close 当前 ID 设备 + Register 真实 cdp 驱动；失败不回退 mock，保持未连接状态并返回错误。
   *  注意：deviceId 使用 settings.cdpDeviceId（已注册 ID），不取表单值——
   *  改 deviceId 需重启生效，避免 ID 不一致导致 CDPService 找不到设备。
   *  使用 validateFields 而非 getFieldsValue：触发 Antd 表单校验（含模块地址
   *  001-254 范围校验），非法输入直接在字段下显示红框错误，不调用后端。
   *
   *  反馈策略：后端 Register 成功只代表"驱动已注册"，不代表握手成功。
   *  连接后等待 1.5s 让 device.status 事件到达，根据实际 status 给反馈。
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
      await connectionService.cdpConnect(
        deviceId,
        values.cdpPort,
        values.cdpAddress,
        values.cdpBaudRate
      )
      // 等待 device.status 事件到达，根据实际 status 给准确反馈
      const finalStatus = await waitStatusStable()
      if (finalStatus === 'online') {
        void message.success(`已连接真实设备（${values.cdpPort} / 地址 ${values.cdpAddress}）`)
        // 连接成功后同步表单值到 settings，避免用户还需点"保存"
        settings.update(values)
      } else if (finalStatus === 'error') {
        void message.error(
          '设备通信异常：真实驱动已注册但握手失败，请检查串口号/模块地址/波特率/硬件连接'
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

  /** 切到模拟数据：切换到 mock 驱动，让前端仍有数据源（不真正"断开"设备槽位）。 */
  const handleSwitchToMock = async (): Promise<void> => {
    if (!isWailsReady()) {
      void message.warning('Wails 运行时未就绪，请在桌面应用中操作')
      return
    }
    setDisconnecting(true)
    try {
      await connectionService.cdpDisconnect(deviceId)
      // mock 驱动通常会立即 online，等待短暂时间确认状态
      const finalStatus = await waitStatusStable()
      if (finalStatus === 'online') {
        void message.success('已切换到模拟数据模式')
      } else {
        void message.info('已发送切换到模拟模式请求')
      }
    } catch (err) {
      void message.error(`切换失败：${err instanceof Error ? err.message : String(err)}`)
    } finally {
      setDisconnecting(false)
    }
  }

  /** 完全断开：彻底离线，不回退 mock，设备状态转为 disconnected。 */
  const handleForceDisconnect = async (): Promise<void> => {
    if (!isWailsReady()) {
      void message.warning('Wails 运行时未就绪，请在桌面应用中操作')
      return
    }
    setForceDisconnecting(true)
    try {
      await connectionService.cdpForceDisconnect(deviceId)
      // manager.Close 会发布 disconnected 事件，等待确认状态
      const finalStatus = await waitStatusStable()
      if (finalStatus === 'disconnected') {
        void message.success('已完全断开，设备离线（无数据源）')
      } else if (finalStatus === 'online') {
        void message.info('设备仍处于连接状态，未断开')
      } else {
        void message.info('已发送断开请求，请观察右上角设备状态指示灯')
      }
    } catch (err) {
      void message.error(`断开失败：${err instanceof Error ? err.message : String(err)}`)
    } finally {
      setForceDisconnecting(false)
    }
  }

  // 连接按钮 props：根据 connecting + deviceStatus 推导文案/样式/禁用状态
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
  const disconnButtonDisabled = connecting || disconnecting

  // 完全断开按钮：设备已离线(disconnected)或正在连接/断开过程中时禁用，
  // 避免对不存在的设备重复断开或在连接中误断。
  const forceButtonDisabled =
    connecting ||
    disconnecting ||
    forceDisconnecting ||
    deviceStatus === 'disconnected' ||
    deviceStatus === 'connecting' ||
    deviceStatus === 'reconnecting'

  // 状态指示灯：在 Collapse 标题右侧展示当前设备实时状态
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
              <span>连接设置（串口号 / 模块地址 / 自动连接）</span>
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
                cdpDeviceId: settings.cdpDeviceId,
                cdpPort: settings.cdpPort,
                cdpAddress: settings.cdpAddress,
                cdpBaudRate: settings.cdpBaudRate,
                cdpAutoConnect: settings.cdpAutoConnect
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
                  name="cdpDeviceId"
                  rules={[{ required: true, message: '请输入设备 ID' }]}
                  tooltip="与后端注册的设备 ID 一致，校验仪页面通过该 ID 查询。修改设备 ID 后需重启应用生效，故此处锁定不可编辑；如需修改请到系统设置页改后重启"
                >
                  <Input placeholder="cdp-1" disabled />
                </Form.Item>
                <Form.Item
                  label="串口号"
                  name="cdpPort"
                  rules={[{ required: true, message: '请输入串口号' }]}
                >
                  <Input placeholder="COM8" />
                </Form.Item>
                <Form.Item
                  label="模块地址"
                  name="cdpAddress"
                  rules={[
                    { required: true, message: '请输入模块地址' },
                    // CDP 协议模块地址为 3 位数字字符串（001-254），与后端 cdp 协议层一致
                    { pattern: /^\d{3}$/, message: '模块地址为 3 位数字（如 001）' },
                    {
                      validator: (_, v: string) => {
                        if (!v) return Promise.resolve()
                        const n = parseInt(v, 10)
                        return Number.isFinite(n) && n >= 1 && n <= 254
                          ? Promise.resolve()
                          : Promise.reject(new Error('模块地址范围 001-254'))
                      }
                    }
                  ]}
                  tooltip="CDP 协议模块地址（001~254），默认 001"
                >
                  <Input placeholder="001" maxLength={3} />
                </Form.Item>
                <Form.Item
                  label="波特率"
                  name="cdpBaudRate"
                  rules={[{ required: true, message: '请选择波特率' }]}
                >
                  <Select<number>
                    options={CDP_BAUD_RATES.map((b) => ({ value: b, label: `${b} bps` }))}
                  />
                </Form.Item>
                <Form.Item
                  label="启动自动连接"
                  name="cdpAutoConnect"
                  valuePropName="checked"
                  tooltip="开启后应用启动时会按上述串口/地址注册真实 CDP 驱动；关闭则注册 mock 驱动（无硬件时联调）"
                >
                  <Switch />
                </Form.Item>
              </div>
              <Space>
                <Button type="primary" htmlType="submit">
                  保存连接设置
                </Button>
                <Tooltip title="使用当前表单中的串口/地址/波特率立即连接真实设备；连接后等待 1.5s 根据设备实际状态反馈结果">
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
                <Tooltip title="切换到模拟数据（保留数据源，用于无硬件联调；设备仍显示在线）">
                  <Button
                    danger
                    ghost
                    loading={disconnecting}
                    disabled={disconnButtonDisabled}
                    onClick={handleSwitchToMock}
                  >
                    切到模拟
                  </Button>
                </Tooltip>
                <Tooltip title="彻底断开设备，回归离线状态（不再发送数据，指示灯转未连接）">
                  <Button
                    danger
                    loading={forceDisconnecting}
                    disabled={forceButtonDisabled}
                    onClick={handleForceDisconnect}
                  >
                    完全断开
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
