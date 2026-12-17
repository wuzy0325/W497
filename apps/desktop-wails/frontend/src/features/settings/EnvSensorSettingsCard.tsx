// W497 系统设置页 - 温湿度计配置分类卡片
import { Card, Col, Form, Input, InputNumber, Row, Select, Switch, Typography } from 'antd'
import { ENV_BAUD_RATES, ENV_SLAVE_ID_MIN, ENV_SLAVE_ID_MAX } from '@/shared/types/envSensor'

export function EnvSensorSettingsCard(): JSX.Element {
  return (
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
  )
}
