// [E] 运动控制摘要 + 扫描点位网格（FR-MOT-03/FR-AUTO-09）
//
// 设计说明（Task 16）：
//   - Dashboard 上的 jog 自动选用 motionStore 中当前选中 Profile 的首个启用轴，
//     避免硬编码 "motion-1.axis0"；
//   - 若用户未配置控制器或所选 Profile 无启用轴，则展示 Empty 提示，
//     引导用户前往 /motion 页面完成配置；
//   - jog 调用仍走 testService.jog（DeviceService.Jog），其 deltaDeg 参数语义
//     与 ±10°/±1° 按钮的位移增量完美匹配，无需切换到 motionService.jog（velocity 语义）。
import { Button, Card, Col, Empty, Row, Space, Tooltip, Typography, message } from 'antd'
import { useState } from 'react'
import { useMetricStore } from '@/stores/metricStore'
import { useMotionStore } from '@/stores/motionStore'
import { useTaskStore, type TaskPointResult } from '@/stores/taskStore'
import { jog } from '@/services/testService'
import { formatNumber, pointTone } from '../utils'

export function MotionSummaryPanel(): JSX.Element {
  const angle = useMetricStore((s) => s.snapshot.angle)
  // SubTask 16.1：从 motionStore 读取当前选中 Profile，自动选用首个启用轴
  const profiles = useMotionStore((s) => s.profiles)
  const selectedId = useMotionStore((s) => s.selectedId)
  const [pending, setPending] = useState(false)

  const selectedProfile = profiles.find((p) => p.id === selectedId)
  const firstEnabledAxis = selectedProfile?.axes.find((a) => a.enabled)?.name

  // 点动（FR-MOT-03）。axisId 形如 `${profileId}.${axisName.toLowerCase()}`，
  // 后端 DeviceService.resolveMotion 会剥离 "." 后缀映射到底层设备。
  const handleJog = async (delta: number): Promise<void> => {
    // 双重保护：按钮仅在 firstEnabledAxis 存在时渲染，这里再次校验避免运行时漂移
    if (!selectedId || !firstEnabledAxis) {
      void message.warning('请先在 /motion 页面配置并启用至少一根轴')
      return
    }
    setPending(true)
    try {
      await jog({
        axisId: `${selectedId}.${firstEnabledAxis.toLowerCase()}`,
        deltaDeg: delta
      })
    } catch (err) {
      void message.error(err instanceof Error ? err.message : 'jog 失败')
    } finally {
      setPending(false)
    }
  }

  // jog 步进配置：负向大步、负向小步、正向小步、正向大步
  const jogSteps: { delta: number; label: string; tip: string }[] = [
    { delta: -10, label: '−10°', tip: '后退 10°' },
    { delta: -1, label: '−1°', tip: '后退 1°' },
    { delta: 1, label: '+1°', tip: '前进 1°' },
    { delta: 10, label: '+10°', tip: '前进 10°' }
  ]

  // SubTask 16.3：无 Profile 或无启用轴时，提示用户前往 /motion 页面配置
  if (!selectedProfile || !firstEnabledAxis) {
    return (
      <Card title="运动控制摘要" size="small">
        <Empty
          description="请先在 /motion 页面配置控制器并启用至少一根轴"
          style={{ margin: '8px 0' }}
        />
      </Card>
    )
  }

  return (
    <Card title="运动控制摘要" size="small">
      {/* 当前角度 —— 视觉焦点：大字号 + 霓虹强调色 */}
      <div style={{ display: 'flex', alignItems: 'baseline', gap: 8, marginBottom: 12 }}>
        <span className="metric-label">当前角度</span>
        <span
          className="metric-value metric-value--lg"
          style={{ fontSize: 30, color: 'var(--color-accent)' }}
        >
          {formatNumber(angle)}
          <span style={{ fontSize: 14, marginLeft: 4, color: 'var(--fg-tertiary)' }}>°</span>
        </span>
      </div>

      {/* jog 步进按钮：4 等分铺满，便于在 8 列宽度下点击 */}
      <Row gutter={6}>
        {jogSteps.map((s) => (
          <Col key={s.label} span={6}>
            <Tooltip title={s.tip}>
              <Button
                block
                size="small"
                disabled={pending}
                onClick={() => void handleJog(s.delta)}
              >
                {s.label}
              </Button>
            </Tooltip>
          </Col>
        ))}
      </Row>

      <Typography.Paragraph
        type="secondary"
        style={{ marginTop: 10, fontSize: 11, marginBottom: 0 }}
      >
        注：当前轴 {firstEnabledAxis}（{selectedProfile.name}）。角度范围 ≥ 0°（FR-MOT-02）。多轴/绝对定位见运动控制页。
      </Typography.Paragraph>
    </Card>
  )
}

/** 扫描点位网格（FR-AUTO-09） */
export function ScanPointsGrid(): JSX.Element {
  const points = useTaskStore((s) => s.progress?.points)
  const currentIndex = useTaskStore((s) => s.progress?.currentIndex)

  if (!points || points.length === 0) {
    return (
      <Typography.Text type="secondary">
        任务尚未启动，点位状态将在启动后实时显示。
      </Typography.Text>
    )
  }
  return (
    <Space wrap size={6}>
      {points.map((p: TaskPointResult, idx: number) => {
        const isCurrent = currentIndex === idx
        const tone = pointTone(p.status, isCurrent)
        return (
          <Tooltip
            key={`${idx}-${p.angle}`}
            title={`${p.angle}° · ${p.status ?? 'pending'}${
              typeof p.vCalc === 'number' ? ` · ${p.vCalc.toFixed(2)} m/s` : ''
            }`}
          >
            <div
              style={{
                width: 56,
                padding: '6px 8px',
                borderRadius: 6,
                border: `1px solid ${tone.border}`,
                background: tone.bg,
                color: tone.fg,
                textAlign: 'center',
                fontSize: 12,
                fontWeight: isCurrent ? 700 : 500
              }}
            >
              {p.angle}°
            </div>
          </Tooltip>
        )
      })}
    </Space>
  )
}
