// W497 系统设置页
//
// 集中维护影响任务执行的可配置参数（FR-AUTO-05/06/07/08、TBD-03）。
// 改动通过 settingsStore 立即生效，启动新任务时 DashboardPage 会读取最新值下发。
//
// 布局：左侧分类菜单 + 右侧当前分类表单（UI-Design §4.6）
//   - 左侧 Menu 6 个分类：稳态判定 / 采样判据 / PID / 运动控制 / CDP / 温湿度计
//   - 右侧只渲染当前选中分类的 Card，避免长滚动
//   - 保存 / 恢复默认按钮放在右侧顶部，始终可见
import { Button, Card, Col, Form, Input, InputNumber, Menu, Row, Select, Space, Switch, Typography, message } from 'antd'
import { useState } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { CDP_BAUD_RATES } from '@/shared/types/cdp'
import { ENV_BAUD_RATES, ENV_SLAVE_ID_MIN, ENV_SLAVE_ID_MAX } from '@/shared/types/envSensor'

interface SettingsFormValues {
  stableEps: number
  stableKeepS: number
  stableTimeoutS: number
  sampleWindowS: number
  passThreshold: number
  radiusM: number
  pidKp: number
  pidKi: number
  pidKd: number
  // 运动控制全局参数（FR-MOT-04）
  motionDefaultJogStep: number
  motionDefaultSpeed: number
  motionEstopConfirm: boolean
  // CDP 压力校验仪配置
  cdpDeviceId: string
  cdpPort: string
  cdpAddress: string
  cdpBaudRate: number
  cdpAutoConnect: boolean
  // 温湿度计配置（HMP60/HMP110 Modbus RTU）
  envDeviceId: string
  envPort: string
  envSlaveId: number
  envBaudRate: number
  envAutoConnect: boolean
}

/** 左侧分类菜单 key → 标题映射，与下方渲染分支一一对应。 */
const CATEGORY_LABELS: Record<string, string> = {
  stable: '稳态判定',
  sample: '采样与判据',
  pid: 'PID 默认参数',
  motion: '运动控制',
  cdp: '压力校验仪（CDP）',
  'env-sensor': '温湿度计'
}

