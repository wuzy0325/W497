// W497 运动控制页（UI-Design §4.4，FR-MOT 系列）
//
// 提供多轴 jog / 绝对定位 / 软件急停。受 FR-MOT-02 约束：角度仅正向（≥ 0°）。
import { Button, Card, Col, InputNumber, Row, Space, Tag, Typography, message } from 'antd'
import { useState } from 'react'
import { useMetricStore } from '@/stores/metricStore'
import { useDeviceStore } from '@/stores/deviceStore'
import { jog, moveTo, emergencyStop } from '@/services/testService'

interface AxisRow {
  id: string
  label: string
}

// 4 轴控制器（FR-MOT-01）。后端注册的 axisId 形如 motion-1.axis{N}
const axes: AxisRow[] = [
  { id: 'motion-1.axis0', label: '轴 0（主转盘）' },
  { id: 'motion-1.axis1', label: '轴 1' },
  { id: 'motion-1.axis2', label: '轴 2' },
  { id: 'motion-1.axis3', label: '轴 3' }
]

export function MotionPage(): JSX.Element {
  const snapshot = useMetricStore((s) => s.snapshot)
  const devices = useDeviceStore((s) => s.list)
  const motionDevice = devices.find((d) => d.type === 'motion' || d.id.startsWith('motion'))
  const [estopPending, setEstopPending] = useState(false)

  const handleEstop = async (): Promise<void> => {
    setEstopPending(true)
    try {
      await emergencyStop()
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '软件急停失败')
    } finally {
      setEstopPending(false)
    }
  }

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Space align="center">
          <Typography.Title level={4} style={{ margin: 0 }}>运动控制</Typography.Title>
          <Tag color={motionDevice?.status === 'online' ? 'success' : 'error'}>
            控制器 {motionDevice?.status ?? 'disconnected'}
          </Tag>
        </Space>
        <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
          角度范围仅正向（FR-MOT-02）。点击下方按钮调用 DeviceService.Jog / MoveTo / EmergencyStop。
          当前主轴角度：<b>{formatNumber(snapshot.angle)}°</b>
        </Typography.Paragraph>
      </Col>

      <Col span={24}>
        {axes.map((axis) => (
          <AxisCard key={axis.id} axis={axis} />
        ))}
      </Col>

      <Col span={24}>
        <Card title="软件急停" size="small">
          <Button
            danger
            type="primary"
            loading={estopPending}
            disabled={estopPending}
            onClick={() => void handleEstop()}
          >
            软件急停（与全局急停按钮等效）
          </Button>
        </Card>
      </Col>
    </Row>
  )
}

function AxisCard({ axis }: { axis: AxisRow }): JSX.Element {
  const [target, setTarget] = useState<number>(0)
  const [pending, setPending] = useState(false)

  const doJog = async (delta: number): Promise<void> => {
    setPending(true)
    try {
      await jog({ axisId: axis.id, deltaDeg: delta })
    } catch (err) {
      void message.error(err instanceof Error ? err.message : 'jog 调用失败')
    } finally {
      setPending(false)
    }
  }

  const doMoveTo = async (): Promise<void> => {
    if (target < 0) {
      void message.error('角度必须 ≥ 0°（FR-MOT-02）')
      return
    }
    setPending(true)
    try {
      await moveTo(axis.id, target)
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '绝对定位失败')
    } finally {
      setPending(false)
    }
  }

  return (
    <Card title={axis.label} size="small" style={{ marginBottom: 8 }}>
      <Space wrap>
        <Button size="small" disabled={pending} onClick={() => void doJog(-10)}>-10°</Button>
        <Button size="small" disabled={pending} onClick={() => void doJog(-1)}>-1°</Button>
        <Button size="small" disabled={pending} onClick={() => void doJog(1)}>+1°</Button>
        <Button size="small" disabled={pending} onClick={() => void doJog(10)}>+10°</Button>
        <span style={{ marginLeft: 16 }}>绝对定位：</span>
        <InputNumber
          min={0}
          precision={2}
          value={target}
          onChange={(v) => setTarget(typeof v === 'number' ? v : 0)}
          suffix="°"
          style={{ width: 120 }}
        />
        <Button size="small" type="primary" loading={pending} onClick={() => void doMoveTo()}>
          移动到
        </Button>
      </Space>
    </Card>
  )
}

function formatNumber(value?: number): string {
  return typeof value === 'number' ? value.toFixed(2) : '—'
}
