// W497 压力扫描阀大气压力 / 大气温度摘要卡片（CH17 / CH18）
import { Card, Col, Row, Statistic } from 'antd'
import { useP1604Store } from '@/stores/p1604Store'
import { semantic } from '@/theme/colors'
import {
  P1604_ATM_PRESSURE_INDEX,
  P1604_ATM_TEMPERATURE_INDEX
} from '@/shared/types/p1604'
import { formatValue } from './pressureUtils'

export function PressureSummaryCards(): JSX.Element {
  const snapshot = useP1604Store((s) => s.snapshot)
  const atmPressure = snapshot?.values[P1604_ATM_PRESSURE_INDEX]
  const atmTemperature = snapshot?.values[P1604_ATM_TEMPERATURE_INDEX]

  return (
    <Row gutter={[12, 12]}>
      <Col xs={24} sm={12}>
        <Card size="small" style={{ height: '100%' }}>
          <Statistic
            title="CH17 大气压力"
            value={formatValue(atmPressure, 0)}
            suffix="Pa"
            valueStyle={{
              fontSize: 32,
              fontFamily: 'var(--font-mono)',
              color: semantic.accent,
              fontWeight: 600
            }}
          />
        </Card>
      </Col>
      <Col xs={24} sm={12}>
        <Card size="small" style={{ height: '100%' }}>
          <Statistic
            title="CH18 大气温度"
            value={formatValue(atmTemperature, 2)}
            suffix="°C"
            valueStyle={{
              fontSize: 32,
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
