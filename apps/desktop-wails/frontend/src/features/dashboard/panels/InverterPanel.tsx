// [D] 变频器手/自动切换（FR-INV-04/05）
import { Button, Card, Col, InputNumber, Row, Segmented, Space, Typography, message } from 'antd'
import { useState } from 'react'
import { MetricCard } from '@/shared/MetricCard'
import { useMetricStore } from '@/stores/metricStore'
import { setControlMode, type ControlMode } from '@/services/testService'

export function InverterPanel(): JSX.Element {
  const freq = useMetricStore((s) => s.snapshot.freq)
  const current = useMetricStore((s) => s.snapshot.current)
  const outputPct = useMetricStore((s) => s.snapshot.outputPct)

  const [mode, setMode] = useState<ControlMode>('auto')
  const [manualOutput, setManualOutput] = useState<number>(0)
  const [pending, setPending] = useState(false)

  // 切换 / 下发都走同一份处理：保证 pending 状态正确显示，避免按钮被连点
  const handleModeChange = async (next: ControlMode, output?: number): Promise<void> => {
    setPending(true)
    try {
      await setControlMode(next, next === 'manual' ? output ?? manualOutput : undefined)
      setMode(next)
      void message.success(`已切换到${next === 'auto' ? '自动' : '手动'}模式`)
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '模式切换失败')
    } finally {
      setPending(false)
    }
  }

  return (
    <Card title="变频器控制" size="small">
      {/* 模式切换 + 手动输出输入：用 Row/Col 让 Segmented 在 8 列宽度下占满左侧 */}
      <Row gutter={12} align="middle" style={{ marginBottom: 12 }}>
        <Col flex="auto">
          <Segmented
            block
            disabled={pending}
            options={[
              { label: '自动', value: 'auto' },
              { label: '手动', value: 'manual' }
            ]}
            value={mode}
            onChange={(v) => void handleModeChange(v as ControlMode)}
          />
        </Col>
        {mode === 'manual' && (
          <Col flex="none">
            <Space>
              <InputNumber
                min={0}
                max={50}
                step={0.5}
                precision={2}
                value={manualOutput}
                onChange={(v) => setManualOutput(typeof v === 'number' ? v : 0)}
                suffix="Hz"
                style={{ width: 110 }}
              />
              <Button size="small" loading={pending} onClick={() => void handleModeChange('manual', manualOutput)}>
                下发
              </Button>
            </Space>
          </Col>
        )}
      </Row>
      <Row gutter={12}>
        <Col span={8}>
          <MetricCard label="频率" value={freq} unit="Hz" fontSize={26} />
        </Col>
        <Col span={8}>
          <MetricCard label="电流" value={current} unit="A" fontSize={26} />
        </Col>
        <Col span={8}>
          <MetricCard label="输出" value={outputPct} unit="%" fontSize={26} />
        </Col>
      </Row>
      <Typography.Text type="secondary" style={{ fontSize: 11 }}>
        电流与输出百分比现场 PLC 未提供；显示「—」表示无此数据，不代表 0。
      </Typography.Text>
    </Card>
  )
}
