// W497 系统设置页 - CDP 压力校验仪配置分类卡片
import { Card, Col, Form, Input, Row, Select, Switch, Typography } from 'antd'
import { CDP_BAUD_RATES } from '@/shared/types/cdp'

export function CDPSettingsCard(): JSX.Element {
  return (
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
  )
}
