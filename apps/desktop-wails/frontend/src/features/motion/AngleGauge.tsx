// W497 单轴圆形角度仪表盘（UI-Design §4.3）
//
// 设计意图：
//   - 在 AxisCard 的位置读数区嵌入小型圆形仪表盘，让操作员一眼看到
//     当前轴的角度位置，无需在大字号数字与 mentally 推算角度方位；
//   - 仅旋转轴（ROTARY）显示仪表盘，直线轴（LINEAR）不显示（直线位移
//     用圆形可视化无意义）；
//   - 仪表盘用 SVG 绘制：360° 刻度环 + 当前角度指针 + 中心数字。
//
// 视觉：
//   - 网格 / 刻度颜色随明暗主题切换（SVG 属性需用十六进制，不能用 CSS 变量）；
//   - 当前指针用霓虹青（accent），辉光同色；
//   - 0° 在右、90° 在上、180° 在左、270° 在下（标准数学方向）。

import { useThemeStore } from '@/stores/themeStore'
import { chartColors, semantic, withAlpha } from '@/theme/colors'

interface AngleGaugeProps {
  /** 当前角度（°）。 */
  angle: number
  /** 仪表盘直径（px）。 */
  size?: number
}

/** 圆形角度仪表盘：360° 刻度环 + 当前角度指针 + 中心数字。 */
export function AngleGauge({ angle, size = 80 }: AngleGaugeProps): JSX.Element {
  const mode = useThemeStore((s) => s.mode)
  const cx = size / 2
  const cy = size / 2
  const r = size / 2 - 8

  // 网格 / 刻度颜色随主题切换
  const ringStroke = mode === 'dark' ? chartColors.grid : '#d0d6e0'
  const tickStroke = mode === 'dark' ? chartColors.axis : '#9ca8b8'
  const textFill = mode === 'dark' ? chartColors.axis : '#5c6b80'
  const accent = semantic.accent

  // 角度归一化到 [0, 360)
  const normalized = ((angle % 360) + 360) % 360
  // 指针终点：0° 在右，逆时针递增；SVG y 轴向下，故 sin 取负
  const rad = (normalized * Math.PI) / 180
  const pointerX = cx + r * 0.78 * Math.cos(rad)
  const pointerY = cy - r * 0.78 * Math.sin(rad)

  // 4 个主刻度（0/90/180/270）位置
  const mainTicks = [0, 90, 180, 270].map((deg) => {
    const r2 = (deg * Math.PI) / 180
    return {
      x1: cx + (r - 4) * Math.cos(r2),
      y1: cy - (r - 4) * Math.sin(r2),
      x2: cx + r * Math.cos(r2),
      y2: cy - r * Math.sin(r2)
    }
  })

  return (
    <svg width={size} height={size} style={{ flex: 'none' }}>
      {/* 背景圆环 */}
      <circle cx={cx} cy={cy} r={r} fill="none" stroke={ringStroke} strokeWidth={1} />
      {/* 4 个主刻度 */}
      {mainTicks.map((t, i) => (
        <line
          key={i}
          x1={t.x1}
          y1={t.y1}
          x2={t.x2}
          y2={t.y2}
          stroke={tickStroke}
          strokeWidth={1.5}
        />
      ))}
      {/* 0/90/180/270 标签 */}
      <text x={cx + r + 2} y={cy + 3} fontSize={8} fill={textFill} textAnchor="start">
        0
      </text>
      <text x={cx} y={cy - r - 2} fontSize={8} fill={textFill} textAnchor="middle">
        90
      </text>
      <text x={cx - r - 2} y={cy + 3} fontSize={8} fill={textFill} textAnchor="end">
        180
      </text>
      <text x={cx} y={cy + r + 8} fontSize={8} fill={textFill} textAnchor="middle">
        270
      </text>
      {/* 中心枢轴 */}
      <circle cx={cx} cy={cy} r={2} fill={tickStroke} />
      {/* 当前角度指针：霓虹青 + 同色辉光 */}
      <line
        x1={cx}
        y1={cy}
        x2={pointerX}
        y2={pointerY}
        stroke={accent}
        strokeWidth={2}
        strokeLinecap="round"
        style={{ filter: `drop-shadow(0 0 3px ${withAlpha(accent, 0.8)})` }}
      />
      {/*
        中心数字省略：AxisCard 位置读数区已有 22px 大字号数字显示精确角度，
        仪表盘只需承担"图形化角度方位"职责，避免与朝下指针视觉重叠。
      */}
    </svg>
  )
}
