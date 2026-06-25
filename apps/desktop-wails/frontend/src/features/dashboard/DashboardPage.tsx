import { useState } from 'react'
import { Button, Card, Col, Progress, Row, Space, Typography, message } from 'antd'
import { MetricCard } from '@/shared/MetricCard'
import { useMetricStore } from '@/stores/metricStore'
import { useTaskStore } from '@/stores/taskStore'
import { startTask, stopTask, type StartTaskRequest } from '@/services/testService'

const defaultRequest: StartTaskRequest = {
  name: 'Mock 自动测试',
  operator: 'operator',
  dutSn: 'DUT-MOCK-001',
  targetVelocity: 5,
  points: [0, 15, 30, 45, 60],
  stableEps: 0.05,
  stableKeepS: 3,
  stableTimeoutS: 30,
  sampleWindowS: 10,
  passThreshold: 0.1,
  radiusM: 0.3,
  pidKp: 3,
  pidKi: 0.5,
  pidKd: 0.1
}

export function DashboardPage() {
  const m = useMetricStore()
  const { progress, running } = useTaskStore()
  const [lastStarted, setLastStarted] = useState<string>()
  const [busy, setBusy] = useState(false)

  async function handleStart() {
    setBusy(true)
    try {
      const resp = await startTask(defaultRequest)
      setLastStarted(`${resp.code} / ${resp.taskId}`)
      message.success('Mock 测试已启动')
    } catch (err) {
      message.error(err instanceof Error ? err.message : '启动测试失败')
    } finally {
      setBusy(false)
    }
  }

  async function handleStop() {
    setBusy(true)
    try {
      await stopTask()
      message.success('已发送停止指令')
    } catch (err) {
      message.error(err instanceof Error ? err.message : '停止测试失败')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Row gutter={[12, 12]}>
      <Col span={6}>
        <Card title="环境监测" size="small">
          <Row gutter={[8, 8]}>
            <Col span={24}>
              <MetricCard label="大气压" value={m.pressure} unit="Pa" fontSize={22} />
            </Col>
            <Col span={24}>
              <MetricCard label="温度" value={m.temperature} unit="°C" fontSize={22} />
            </Col>
            <Col span={24}>
              <MetricCard label="湿度" value={m.humidity} unit="%RH" fontSize={22} />
            </Col>
          </Row>
        </Card>
      </Col>

      <Col span={12}>
        <Card title="实时速度核心区" size="small">
          <Row gutter={12}>
            <Col span={8}>
              <MetricCard label="v_target" value={progress?.targetVelocity ?? m.vTarget} unit="m/s" fontSize={48} />
            </Col>
            <Col span={8}>
              <MetricCard label="v_calc" value={m.vCalc} unit="m/s" fontSize={48} tone="success" />
            </Col>
            <Col span={8}>
              <MetricCard label="v_dut" value={m.vDut} unit="m/s" fontSize={48} />
            </Col>
          </Row>
          <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
            （实时曲线图占位：将在后续接入 ECharts）
          </Typography.Paragraph>
        </Card>
      </Col>

      <Col span={6}>
        <Card title="差压与位移" size="small">
          <Row gutter={[8, 8]}>
            <Col span={24}>
              <MetricCard label="ΔP" value={m.deltaP} unit="Pa" fontSize={22} />
            </Col>
            <Col span={24}>
              <MetricCard label="当前角度" value={m.angle} unit="°" fontSize={22} />
            </Col>
          </Row>
        </Card>
      </Col>

      <Col span={12}>
        <Card title="变频器 / PID" size="small">
          <Row gutter={12}>
            <Col span={8}>
              <MetricCard label="频率" value={m.freq} unit="Hz" fontSize={28} />
            </Col>
            <Col span={8}>
              <MetricCard label="电流" value={m.current} unit="A" fontSize={28} />
            </Col>
            <Col span={8}>
              <MetricCard label="输出" value={m.outputPct} unit="%" fontSize={28} />
            </Col>
          </Row>
        </Card>
      </Col>

      <Col span={12}>
        <Card title="运动控制摘要" size="small">
          <Typography.Paragraph type="secondary">
            当前点位角度：{progress?.currentAngle ?? 0}°，阶段：{progress?.stage ?? '未开始'}
          </Typography.Paragraph>
        </Card>
      </Col>

      <Col span={24}>
        <Card title="自动测试控制" size="small">
          <Space direction="vertical" style={{ width: '100%' }} size="middle">
            <Space>
              <Button type="primary" loading={busy} disabled={running} onClick={handleStart}>
                启动 Mock 测试
              </Button>
              <Button danger loading={busy} disabled={!running} onClick={handleStop}>
                停止测试
              </Button>
            </Space>
            {lastStarted && <Typography.Text>已启动任务：{lastStarted}</Typography.Text>}
            <Progress percent={Math.round(progress?.percent ?? 0)} status={running ? 'active' : 'normal'} />
            <Typography.Text type="secondary">
              状态：{progress?.status ?? 'idle'}，消息：{progress?.message ?? '等待启动'}
            </Typography.Text>
          </Space>
        </Card>
      </Col>
    </Row>
  )
}
