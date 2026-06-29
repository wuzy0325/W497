// [E] 运动控制摘要 + 扫描点位网格（FR-MOT-03/FR-AUTO-09）
import { Button, Card, Space, Tooltip, Typography, message } from 'antd'
import { useState } from 'react'
import { useMetricStore } from '@/stores/metricStore'
import { useTaskStore, type TaskPointResult } from '@/stores/taskStore'
import { jog } from '@/services/testService'
import { formatNumber, pointTone } from '../utils'

export function MotionSummaryPanel(): JSX.Element {
  const angle = useMetricStore((s) => s.snapshot.angle)
  const [pending, setPending] = useState(false)

  // 点动（FR-MOT-03）。固定第一根轴；多轴 UI 见 /motion 页面
  const handleJog = async (delta: number): Promise<void> => {
    setPending(true)
    try {
      await jog({ axisId: 'motion-1.axis0', deltaDeg: delta })
    } catch (err) {
      void message.error(err instanceof Error ? err.message : 'jog 失败')
    } finally {
      setPending(false)
    }
  }

  return (
    <Card title="运动控制摘要" size="small">
      <div style={{ marginBottom: 8, fontSize: 12 }}>
        当前角度：<b>{formatNumber(angle)}°</b>
      </div>
      <Space wrap size={4}>
        <Tooltip title="后退 10°">
          <Button size="small" disabled={pending} onClick={() => void handleJog(-10)}>
            -10°
          </Button>
        </Tooltip>
        <Tooltip title="后退 1°">
          <Button size="small" disabled={pending} onClick={() => void handleJog(-1)}>
            -1°
          </Button>
        </Tooltip>
        <Tooltip title="前进 1°">
          <Button size="small" disabled={pending} onClick={() => void handleJog(1)}>
            +1°
          </Button>
        </Tooltip>
        <Tooltip title="前进 10°">
          <Button size="small" disabled={pending} onClick={() => void handleJog(10)}>
            +10°
          </Button>
        </Tooltip>
      </Space>
      <Typography.Paragraph type="secondary" style={{ marginTop: 8, fontSize: 11 }}>
        注：角度范围 ≥ 0°（FR-MOT-02）。多轴/绝对定位见运动控制页。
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
