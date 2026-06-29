// [B] 实时速度核心区（UI §3.B）
import { Card, Col, Row } from 'antd'
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
  XAxis,
  YAxis
} from 'recharts'
import { MetricCard } from '@/shared/MetricCard'
import { useMetricStore } from '@/stores/metricStore'
import { formatTrendForChart } from '../utils'

export function VelocityPanel(): JSX.Element {
  // 只订阅核心 3 个速度字段 + trend
  const vTarget = useMetricStore((s) => s.snapshot.vTarget)
  const vCalc = useMetricStore((s) => s.snapshot.vCalc)
  const vDut = useMetricStore((s) => s.snapshot.vDut)
  const trend = useMetricStore((s) => s.trend)

  return (
    <Card title="实时速度核心区" size="small">
      <Row gutter={12}>
        <Col span={8}>
          <MetricCard label="v_target" value={vTarget} unit="m/s" fontSize={36} />
        </Col>
        <Col span={8}>
          <MetricCard label="v_calc" value={vCalc} unit="m/s" fontSize={36} tone="success" />
        </Col>
        <Col span={8}>
          <MetricCard label="v_dut" value={vDut} unit="m/s" fontSize={36} />
        </Col>
      </Row>
      <div style={{ height: 160, marginTop: 12 }}>
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={formatTrendForChart(trend)}>
            <CartesianGrid strokeDasharray="3 3" />
            <XAxis dataKey="t" tick={{ fontSize: 10 }} minTickGap={32} />
            <YAxis tick={{ fontSize: 10 }} domain={['auto', 'auto']} />
            <RechartsTooltip />
            <Line type="monotone" dataKey="vTarget" stroke="#1677ff" dot={false} isAnimationActive={false} />
            <Line type="monotone" dataKey="vCalc" stroke="#52c41a" dot={false} isAnimationActive={false} />
            <Line type="monotone" dataKey="vDut" stroke="#faad14" dot={false} isAnimationActive={false} />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}
