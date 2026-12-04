// W497 布点画面（UI-Design §4.3，FR-AUTO-02/03）
//
// 提供测试点位的可视化设计与编辑。当前实现为列表+图谱并列：
//   - 左侧：点位列表（角度、状态）
//   - 右侧：水平极坐标示意（仅正向）
//
// 视觉：点位圆点采用霓虹语义色（通过绿 / 失败红 / 运行琥珀 / 跳过灰 / 待测青），
// 运行中的点位带同色霓虹辉光；半圆示意图的网格 / 连线 / 圆环 / 文字随明暗主题切换。
import { Card, Col, Input, List, Row, Space, Tag, Typography } from 'antd'
import { useMemo, useState } from 'react'
import { useTaskStore, type TaskPointResult } from '@/stores/taskStore'
import { useThemeStore } from '@/stores/themeStore'
import { chartColors, semantic, withAlpha } from '@/theme/colors'

export function PointsPage(): JSX.Element {
  const progress = useTaskStore((s) => s.progress)
  const [draft, setDraft] = useState('0,15,30,45,60')

  // 优先展示后端实时点位结果，否则显示草稿
  const points: TaskPointResult[] = useMemo(() => {
    if (progress?.points && progress.points.length > 0) return progress.points
    return draft
      .split(',')
      .map((s) => Number(s.trim()))
      .filter((n) => Number.isFinite(n) && n >= 0)
      .map<TaskPointResult>((angle) => ({ angle, status: 'pending' }))
  }, [progress?.points, draft])

  const maxAngle = Math.max(90, ...points.map((p) => p.angle))

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Typography.Title level={4} style={{ marginTop: 0 }}>布点画面</Typography.Title>
        <Typography.Paragraph type="secondary">
          预览或编辑测试点位（仅正向，角度 ≥ 0°，FR-MOT-02 / FR-AUTO-02）。
          运行任务时此处展示后端推送的实时状态；空闲时使用下方草稿区。
        </Typography.Paragraph>
      </Col>

      <Col span={10}>
        <Card title={`点位列表（${points.length}）`} size="small">
          {!progress && (
            <Input
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              placeholder="逗号分隔的角度，例如 0,15,30,45,60"
              style={{ marginBottom: 12 }}
            />
          )}
          <List<TaskPointResult>
            size="small"
            dataSource={points}
            renderItem={(p, idx) => (
              <List.Item>
                <Space>
                  <span style={{ width: 32, display: 'inline-block' }}>#{idx + 1}</span>
                  <b>{p.angle}°</b>
                  <Tag color={statusColor(p.status)}>{p.status ?? 'pending'}</Tag>
                  {typeof p.vCalc === 'number' && (
                    <Typography.Text type="secondary">{p.vCalc.toFixed(2)} m/s</Typography.Text>
                  )}
                </Space>
              </List.Item>
            )}
          />
        </Card>
      </Col>

      <Col span={14}>
        <Card title="点位示意图（正向半圆）" size="small">
          <SemiCircleDiagram points={points} maxAngle={maxAngle} />
        </Card>
      </Col>
    </Row>
  )
}

/** AntD Tag 语义色映射（透传给 antd 内置色板） */
function statusColor(status?: TaskPointResult['status']): string {
  switch (status) {
    case 'pass': return 'success'
    case 'fail': return 'error'
    case 'running': return 'processing'
    case 'skip': return 'default'
    default: return 'default'
  }
}

// 简易半圆示意图：右半圆（0° → 180°）渲染各点位
//
// 响应式策略：SVG 用固定 viewBox（640×344），width=100% 自适应容器宽度。
// 这样在大容器（14 列 ≈ 800px+）下能充分利用空间，在小容器下也能等比缩放。
// 字号会随缩放等比例变化，但 10px 在 640 基准下缩放后仍可读。
function SemiCircleDiagram({
  points,
  maxAngle
}: {
  points: TaskPointResult[]
  maxAngle: number
}): JSX.Element {
  // 读取当前主题模式：SVG 属性需用十六进制，不能用 CSS 变量
  const mode = useThemeStore((s) => s.mode)
  // viewBox 基准尺寸：较 320 翻倍，让缩放后字号与点位更清晰
  const size = 640
  const cx = size / 2
  const cy = size - 32
  const r = size / 2 - 64
  const scale = (deg: number): number => (deg / maxAngle) * Math.PI

  // 网格 / 连线 / 圆环 / 文字颜色随明暗主题切换
  const gridStroke = mode === 'dark' ? chartColors.grid : '#d0d6e0'
  const lineStroke = mode === 'dark' ? chartColors.grid : '#e8ecf2'
  const ringStroke = mode === 'dark' ? '#0c1018' : '#ffffff'
  const textFill = mode === 'dark' ? chartColors.axis : '#9ca8b8'

  return (
    <svg
      width="100%"
      height="auto"
      viewBox={`0 0 ${size} ${size / 2 + 48}`}
      preserveAspectRatio="xMidYMid meet"
      style={{ maxWidth: '100%', display: 'block' }}
    >
      {/* 底线 */}
      <line x1={32} y1={cy} x2={size - 32} y2={cy} stroke={gridStroke} />
      {/* 弧 */}
      <path
        d={`M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}`}
        fill="none"
        stroke={gridStroke}
        strokeDasharray="4 4"
      />
      {points.map((p, idx) => {
        const ang = scale(p.angle)
        // 从右侧（0°）逆时针展开到顶部（90°）再到左侧（180°）
        const x = cx + r * Math.cos(Math.PI - ang)
        const y = cy - r * Math.sin(ang)
        const fill = pointFill(p.status)
        const isRunning = p.status === 'running'
        return (
          <g key={`${idx}-${p.angle}`}>
            <line x1={cx} y1={cy} x2={x} y2={y} stroke={lineStroke} />
            {/* 运行中的点位带同色霓虹辉光并略微放大 */}
            <circle
              cx={x}
              cy={y}
              r={isRunning ? 18 : 16}
              fill={fill}
              stroke={ringStroke}
              strokeWidth={4}
              style={isRunning ? { filter: `drop-shadow(0 0 12px ${withAlpha(fill, 0.9)})` } : undefined}
            />
            <text
              x={x}
              y={y - 24}
              textAnchor="middle"
              fontSize={20}
              fill={textFill}
              style={{ fontFamily: 'var(--font-mono)' }}
            >
              {p.angle}°
            </text>
          </g>
        )
      })}
    </svg>
  )
}

/** 点位圆点霓虹配色：通过绿 / 失败红 / 运行琥珀 / 跳过灰 / 待测青 */
function pointFill(status?: TaskPointResult['status']): string {
  switch (status) {
    case 'pass': return semantic.safe
    case 'fail': return semantic.danger
    case 'running': return semantic.warning
    case 'skip': return semantic.muted
    default: return semantic.accent
  }
}
