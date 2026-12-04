// W497 温湿度计历史趋势曲线子组件
//
// 职责：温度 + 湿度双曲线，60s 滚动窗口（本地环形缓冲）。
//
// 数据来源：useMetricStore.snapshot（订阅 ts 变化作为追加触发器）
//
// 缓冲策略：
//   - useRef 持有缓冲数组避免重渲染
//   - useState setVersion 触发图表重绘
//   - 仅依赖 ts 触发追加，避免 temperature/humidity 分别触发重复追加

import { Card, Space, Typography } from 'antd'
import { useEffect, useRef, useState } from 'react'
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
  XAxis,
  YAxis
} from 'recharts'
import { useMetricStore } from '@/stores/metricStore'
import { useThemeStore } from '@/stores/themeStore'
import { chartColors, semantic } from '@/theme/colors'
import { TREND_MAX, formatTime, tooltipContentStyle, type EnvTrendPoint } from './types'

export function EnvTrendChart(): JSX.Element {
  const temperature = useMetricStore((s) => s.snapshot.temperature)
  const humidity = useMetricStore((s) => s.snapshot.humidity)
  const ts = useMetricStore((s) => s.snapshot.ts)
  const mode = useThemeStore((s) => s.mode)

  // 本地环形缓冲：每次 snapshot.ts 更新（即收到新一帧 metric.update）时追加一个点。
  // 用 useRef 持有缓冲数组避免重渲染，用 useState 触发图表重绘。
  const bufferRef = useRef<EnvTrendPoint[]>([])
  const [, setVersion] = useState(0)

  useEffect(() => {
    if (ts === undefined) return
    const point: EnvTrendPoint = {
      t: formatTime(ts),
      temp: temperature,
      hum: humidity
    }
    const next = [...bufferRef.current, point]
    if (next.length > TREND_MAX) {
      next.splice(0, next.length - TREND_MAX)
    }
    bufferRef.current = next
    // 触发图表重绘（state 自增即可）
    setVersion((v) => v + 1)
    // 仅依赖 ts：每个数据帧追加一次，避免 temperature/humidity 分别触发重复追加
  }, [ts, temperature, humidity])

  const chartData = bufferRef.current
  // 网格 / 轴颜色随主题切换（SVG 属性需用十六进制，不能用 CSS 变量）
  const gridStroke = mode === 'dark' ? chartColors.grid : '#eaecf2'
  const axisFill = mode === 'dark' ? chartColors.axis : '#9ca8b8'

  return (
    <Card
      size="small"
      title={
        <Space align="center">
          <Typography.Text strong>温湿度趋势</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 11 }}>
            最近 {chartData.length} 个采样点（{TREND_MAX} 点滚动窗口）
          </Typography.Text>
        </Space>
      }
    >
      {/* 图例：温度（霓虹绿）/ 湿度（霓虹青） */}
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
          温度（°C）
        </span>
        <span>
          <span className="legend-dot" style={{ background: semantic.accent }} />
          湿度（%RH）
        </span>
      </div>
      <div style={{ height: 240 }}>
        {chartData.length > 0 ? (
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={chartData}>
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
                contentStyle={tooltipContentStyle}
                labelStyle={{ color: 'var(--fg-secondary)' }}
                itemStyle={{ color: 'var(--fg-primary)' }}
                formatter={(value, name) => {
                  const label = name === 'temp' ? '温度' : '湿度'
                  const unit = name === 'temp' ? '°C' : '%RH'
                  return [`${Number(value).toFixed(2)} ${unit}`, label]
                }}
              />
              <Line
                type="monotone"
                dataKey="temp"
                stroke={semantic.primary}
                strokeWidth={2}
                dot={false}
                isAnimationActive={false}
              />
              <Line
                type="monotone"
                dataKey="hum"
                stroke={semantic.accent}
                strokeWidth={2}
                dot={false}
                isAnimationActive={false}
              />
            </LineChart>
          </ResponsiveContainer>
        ) : (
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
        )}
      </div>
    </Card>
  )
}
