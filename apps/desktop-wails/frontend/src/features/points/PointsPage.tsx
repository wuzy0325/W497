// W497 布点画面（UI-Design §4.3，FR-AUTO-02/03）
//
// 提供测试点位的可视化设计与编辑。当前实现为列表+图谱并列：
//   - 左侧：点位列表（角度、状态）
//   - 右侧：水平极坐标示意（仅正向）
import { Card, Col, Input, List, Row, Space, Tag, Typography } from 'antd'
import { useMemo, useState } from 'react'
import { useTaskStore, type TaskPointResult } from '@/stores/taskStore'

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
function SemiCircleDiagram({
  points,
  maxAngle
}: {
  points: TaskPointResult[]
  maxAngle: number
}): JSX.Element {
  const size = 320
  const cx = size / 2
  const cy = size - 16
  const r = size / 2 - 32
  const scale = (deg: number): number => (deg / maxAngle) * Math.PI

  return (
    <svg width={size} height={size / 2 + 24}>
      {/* 底线 */}
      <line x1={16} y1={cy} x2={size - 16} y2={cy} stroke="#d9d9d9" />
      {/* 弧 */}
      <path
        d={`M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}`}
        fill="none"
        stroke="#d9d9d9"
        strokeDasharray="4 4"
      />
      {points.map((p, idx) => {
        const ang = scale(p.angle)
        // 从右侧（0°）逆时针展开到顶部（90°）再到左侧（180°）
        const x = cx + r * Math.cos(Math.PI - ang)
        const y = cy - r * Math.sin(ang)
        const fill = pointFill(p.status)
        return (
          <g key={`${idx}-${p.angle}`}>
            <line x1={cx} y1={cy} x2={x} y2={y} stroke="#f0f0f0" />
            <circle cx={x} cy={y} r={8} fill={fill} stroke="#fff" strokeWidth={2} />
            <text x={x} y={y - 12} textAnchor="middle" fontSize={10} fill="#595959">
              {p.angle}°
            </text>
          </g>
        )
      })}
    </svg>
  )
}

function pointFill(status?: TaskPointResult['status']): string {
  switch (status) {
    case 'pass': return '#52c41a'
    case 'fail': return '#cf1322'
    case 'running': return '#faad14'
    case 'skip': return '#bfbfbf'
    default: return '#1677ff'
  }
}