export function SettingsPage(): JSX.Element {
  const settings = useSettingsStore()
  const [form] = Form.useForm<SettingsFormValues>()
  // 默认展示第一个分类；切换分类时表单值保持不变（Form initialValues 只在挂载时读取一次，
  // 切换分类不会重置表单，用户在多个分类间切换编辑不会丢失未保存的输入）
  const [activeKey, setActiveKey] = useState<string>('stable')

  const handleSave = (values: SettingsFormValues): void => {
    settings.update(values)
    void message.success('系统设置已保存')
  }

  const handleReset = (): void => {
    settings.reset()
    form.resetFields()
    void message.info('已恢复默认值')
  }

  // 左侧分类菜单：用 antd Menu items API，selectedKeys 受控
  const menuItems = Object.entries(CATEGORY_LABELS).map(([key, label]) => ({
    key,
    label
  }))

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Typography.Title level={4} style={{ marginTop: 0 }}>系统设置</Typography.Title>
        <Typography.Paragraph type="secondary">
          以下参数影响自动测试的稳态判定、采样窗口与合格判据（FR-AUTO-05~08）。
          修改后会在下一次启动任务时生效。
        </Typography.Paragraph>
      </Col>

      <Col span={6}>
        <Card size="small" styles={{ body: { padding: 8 } }}>
          <Menu
            mode="inline"
            selectedKeys={[activeKey]}
            items={menuItems}
            onClick={({ key }) => setActiveKey(key)}
            style={{ borderInlineEnd: 'none' }}
          />
        </Card>
      </Col>

      <Col span={18}>
        <Form<SettingsFormValues>
          form={form}
          layout="vertical"
          initialValues={{
            stableEps: settings.stableEps,
            stableKeepS: settings.stableKeepS,
            stableTimeoutS: settings.stableTimeoutS,
            sampleWindowS: settings.sampleWindowS,
            passThreshold: settings.passThreshold,
            radiusM: settings.radiusM,
            pidKp: settings.pidKp,
            pidKi: settings.pidKi,
            pidKd: settings.pidKd,
            motionDefaultJogStep: settings.motionDefaultJogStep,
            motionDefaultSpeed: settings.motionDefaultSpeed,
            motionEstopConfirm: settings.motionEstopConfirm,
            cdpDeviceId: settings.cdpDeviceId,
            cdpPort: settings.cdpPort,
            cdpAddress: settings.cdpAddress,
            cdpBaudRate: settings.cdpBaudRate,
            cdpAutoConnect: settings.cdpAutoConnect,
            envDeviceId: settings.envDeviceId,
            envPort: settings.envPort,
            envSlaveId: settings.envSlaveId,
            envBaudRate: settings.envBaudRate,
            envAutoConnect: settings.envAutoConnect
          }}
          onFinish={handleSave}
        >
          {/* 顶部操作条：始终可见，避免用户滚到底部找保存按钮 */}
          <Card size="small" style={{ marginBottom: 12 }}>
            <Space>
              <Typography.Text strong>{CATEGORY_LABELS[activeKey]}</Typography.Text>
              <Button type="primary" htmlType="submit">保存设置</Button>
              <Button onClick={handleReset}>恢复默认</Button>
            </Space>
          </Card>

          {/* 按分类条件渲染对应 Card，避免长滚动 */}
          {activeKey === 'stable' && (
            <Card title="稳态判定（FR-AUTO-05/06/07）" size="small">
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item label="稳态容忍度 ε" name="stableEps" rules={[{ required: true, message: '请输入稳态容忍度' }]}>
                    <InputNumber min={0.01} step={0.05} precision={3} suffix="m/s" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item label="稳态保持时长" name="stableKeepS" rules={[{ required: true, message: '请输入稳态保持时长' }]}>
                    <InputNumber min={1} precision={0} suffix="s" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item label="稳态超时" name="stableTimeoutS" rules={[{ required: true, message: '请输入稳态超时时间' }]}>
                    <InputNumber min={1} precision={0} suffix="s" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>
            </Card>
          )}

          {activeKey === 'sample' && (
            <Card title="采样与判据（FR-AUTO-08 / FR-RPT-01）" size="small">
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item label="采样窗口" name="sampleWindowS" rules={[{ required: true, message: '请输入采样窗口' }]}>
                    <InputNumber min={1} precision={0} suffix="s" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item label="合格阈值" name="passThreshold" rules={[{ required: true, message: '请输入合格阈值' }]}>
                    <InputNumber min={0.01} step={0.1} precision={3} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item label="安装半径 r（TBD-03）" name="radiusM" rules={[{ required: true, message: '请输入安装半径' }]}>
                    <InputNumber min={0.0001} step={0.001} precision={4} suffix="m" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>
            </Card>
          )}

          {activeKey === 'pid' && (
            <Card title="PID 默认参数（FR-PID-01）" size="small">
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item label="Kp" name="pidKp" rules={[{ required: true, message: '请输入 Kp' }]}>
                    <InputNumber min={0} step={0.1} precision={3} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item label="Ki" name="pidKi" rules={[{ required: true, message: '请输入 Ki' }]}>
                    <InputNumber min={0} step={0.1} precision={3} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item label="Kd" name="pidKd" rules={[{ required: true, message: '请输入 Kd' }]}>
                    <InputNumber min={0} step={0.01} precision={3} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>
            </Card>
          )}

          {activeKey === 'motion' && (
            <Card title="运动控制全局参数（FR-MOT-04）" size="small">
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item
                    label="默认 jog 步长（°）"
                    name="motionDefaultJogStep"
                    rules={[{ required: true, message: '请输入默认 jog 步长' }]}
                  >
                    <InputNumber min={0.1} max={90} step={0.1} precision={2} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item
                    label="默认定位速度（°/s）"
                    name="motionDefaultSpeed"
                    rules={[{ required: true, message: '请输入默认定位速度' }]}
                  >
                    <InputNumber min={0.1} max={360} step={0.1} precision={2} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item
                    label="急停前二次确认"
                    name="motionEstopConfirm"
                    valuePropName="checked"
                    tooltip="开启后点击急停按钮会弹出确认对话框"
                  >
                    <Switch />
                  </Form.Item>
                </Col>
              </Row>
            </Card>
          )}

          {activeKey === 'cdp' && (
            <Card
              title="压力校验仪（CDP）配置"
              size="small"
              extra={
                <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                  修改后需重启应用生效
                </Typography.Text>
              }
            >
              <Row gutter={12}>
                <Col span={6}>
                  <Form.Item
                    label="设备 ID"
                    name="cdpDeviceId"
                    rules={[{ required: true, message: '请输入设备 ID' }]}
                    tooltip="与后端注册的设备 ID 一致，前端 /calibrator 页面通过该 ID 查询"
                  >
                    <Input placeholder="cdp-1" />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item
                    label="串口号"
                    name="cdpPort"
                    rules={[{ required: true, message: '请输入串口号' }]}
                  >
                    <Input placeholder="COM8" />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item
                    label="模块地址"
                    name="cdpAddress"
                    rules={[{ required: true, message: '请输入模块地址' }]}
                    tooltip="CDP 协议模块地址（001~254），默认 001"
                  >
                    <Input placeholder="001" maxLength={3} />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item
                    label="波特率"
                    name="cdpBaudRate"
                    rules={[{ required: true, message: '请选择波特率' }]}
                  >
                    <Select<number>
                      options={CDP_BAUD_RATES.map((b) => ({ value: b, label: `${b} bps` }))}
                    />
                  </Form.Item>
                </Col>
              </Row>
              <Row gutter={12}>
                <Col span={24}>
                  <Form.Item
                    label="启动时自动连接真实设备"
                    name="cdpAutoConnect"
                    valuePropName="checked"
                    tooltip="开启后应用启动时会按上述串口/地址注册真实 CDP 驱动；关闭则注册 mock 驱动（用于无硬件时联调）"
                  >
                    <Switch />
                  </Form.Item>
                </Col>
              </Row>
            </Card>
          )}

          {activeKey === 'env-sensor' && (
            <Card
              title="温湿度计（HMP60/HMP110）配置"
              size="small"
              extra={
                <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                  修改后需重启应用生效
                </Typography.Text>
              }
            >
              <Row gutter={12}>
                <Col span={6}>
                  <Form.Item
                    label="设备 ID"
                    name="envDeviceId"
                    rules={[{ required: true, message: '请输入设备 ID' }]}
                    tooltip="与后端注册的设备 ID 一致，Dashboard EnvPanel 通过该 ID 接收 WS 推送"
                  >
                    <Input placeholder="env-1" />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item
                    label="串口号"
                    name="envPort"
                    rules={[{ required: true, message: '请输入串口号' }]}
                  >
                    <Input placeholder="COM11" />
                  </Form.Item>
                </Col>
                <Col span={6}>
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
                    tooltip="HMP60/HMP110 出厂默认 240，合法范围 1..247（248..255 为 Modbus 保留广播地址）"
                  >
                    <InputNumber min={ENV_SLAVE_ID_MIN} max={ENV_SLAVE_ID_MAX} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item
                    label="波特率"
                    name="envBaudRate"
                    rules={[{ required: true, message: '请选择波特率' }]}
                  >
                    <Select<number>
                      options={ENV_BAUD_RATES.map((b) => ({ value: b, label: `${b} bps` }))}
                    />
                  </Form.Item>
                </Col>
              </Row>
              <Row gutter={12}>
                <Col span={24}>
                  <Form.Item
                    label="启动时自动连接真实设备"
                    name="envAutoConnect"
                    valuePropName="checked"
                    tooltip="开启后应用启动时会按上述串口/从站地址/波特率注册真实 env_sensor 驱动（Modbus RTU 19200 8N2）；关闭则注册 mock 驱动（用于无硬件时联调）"
                  >
                    <Switch />
                  </Form.Item>
                </Col>
              </Row>
            </Card>
          )}
        </Form>
      </Col>
    </Row>
  )
}
