// W497 PID 实时曲线组件
//
// 设计要点：
//   - 数据来源：metricStore.snapshot 中的 vCalc / vTarget / freq / pidError；
//   - 本地维护 ring buffer（默认 300 点，按 10Hz 推送约保留 30 秒）；
//   - 双 Y 轴：左轴风速（m/s），右轴频率/误差；
//   - useRef 缓冲 + setState 通知，避免每帧创建巨大数组导致重渲染抖动。

import { Button, Card, Space, Tag } from 'antd'
import { useEffect, useRef, useState } from 'react'
import {
  CartesianGrid,
  Legend,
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
import { PID_BUFFER_MAX, PID_CHART_HEIGHT } from './constants'

/** 单个 PID 数据点。 */
export interface PidPoint {
  /** 相对开始时间的秒数（图表 X 轴用，便于阅读）。 */
  t: number
  /** 计算风速（m/s）。 */
  vCalc?: number
  /** 目标风速（m/s）。 */
  vTarget?: number
  /** 变频器频率（Hz）。 */
  freq?: number
  /** PID 误差。 */
  err?: number
}

/**
 * PID 实时曲线组件。
 *
 * 订阅 metricStore 中的相关字段，本地维护环形缓冲，
 * 使用 recharts 渲染双 Y 轴折线图。
 */
export function PidLiveChart(): JSX.Element {
  // 仅订阅相关字段，避免无关字段更新触发重渲
  const vCalc = useMetricStore((s) => s.snapshot.vCalc)
  const vTarget = useMetricStore((s) => s.snapshot.vTarget)
  const freq = useMetricStore((s) => s.snapshot.freq)
  const pidError = useMetricStore((s) => s.snapshot.pidError)
  const ts = useMetricStore((s) => s.snapshot.ts)

  // 本地缓冲，避免每次都重新分配大数组
  const startRef = useRef<number | null>(null)
  const bufferRef = useRef<PidPoint[]>([])
  const [points, setPoints] = useState<PidPoint[]>([])

  // 每次快照更新时间戳变化，就追加一个点
  useEffect(() => {
    if (ts === undefined) return
    if (startRef.current === null) {
      startRef.current = ts
    }
    const t = (ts - startRef.current) / 1000
    const next: PidPoint = {
      t: Number(t.toFixed(2)),
      vCalc,
      vTarget,
      freq,
      err: pidError
    }
    const buf = bufferRef.current
    buf.push(next)
    if (buf.length > PID_BUFFER_MAX) {
      buf.splice(0, buf.length - PID_BUFFER_MAX)
    }
    // 拷贝触发渲染
    setPoints([...buf])
  }, [ts, vCalc, vTarget, freq, pidError])

  /** 清空曲线缓冲并重置起始时间。 */
  const handleReset = (): void => {
    startRef.current = null
    bufferRef.current = []
    setPoints([])
  }

  const mode = useThemeStore((s) => s.mode)
  // SVG 属性需用十六进制，不能用 CSS 变量
  const gridStroke = mode === 'dark' ? chartColors.grid : '#eaecf2'
  const axisFill = mode === 'dark' ? chartColors.axis : '#9ca8b8'

  return (
    <Card
      title="PID 实时曲线（FR-PID-06）"
      size="small"
      extra={
        <Space>
          <Tag color="processing">点数：{points.length}</Tag>
          <Button size="small" onClick={handleReset}>清空曲线</Button>
        </Space>
      }
    >
      <div style={{ width: '100%', height: PID_CHART_HEIGHT }}>
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={points} margin={{ top: 8, right: 24, bottom: 8, left: 0 }}>
            <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
            <XAxis
              dataKey="t"
              type="number"
              domain={['dataMin', 'dataMax']}
              tickFormatter={(v: number) => `${v.toFixed(0)}s`}
              minTickGap={20}
              tick={{ fontSize: 10, fill: axisFill }}
              stroke={gridStroke}
            />
            <YAxis
              yAxisId="v"
              label={{ value: '风速 m/s', angle: -90, position: 'insideLeft' }}
              tick={{ fontSize: 10, fill: axisFill }}
              stroke={gridStroke}
            />
            <YAxis
              yAxisId="f"
              orientation="right"
              label={{ value: '频率 Hz / 误差', angle: 90, position: 'insideRight' }}
              tick={{ fontSize: 10, fill: axisFill }}
              stroke={gridStroke}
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
              formatter={(value, name) => [
                typeof value === 'number' ? value.toFixed(3) : String(value),
                name as string
              ]}
              labelFormatter={(label) =>
                typeof label === 'number' ? `t = ${label}s` : ''
              }
            />
            <Legend />
            {/* 目标风速：虚线琥珀 */}
            <Line
              yAxisId="v"
              type="monotone"
              dataKey="vTarget"
              name="目标 vTarget"
              stroke={chartColors.target}
              strokeDasharray="4 2"
              dot={false}
              isAnimationActive={false}
            />
            {/* 实测风速：实线霓虹绿 */}
            <Line
              yAxisId="v"
              type="monotone"
              dataKey="vCalc"
              name="实测 vCalc"
              stroke={chartColors.calc}
              dot={false}
              isAnimationActive={false}
            />
            {/* 变频器频率：实线青蓝 */}
            <Line
              yAxisId="f"
              type="monotone"
              dataKey="freq"
              name="变频器频率"
              stroke={semantic.accent}
              dot={false}
              isAnimationActive={false}
            />
            {/* PID 误差：实线霓虹红 */}
            <Line
              yAxisId="f"
              type="monotone"
              dataKey="err"
              name="PID 误差"
              stroke={semantic.danger}
              dot={false}
              isAnimationActive={false}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}
