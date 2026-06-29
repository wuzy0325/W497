// W497 系统设置页
//
// 集中维护影响任务执行的可配置参数（FR-AUTO-05/06/07/08、TBD-03）。
// 改动通过 settingsStore 立即生效，启动新任务时 DashboardPage 会读取最新值下发。
import { Button, Card, Col, Form, InputNumber, Row, Space, Typography, message } from 'antd'
import { useSettingsStore } from '@/stores/settingsStore'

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
}

export function SettingsPage(): JSX.Element {
  const settings = useSettingsStore()
  const [form] = Form.useForm<SettingsFormValues>()

  const handleSave = (values: SettingsFormValues): void => {
    settings.update(values)
    void message.success('系统设置已保存')
  }

  const handleReset = (): void => {
    settings.reset()
    form.resetFields()
    void message.info('已恢复默认值')
  }

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Typography.Title level={4} style={{ marginTop: 0 }}>系统设置</Typography.Title>
        <Typography.Paragraph type="secondary">
          以下参数影响自动测试的稳态判定、采样窗口与合格判据（FR-AUTO-05~08）。
          修改后会在下一次启动任务时生效。
        </Typography.Paragraph>
      </Col>

      <Col span={24}>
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
            pidKd: settings.pidKd
          }}
          onFinish={handleSave}
        >
          <Card title="稳态判定（FR-AUTO-05/06/07）" size="small" style={{ marginBottom: 12 }}>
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

          <Card title="采样与判据（FR-AUTO-08 / FR-RPT-01）" size="small" style={{ marginBottom: 12 }}>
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

          <Card title="PID 默认参数（FR-PID-01）" size="small" style={{ marginBottom: 12 }}>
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

          <Space>
            <Button type="primary" htmlType="submit">保存设置</Button>
            <Button onClick={handleReset}>恢复默认</Button>
          </Space>
        </Form>
      </Col>
    </Row>
  )
}
