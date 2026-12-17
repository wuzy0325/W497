// W497 压力扫描阀 16 路压力通道网格（CH1~CH16）
import { Card, Col, Row, Space, Tag, Typography } from 'antd'
import { useSettingsStore } from '@/stores/settingsStore'
import { useP1604Store } from '@/stores/p1604Store'
import { P1604_NUM_PRESSURE_CHANNELS } from '@/shared/types/p1604'
import { PressureChannelCard } from './PressureChannelCard'
import { getChannelUnit } from './pressureUtils'

export function PressureChannelGrid(): JSX.Element {
  const snapshot = useP1604Store((s) => s.snapshot)
  const settingsUnit = useSettingsStore((s) => s.p1604Unit)
  const pressureUnit = snapshot?.unit || settingsUnit

  return (
    <Card
      size="small"
      title={
        <Space align="center">
          <Typography.Text strong>压力通道 CH1~CH16</Typography.Text>
          <Tag color="cyan" style={{ margin: 0 }}>
            {pressureUnit}
          </Tag>
        </Space>
      }
      extra={
        <Typography.Text type="secondary" style={{ fontSize: 11 }}>
          16 路压力值（设备原始顺序 CH16→CH1，已反转为 CH1→CH16）
        </Typography.Text>
      }
    >
      <Row gutter={[8, 8]}>
        {Array.from({ length: P1604_NUM_PRESSURE_CHANNELS }, (_, index) => (
          <Col key={index} xs={12} sm={8} md={6} lg={4} xl={3}>
            <PressureChannelCard
              index={index}
              value={snapshot?.values[index]}
              unit={getChannelUnit(index, pressureUnit)}
            />
          </Col>
        ))}
      </Row>
    </Card>
  )
}
