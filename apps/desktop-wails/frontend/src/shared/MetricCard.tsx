// W497 共享 MetricCard
//
// 大字号指标展示卡片：标签 + 数值 + 单位 + 颜色提示
import { Card, Typography } from 'antd'
import type { PropsWithChildren } from 'react'

interface Props {
  label: string
  value: number | string | undefined
  unit?: string
  fontSize?: number
  /** 数值颜色（达标绿、临界黄、超差红） */
  tone?: 'normal' | 'success' | 'warning' | 'error'
}

const toneColor: Record<NonNullable<Props['tone']>, string> = {
  normal: 'inherit',
  success: '#52c41a',
  warning: '#faad14',
  error: '#ff4d4f'
}

export function MetricCard({
  label,
  value,
  unit,
  fontSize = 32,
  tone = 'normal',
  children
}: PropsWithChildren<Props>) {
  const display =
    value === undefined ? '—' : typeof value === 'number' ? formatNumber(value) : value
  return (
    <Card size="small" variant="borderless">
      <Typography.Text type="secondary">{label}</Typography.Text>
      <div
        style={{
          fontFamily: 'Roboto Mono, Consolas, monospace',
          fontSize,
          fontWeight: 600,
          color: toneColor[tone],
          lineHeight: 1.2,
          marginTop: 8
        }}
      >
        {display}
        {unit && (
          <span style={{ fontSize: fontSize * 0.5, marginLeft: 4, opacity: 0.7 }}>{unit}</span>
        )}
      </div>
      {children}
    </Card>
  )
}

function formatNumber(v: number): string {
  if (Math.abs(v) >= 1000) return v.toFixed(0)
  if (Math.abs(v) >= 10) return v.toFixed(2)
  return v.toFixed(3)
}
