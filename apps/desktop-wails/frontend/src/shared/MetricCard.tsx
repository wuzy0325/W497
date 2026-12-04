// W497 共享 MetricCard
//
// 大字号指标展示卡片：标签 + 数值 + 单位 + 颜色提示
// 视觉：等宽字体 + 制表数字 + 语义色辉光（参考 Cold Data Monitoring）
import { Card } from 'antd'
import type { CSSProperties, PropsWithChildren } from 'react'
import { semantic, withAlpha } from '@/theme/colors'

interface Props {
  label: string
  value: number | string | undefined
  unit?: string
  fontSize?: number
  /** 数值语义色（达标绿、临界黄、超差红） */
  tone?: 'normal' | 'success' | 'warning' | 'error'
  /** 显式覆盖数值颜色（十六进制）；用于与图表系列色对齐，优先级高于 tone */
  color?: string
  /** 透传到根 Card 的样式；用于在等高布局下让卡片撑满或均分高度 */
  style?: CSSProperties
  /** 内容垂直对齐方式：默认顶部，可改为居中以适配等高均分布局 */
  align?: 'top' | 'center'
}

/** 语义色调 → 霓虹前景色；normal 沿用主文字色 */
const toneColor: Record<NonNullable<Props['tone']>, string> = {
  normal: 'var(--fg-primary)',
  success: semantic.safe,
  warning: semantic.warning,
  error: semantic.danger
}

export function MetricCard({
  label,
  value,
  unit,
  fontSize = 32,
  tone = 'normal',
  color,
  style,
  align = 'top',
  children
}: PropsWithChildren<Props>) {
  const display =
    value === undefined ? '—' : typeof value === 'number' ? formatNumber(value) : value
  const valueColor = color ?? toneColor[tone]
  // 需要辉光的前景色（仅十六进制可生成同色辉光；CSS 变量无法拆分rgba）
  const glowHex = color ?? (tone !== 'normal' ? toneColor[tone] : null)
  const glow = glowHex && glowHex.startsWith('#') ? `0 0 10px ${withAlpha(glowHex, 0.5)}` : 'none'

  return (
    <Card
      size="small"
      variant="borderless"
      style={style}
      styles={{
        body: {
          padding: align === 'center' ? '8px 14px' : undefined,
          display: 'flex',
          flexDirection: 'column',
          justifyContent: align === 'center' ? 'center' : 'flex-start',
          height: style?.height === '100%' ? '100%' : undefined,
          flex: 1
        }
      }}
    >
      <div className="metric-label">{label}</div>
      <div
        className="metric-value metric-value--lg"
        style={{
          fontSize,
          color: valueColor,
          textShadow: glow,
          marginTop: 6
        }}
      >
        {display}
        {unit && (
          <span
            style={{
              fontSize: Math.max(11, fontSize * 0.42),
              marginLeft: 6,
              color: 'var(--fg-tertiary)',
              textShadow: 'none'
            }}
          >
            {unit}
          </span>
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
