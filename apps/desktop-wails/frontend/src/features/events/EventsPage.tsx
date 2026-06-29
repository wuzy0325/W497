// W497 事件日志页（UI-Design §4.5，FR-EXC-05）
//
// 展示后端 event.log 推送的实时事件流（INFO / WARN / ERROR）。
import { Card, Col, Empty, Row, Space, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useTaskStore, type TaskEvent } from '@/stores/taskStore'

const levelTone: Record<string, string> = {
  info: 'blue',
  warn: 'gold',
  warning: 'gold',
  error: 'red'
}

export function EventsPage(): JSX.Element {
  const events = useTaskStore((s) => s.events)

  const columns: ColumnsType<TaskEvent> = [
    {
      title: '时间',
      dataIndex: 'time',
      key: 'time',
      width: 200,
      render: (t?: string) => t ?? '—'
    },
    {
      title: '级别',
      dataIndex: 'level',
      key: 'level',
      width: 80,
      render: (l?: string) => (
        <Tag color={levelTone[(l ?? 'info').toLowerCase()] ?? 'default'}>
          {(l ?? 'INFO').toUpperCase()}
        </Tag>
      )
    },
    {
      title: '任务',
      dataIndex: 'taskId',
      key: 'taskId',
      width: 200,
      render: (id?: string) => id ?? '—'
    },
    {
      title: '消息',
      dataIndex: 'message',
      key: 'message'
    }
  ]

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Space align="center">
          <Typography.Title level={4} style={{ margin: 0 }}>事件日志</Typography.Title>
          <Typography.Text type="secondary">共 {events.length} 条（仅保留最近 200 条）</Typography.Text>
        </Space>
      </Col>
      <Col span={24}>
        <Card size="small">
          {events.length === 0 ? (
            <Empty description="暂无事件" />
          ) : (
            <Table<TaskEvent>
              size="small"
              rowKey={(_, idx) => String(idx)}
              columns={columns}
              dataSource={[...events].reverse()}
              pagination={{ pageSize: 50, showSizeChanger: false }}
            />
          )}
        </Card>
      </Col>
    </Row>
  )
}
