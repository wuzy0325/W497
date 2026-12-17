// W497 系统设置页 - 采样与判据分类卡片
import { Card, Col, Form, InputNumber, Row } from 'antd'

export function SampleSettingsCard(): JSX.Element {
  return (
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
  )
}
