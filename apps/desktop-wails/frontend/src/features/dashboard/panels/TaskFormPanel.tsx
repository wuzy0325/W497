// [F] 自动测试控制：任务表单 + 进度（FR-AUTO-09 等）
import { Button, Card, Col, Form, Input, InputNumber, Progress, Row, Space, Tag, Typography, message } from 'antd'
import { useState } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { useTaskStore, type TaskPointResult } from '@/stores/taskStore'
import { startTask, stopTask } from '@/services/testService'
import {
  TaskFormValues,
  buildStartTaskRequest,
  defaultTaskFormValues,
  formatNumber,
  parsePoints,
  statusColor,
  validatePointsText
} from '../utils'

export function TaskFormPanel(): JSX.Element {
  // 精确订阅，避免 metricStore 高频 update 触发表单重渲
  const progress = useTaskStore((s) => s.progress)
  const settings = useSettingsStore()
  const [busy, setBusy] = useState(false)
  const running = progress?.status === 'running'

  const handleStart = async (values: TaskFormValues): Promise<void> => {
    setBusy(true)
    try {
      const response = await startTask(buildStartTaskRequest(values, settings))
      const points = parsePoints(values.pointsText)
      useTaskStore.getState().updateProgress({
        taskId: response.taskId,
        status: 'running',
        stage: '启动中',
        percent: 0,
        message: '测试任务已提交，等待首帧数据...',
        currentIndex: 0,
        total: points.length,
        targetVelocity: values.targetVelocity,
        taskName: values.name,
        points: points.map<TaskPointResult>((angle) => ({ angle, status: 'pending' }))
      })
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '启动测试失败')
    } finally {
      setBusy(false)
    }
  }

  const handleStop = async (): Promise<void> => {
    setBusy(true)
    try {
      await stopTask()
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '停止失败')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card title="自动测试控制" size="small">
      <Row gutter={[16, 12]}>
        <Col span={14}>
          <Form<TaskFormValues>
            layout="vertical"
            disabled={running}
            initialValues={defaultTaskFormValues}
            onFinish={handleStart}
          >
            <Row gutter={12}>
              <Col span={6}>
                <Form.Item
                  label="任务名称"
                  name="name"
                  rules={[{ required: true, message: '请输入任务名' }]}
                >
                  <Input placeholder="自动测试" />
                </Form.Item>
              </Col>
              <Col span={6}>
                <Form.Item
                  label="操作员"
                  name="operator"
                  rules={[{ required: true, message: '请输入操作员' }]}
                >
                  <Input placeholder="例如：张工" />
                </Form.Item>
              </Col>
              <Col span={6}>
                <Form.Item
                  label="DUT SN"
                  name="dutSn"
                  rules={[{ required: true, message: '请输入 DUT 序列号' }]}
                >
                  <Input placeholder="例如：SN-20260412" />
                </Form.Item>
              </Col>
              <Col span={6}>
                <Form.Item
                  label="目标风速"
                  name="targetVelocity"
                  rules={[{ required: true, message: '请输入目标风速' }]}
                >
                  <InputNumber min={0.1} precision={2} suffix="m/s" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col span={24}>
                <Form.Item
                  label="测试点位（角度，仅正向，逗号分隔）"
                  name="pointsText"
                  rules={[
                    { required: true, message: '请输入测试点位' },
                    { validator: (_, value: string) => validatePointsText(value) }
                  ]}
                >
                  <Input placeholder="例如：0,15,30,45,60" />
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
            <Progress
              percent={Math.round(progress?.percent ?? 0)}
              status={progress?.status === 'failed' ? 'exception' : undefined}
            />
            <Typography.Text>{progress?.message ?? '等待启动测试任务'}</Typography.Text>
            <Typography.Text type="secondary">
              点位 {progress?.currentIndex ?? 0}/{progress?.total ?? 0}，
              角度 {formatNumber(progress?.currentAngle)}°，
              目标风速 {formatNumber(progress?.targetVelocity)} m/s
            </Typography.Text>
            <Typography.Text type="secondary" style={{ fontSize: 11 }}>
              阈值来自系统设置：ε={settings.stableEps} m/s，保持 {settings.stableKeepS}s，
              超时 {settings.stableTimeoutS}s，采样窗 {settings.sampleWindowS}s，r={settings.radiusM}m
            </Typography.Text>
          </Space>
        </Col>
      </Row>
    </Card>
  )
}
