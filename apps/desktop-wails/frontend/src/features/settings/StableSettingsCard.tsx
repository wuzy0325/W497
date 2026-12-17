// W497 系统设置页 - 稳态判定分类卡片
import { Card, Col, Form, InputNumber, Row } from 'antd'

export function StableSettingsCard(): JSX.Element {
  return (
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
  )
}
