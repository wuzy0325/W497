// W497 系统设置页 - 运动控制全局参数分类卡片
import { Card, Col, Form, InputNumber, Row, Switch } from 'antd'

export function MotionSettingsCard(): JSX.Element {
  return (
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
  )
}
