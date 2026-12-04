// W497 CDP 压力趋势曲线卡片（CalibratorPage Row 3）
//
// 60s 滚动窗口的历史压力曲线，X 轴 HH:MM:SS，Y 轴 Pa。
//
// 设计：
//   - 自包含订阅 history 与 themeStore.mode，无 props；
//   - recharts 的 SVG 属性需用十六进制颜色（不能解析 CSS var()），
//     网格 / 轴颜色随主题切换；
//   - history 为空时显示占位提示，避免渲染空图表；
//   - tooltipContentStyle 提到模块级常量，避免每次渲染重建对象；
//   - 图例 / 空状态抽为独立子组件，保持 CDPTrendChart 主体精简。

import { Card, Space, Typography } from 'antd'
import { useMemo } from 'react'
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
  XAxis,
  YAxis
} from 'recharts'
import { useCDPStore, type CDPSample } from '@/stores/cdpStore'
import { useThemeStore } from '@/stores/themeStore'
import { chartColors, semantic } from '@/theme/colors'
import { formatTime, POLL_INTERVAL_MS } from './calibratorUtils'

/** recharts Tooltip 内容样式（无状态，提到模块级避免每次渲染重建）。 */
const tooltipContentStyle = {
  background: 'var(--chart-tooltip-bg)',
  border: '1px solid var(--chart-tooltip-border)',
  borderRadius: 3,
  fontSize: 11,
  fontFamily: 'var(--font-mono)'
} as const

/** 图例：压力（Pa）色块说明。 */
function ChartLegend(): JSX.Element {
  return (
    <div
      style={{
        display: 'flex',
        gap: 16,
        marginBottom: 8,
        fontSize: 11,
        color: 'var(--fg-secondary)',
        fontFamily: 'var(--font-mono)'
      }}
    >
      <span>
        <span className="legend-dot" style={{ background: semantic.primary }} />
        压力（Pa）
      </span>
    </div>
  )
}

/** 空状态占位：暂无历史数据时的居中提示。 */
function EmptyState(): JSX.Element {
  return (
    <div
      style={{
        height: '100%',
        display: 'grid',
        placeItems: 'center',
        color: 'var(--fg-tertiary)',
        fontSize: 12
      }}
    >
      暂无历史数据，等待首次采样…
    </div>
  )
}

/** CDP 压力趋势曲线卡片：60s 滚动窗口历史曲线。 */
export function CDPTrendChart(): JSX.Element {
  // 历史采样点（最多 60 个，FIFO）+ 主题模式
  const history = useCDPStore((s) => s.history)
  const mode = useThemeStore((s) => s.mode)
  // 将 CDPSample[] 转为 recharts 期望的格式：仅保留 t(格式化时间) 与 pa(Pa)
  const chartData = useMemo(
    () => history.map((s: CDPSample) => ({ t: formatTime(s.time), pa: s.valuePa })),
    [history]
  )
  // 网格 / 轴颜色随主题切换（SVG 属性需用十六进制，不能用 var()）
  const gridStroke = mode === 'dark' ? chartColors.grid : '#eaecf2'
  const axisFill = mode === 'dark' ? chartColors.axis : '#9ca8b8'

  return (
    <Card
      size="small"
      title={
        <Space align="center">
          <Typography.Text strong>压力趋势</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 11 }}>
            最近 {history.length} 个采样点（{POLL_INTERVAL_MS}ms / 点）
          </Typography.Text>
        </Space>
      }
    >
      <ChartLegend />
      <div style={{ height: 240 }}>
        {chartData.length > 0 ? (
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={chartData}>
              <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
              <XAxis dataKey="t" tick={{ fontSize: 10, fill: axisFill }} stroke={gridStroke} minTickGap={32} />
              <YAxis tick={{ fontSize: 10, fill: axisFill }} stroke={gridStroke} domain={['auto', 'auto']} tickFormatter={(v: number) => v.toLocaleString('zh-CN')} />
              <RechartsTooltip
                contentStyle={tooltipContentStyle}
                labelStyle={{ color: 'var(--fg-secondary)' }}
                itemStyle={{ color: 'var(--fg-primary)' }}
                formatter={(value) => [`${Number(value).toLocaleString('zh-CN')} Pa`, '压力']}
              />
              <Line
                type="monotone"
                dataKey="pa"
                stroke={semantic.primary}
                strokeWidth={2}
                dot={false}
                isAnimationActive={false}
              />
            </LineChart>
          </ResponsiveContainer>
        ) : (
          <EmptyState />
        )}
      </div>
    </Card>
  )
}
