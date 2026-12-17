// W497 系统设置页
//
// 集中维护影响任务执行的可配置参数（FR-AUTO-05/06/07/08、TBD-03）。
// 改动通过 settingsStore 立即生效，启动新任务时 DashboardPage 会读取最新值下发。
//
// 布局：左侧分类菜单 + 右侧当前分类表单（UI-Design §4.6）
//   - 左侧 Menu 7 个分类：稳态判定 / 采样判据 / PID / 运动控制 / CDP / 温湿度计 / 压力扫描阀
//   - 右侧只渲染当前选中分类的 Card（各分类卡片拆分为独立组件），避免长滚动
//   - 保存 / 恢复默认按钮放在右侧顶部，始终可见
import { Button, Card, Col, Form, Menu, Row, Space, Typography, message } from 'antd'
import { useState } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import {
  CATEGORY_LABELS,
  type SettingsFormValues
} from './types'
import { StableSettingsCard } from './StableSettingsCard'
import { SampleSettingsCard } from './SampleSettingsCard'
import { PidSettingsCard } from './PidSettingsCard'
import { MotionSettingsCard } from './MotionSettingsCard'
import { CDPSettingsCard } from './CDPSettingsCard'
import { EnvSensorSettingsCard } from './EnvSensorSettingsCard'
import { P1604SettingsCard } from './P1604SettingsCard'

export function SettingsPage(): JSX.Element {
  const settings = useSettingsStore()
  const [form] = Form.useForm<SettingsFormValues>()
  // 默认展示第一个分类；切换分类时表单值保持不变（Form initialValues 只在挂载时读取一次，
  // 切换分类不会重置表单，用户在多个分类间切换编辑不会丢失未保存的输入）
  const [activeKey, setActiveKey] = useState<string>('stable')

  const handleSave = (values: SettingsFormValues): void => {
    settings.update(values)
    // 设备连接配置（CDP/温湿度计/压力扫描阀）仅在 App.Startup 读取，保存后提示需重启生效
    void message.success('系统设置已保存，重启应用后生效')
  }

  const handleReset = (): void => {
    settings.reset()
    form.resetFields()
    void message.info('已恢复默认值')
  }

  // 左侧分类菜单：用 antd Menu items API，selectedKeys 受控
  const menuItems = Object.entries(CATEGORY_LABELS).map(([key, label]) => ({ key, label }))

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
            envAutoConnect: settings.envAutoConnect,
            p1604DeviceId: settings.p1604DeviceId,
            p1604Host: settings.p1604Host,
            p1604Port: settings.p1604Port,
            p1604SamplePeriodMs: settings.p1604SamplePeriodMs,
            p1604Unit: settings.p1604Unit,
            p1604AutoConnect: settings.p1604AutoConnect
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

          {activeKey === 'stable' && <StableSettingsCard />}
          {activeKey === 'sample' && <SampleSettingsCard />}
          {activeKey === 'pid' && <PidSettingsCard />}
          {activeKey === 'motion' && <MotionSettingsCard />}
          {activeKey === 'cdp' && <CDPSettingsCard />}
          {activeKey === 'env-sensor' && <EnvSensorSettingsCard />}
          {activeKey === 'p1604' && <P1604SettingsCard />}
        </Form>
      </Col>
    </Row>
  )
}
