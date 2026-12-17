// W497 系统设置页 - PID 默认参数分类卡片
import { Card, Col, Form, InputNumber, Row } from 'antd'

export function PidSettingsCard(): JSX.Element {
  return (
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
  )
}
