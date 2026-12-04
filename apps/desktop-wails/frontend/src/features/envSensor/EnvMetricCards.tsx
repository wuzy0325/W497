// W497 温湿度计实时测量值卡片子组件
//
// 职责：3 列均分展示温度 / 相对湿度 / 露点大数字，订阅 metricStore.snapshot 实时更新。
//
// 数据来源：useMetricStore.snapshot（WS metric.update 推送，含 temperature/humidity/dewpoint）

import { Card, Col, Row, Statistic } from 'antd'
import { useMetricStore } from '@/stores/metricStore'
import { semantic } from '@/theme/colors'
import { formatValue } from './types'

export function EnvMetricCards(): JSX.Element {
  const temperature = useMetricStore((s) => s.snapshot.temperature)
  const humidity = useMetricStore((s) => s.snapshot.humidity)
  const dewpoint = useMetricStore((s) => s.snapshot.dewpoint)

  return (
    <Row gutter={[12, 12]}>
      <Col span={8}>
        <Card size="small" style={{ height: '100%' }}>
          <Statistic
            title="温度"
            value={formatValue(temperature, 2)}
            suffix="°C"
            valueStyle={{
              fontSize: 36,
              fontFamily: 'var(--font-mono)',
              color: semantic.primary,
              fontWeight: 600
            }}
          />
        </Card>
      </Col>
      <Col span={8}>
        <Card size="small" style={{ height: '100%' }}>
          <Statistic
            title="相对湿度"
            value={formatValue(humidity, 2)}
            suffix="%RH"
            valueStyle={{
              fontSize: 36,
              fontFamily: 'var(--font-mono)',
              color: semantic.accent,
              fontWeight: 600
            }}
          />
        </Card>
      </Col>
      <Col span={8}>
        <Card size="small" style={{ height: '100%' }}>
          <Statistic
            title="露点"
            value={formatValue(dewpoint, 2)}
            suffix="°C"
            valueStyle={{
              fontSize: 36,
              fontFamily: 'var(--font-mono)',
              color: semantic.magenta,
              fontWeight: 600
            }}
          />
        </Card>
      </Col>
    </Row>
  )
}
