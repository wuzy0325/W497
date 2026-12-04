// [B] 实时速度核心区（UI §3.B）
//
// 视觉：三色速度卡（目标琥珀 / 计算霓虹绿 / 待测品红）+ 同色趋势曲线，
// 与参考 Cold Data Monitoring 原型一致。网格/轴颜色随明暗主题切换。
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
import { useThemeStore } from '@/stores/themeStore'
import { chartColors } from '@/theme/colors'
import { formatTrendForChart } from '../utils'

export function VelocityPanel(): JSX.Element {
  // 只订阅核心 3 个速度字段 + trend
  const vTarget = useMetricStore((s) => s.snapshot.vTarget)
  const vCalc = useMetricStore((s) => s.snapshot.vCalc)
  const vDut = useMetricStore((s) => s.snapshot.vDut)
  const trend = useMetricStore((s) => s.trend)
  const mode = useThemeStore((s) => s.mode)

  // 网格 / 轴颜色随主题切换（SVG 属性需用十六进制，不能用 var()）
  const gridStroke = mode === 'dark' ? chartColors.grid : '#eaecf2'
  const axisFill = mode === 'dark' ? chartColors.axis : '#9ca8b8'

  const legend: { key: string; color: string; label: string }[] = [
    { key: 'vTarget', color: chartColors.target, label: 'v_target 目标' },
    { key: 'vCalc', color: chartColors.calc, label: 'v_calc 计算' },
    { key: 'vDut', color: chartColors.dut, label: 'v_dut 待测' }
  ]

  return (
    <Card title="实时速度核心区" size="small">
      <Row gutter={12}>
        <Col span={8}>
          <MetricCard label="v_target" value={vTarget} unit="m/s" fontSize={36} color={chartColors.target} />
        </Col>
        <Col span={8}>
          <MetricCard label="v_calc" value={vCalc} unit="m/s" fontSize={36} color={chartColors.calc} />
        </Col>
        <Col span={8}>
          <MetricCard label="v_dut" value={vDut} unit="m/s" fontSize={36} color={chartColors.dut} />
        </Col>
      </Row>

      {/* 图例 */}
      <div
        style={{
          display: 'flex',
          gap: 16,
          marginTop: 10,
          fontSize: 11,
          color: 'var(--fg-secondary)',
          fontFamily: 'var(--font-mono)'
        }}
      >
        {legend.map((item) => (
          <span key={item.key}>
            <span className="legend-dot" style={{ background: item.color }} />
            {item.label}
          </span>
        ))}
      </div>

      <div style={{ height: 160, marginTop: 8 }}>
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={formatTrendForChart(trend)}>
            <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
            <XAxis
              dataKey="t"
              tick={{ fontSize: 10, fill: axisFill }}
              stroke={gridStroke}
              minTickGap={32}
            />
            <YAxis
              tick={{ fontSize: 10, fill: axisFill }}
              stroke={gridStroke}
              domain={['auto', 'auto']}
            />
            <RechartsTooltip
              contentStyle={{
                background: 'var(--chart-tooltip-bg)',
                border: '1px solid var(--chart-tooltip-border)',
                borderRadius: 3,
                fontSize: 11,
                fontFamily: 'var(--font-mono)'
              }}
              labelStyle={{ color: 'var(--fg-secondary)' }}
              itemStyle={{ color: 'var(--fg-primary)' }}
            />
            {/* 目标风速：虚线琥珀 */}
            <Line
              type="monotone"
              dataKey="vTarget"
              stroke={chartColors.target}
              strokeWidth={1.5}
              strokeDasharray="5 4"
              dot={false}
              isAnimationActive={false}
            />
            {/* 计算风速：实线霓虹绿 */}
            <Line
              type="monotone"
              dataKey="vCalc"
              stroke={chartColors.calc}
              strokeWidth={2}
              dot={false}
              isAnimationActive={false}
            />
            {/* 待测设备风速：实线品红 */}
            <Line
              type="monotone"
              dataKey="vDut"
              stroke={chartColors.dut}
              strokeWidth={2}
              dot={false}
              isAnimationActive={false}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}
