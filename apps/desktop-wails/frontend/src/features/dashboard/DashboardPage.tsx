// W497 主仪表盘页面
//
// 按 UI-Design-v1 §3 的 6 分区布局组织实时指标、设备摘要与自动测试控制。
import { useState } from 'react'
import { Button, Card, Col, Form, Input, InputNumber, message, Progress, Row, Space, Tag, Typography } from 'antd'
import { MetricCard } from '@/shared/MetricCard'
import { useMetricStore } from '@/stores/metricStore'
import { useTaskStore } from '@/stores/taskStore'
import { startTask, stopTask, type StartTaskRequest } from '@/services/testService'

interface TaskFormValues {
  name: string
  operator: string
  dutSn: string
  targetVelocity: number
  pointsText: string
  passThreshold: number
}

const defaultTaskFormValues: TaskFormValues = {
  name: '自动测试',
  operator: '',
  dutSn: '',
  targetVelocity: 12,
  pointsText: '0,15,30',
  passThreshold: 0.2
}

export function DashboardPage() {
  const m = useMetricStore()
  const task = useTaskStore()
  const [busy, setBusy] = useState(false)
  const progress = task.progress
  const running = progress?.status === 'running'

  const handleStart = async (values: TaskFormValues) => {
    setBusy(true)
    try {
      const response = await startTask(buildStartTaskRequest(values))
      useTaskStore.getState().updateProgress({
        taskId: response.taskId,
        status: 'running',
        stage: '启动中',
        percent: 0,
        message: '测试任务已提交，等待首帧数据...',
        currentIndex: 0,
        total: parsePoints(values.pointsText).length,
        targetVelocity: values.targetVelocity
      })
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '启动测试失败')
    } finally {
      setBusy(false)
    }
  }

  const handleStop = async () => {
    setBusy(true)
    try {
      await stopTask()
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
              <MetricCard label="v_target" value={m.vTarget} unit="m/s" fontSize={48} />
            </Col>
            <Col span={8}>
              <MetricCard label="v_calc" value={m.vCalc} unit="m/s" fontSize={48} tone="success" />
            </Col>
            <Col span={8}>
              <MetricCard label="v_dut" value={m.vDut} unit="m/s" fontSize={48} />
            </Col>
          </Row>
          <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
            （实时曲线图占位：将在下一计划接入 ECharts）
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
        <Card title="变频器 / PID（占位）" size="small">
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
        <Card title="运动控制摘要（占位）" size="small">
          <Typography.Paragraph type="secondary">
            jog/绝对定位按钮 与 软件急停 将在下一计划接入 DeviceService.MoveTo / EmergencyStop。
          </Typography.Paragraph>
        </Card>
      </Col>

      <Col span={24}>
        <Card title="自动测试控制" size="small">
          <Row gutter={[16, 12]}>
            <Col span={14}>
              <Form<TaskFormValues>
                layout="vertical"
                initialValues={defaultTaskFormValues}
                onFinish={handleStart}
              >
                <Row gutter={12}>
                  <Col span={6}>
                    <Form.Item label="任务名称" name="name">
                      <Input placeholder="自动测试" />
                    </Form.Item>
                  </Col>
                  <Col span={6}>
                    <Form.Item label="操作员" name="operator">
                      <Input placeholder="请输入操作员" />
                    </Form.Item>
                  </Col>
                  <Col span={6}>
                    <Form.Item label="DUT SN" name="dutSn">
                      <Input placeholder="请输入 DUT 序列号" />
                    </Form.Item>
                  </Col>
                  <Col span={6}>
                    <Form.Item label="目标风速" name="targetVelocity">
                      <InputNumber min={0.1} precision={2} suffix="m/s" style={{ width: '100%' }} />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item label="测试点位" name="pointsText" rules={[
                      { required: true, message: '请输入测试点位' },
                      {
                        validator: (_, value: string) => {
                          if (!value) return Promise.resolve()
                          const parts = value.split(',')
                          for (let i = 0; i < parts.length; i++) {
                            const trimmed = parts[i].trim()
                            if (trimmed === '') {
                              return Promise.reject(new Error(`第 ${i + 1} 项为空`))
                            }
                            const num = Number(trimmed)
                            if (!Number.isFinite(num)) {
                              return Promise.reject(new Error(`"${trimmed}" 不是有效数字`))
                            }
                            if (num < 0) {
                              return Promise.reject(new Error(`不允许负数：${trimmed}`))
                            }
                          }
                          return Promise.resolve()
                        }
                      }
                    ]}>
                      <Input placeholder="例如：0,15,30" />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item label="合格阈值" name="passThreshold">
                      <InputNumber min={0.01} precision={3} suffix="m/s" style={{ width: '100%' }} />
                    </Form.Item>
                  </Col>
                </Row>
                <Space>
                  <Button type="primary" htmlType="submit" disabled={busy || running}>
                    开始测试
                  </Button>
                  <Button danger onClick={handleStop} loading={busy} disabled={!running}>
                    停止测试
                  </Button>
                </Space>
              </Form>
            </Col>
            <Col span={10}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space>
                  <Tag color={statusColor(progress?.status)}>{progress?.status ?? 'idle'}</Tag>
                  <Tag>{progress?.stage ?? '未开始'}</Tag>
                </Space>
                <Progress percent={Math.round(progress?.percent ?? 0)} status={progress?.status === 'failed' ? 'exception' : undefined} />
                <Typography.Text>{progress?.message ?? '等待启动测试任务'}</Typography.Text>
                <Typography.Text type="secondary">
                  点位 {progress?.currentIndex ?? 0}/{progress?.total ?? 0}，角度 {formatNumber(progress?.currentAngle)}°，目标风速 {formatNumber(progress?.targetVelocity)} m/s
                </Typography.Text>
              </Space>
            </Col>
          </Row>
        </Card>
      </Col>
    </Row>
  )
}

function buildStartTaskRequest(values: TaskFormValues): StartTaskRequest {
  return {
    name: values.name,
    operator: values.operator,
    dutSn: values.dutSn,
    targetVelocity: values.targetVelocity,
    points: parsePoints(values.pointsText),
    stableEps: 0.2,
    stableKeepS: 3,
    stableTimeoutS: 30,
    sampleWindowS: 10,
    passThreshold: values.passThreshold,
    radiusM: 0.001,
    pidKp: 3,
    pidKi: 0.5,
    pidKd: 0.1
  }
}

function parsePoints(text: string): number[] {
  return text
    .split(',')
    .map((item) => Number(item.trim()))
    .filter((item) => Number.isFinite(item))
}

function statusColor(status?: string): string {
  if (status === 'running') return 'processing'
  if (status === 'completed') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'stopped') return 'warning'
  return 'default'
}

function formatNumber(value?: number): string {
  return typeof value === 'number' ? value.toFixed(2) : '—'
}
