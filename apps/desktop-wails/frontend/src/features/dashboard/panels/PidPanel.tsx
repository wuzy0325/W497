// [C] PID 调参与调试面板（FR-PID-03/06）
import { Button, Card, Col, Form, InputNumber, Row, message } from 'antd'
import { useMetricStore } from '@/stores/metricStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { setPidGains } from '@/services/testService'
import { formatNumber } from '../utils'

export function PidPanel(): JSX.Element {
  // 仅订阅本面板需要的 PID 字段
  const pidError = useMetricStore((s) => s.snapshot.pidError)
  const pidP = useMetricStore((s) => s.snapshot.pidP)
  const pidI = useMetricStore((s) => s.snapshot.pidI)
  const pidD = useMetricStore((s) => s.snapshot.pidD)
  const pidU = useMetricStore((s) => s.snapshot.pidU)
  const pidOutputHz = useMetricStore((s) => s.snapshot.pidOutputHz)

  const pidKp = useSettingsStore((s) => s.pidKp)
  const pidKi = useSettingsStore((s) => s.pidKi)
  const pidKd = useSettingsStore((s) => s.pidKd)
  const updateSettings = useSettingsStore((s) => s.update)

  const [form] = Form.useForm<{ kp: number; ki: number; kd: number }>()

  // PID 在线调参（FR-PID-03）
  const handleApply = async (): Promise<void> => {
    try {
      const v = await form.validateFields()
      await setPidGains({ kp: v.kp, ki: v.ki, kd: v.kd })
      updateSettings({ pidKp: v.kp, pidKi: v.ki, pidKd: v.kd })
      void message.success('PID 参数已下发')
    } catch (err) {
      void message.error(err instanceof Error ? err.message : 'PID 参数下发失败')
    }
  }

  return (
    <Card title="PID 调参与调试" size="small">
      <Form
        form={form}
        layout="vertical"
        size="small"
        // 用 initialValues 替代 useEffect+setFieldsValue，避免编辑过程被覆盖
        initialValues={{ kp: pidKp, ki: pidKi, kd: pidKd }}
      >
        <Row gutter={6}>
          <Col span={8}>
            <Form.Item label="Kp" name="kp">
              <InputNumber min={0} step={0.1} precision={3} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item label="Ki" name="ki">
              <InputNumber min={0} step={0.1} precision={3} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item label="Kd" name="kd">
              <InputNumber min={0} step={0.01} precision={3} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
        </Row>
        <Button size="small" type="primary" block onClick={handleApply}>
          下发 PID
        </Button>
      </Form>
      <div style={{ marginTop: 8, fontSize: 12, lineHeight: 1.8 }}>
        <div>
          误差 e: <b>{formatNumber(pidError)}</b>
        </div>
        <div>
          P: {formatNumber(pidP)} ／ I: {formatNumber(pidI)} ／ D: {formatNumber(pidD)}
        </div>
        <div>PID 输出: {formatNumber(pidOutputHz)} Hz</div>
        <div>控制器 u: {formatNumber(pidU)}</div>
      </div>
    </Card>
  )
}
