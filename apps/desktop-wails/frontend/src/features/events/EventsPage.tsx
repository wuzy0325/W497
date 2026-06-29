// W497 事件日志页（UI-Design §4.5，FR-EXC-05）
//
// 两个 Tab：
//   - "实时"：来自 WebSocket event.log 推送（taskStore.events，最多保留 200 条），支持级别过滤 / 清空
//   - "历史"：调用后端 EventService.ListRecent 拉取持久化日志，支持级别 + 关键字过滤 / 刷新
import {
  Button,
  Card,
  Col,
  Empty,
  Input,
  InputNumber,
  Row,
  Segmented,
  Space,
  Table,
  Tabs,
  Tag,
  Typography,
  message
} from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTaskStore, type TaskEvent } from '@/stores/taskStore'
import { listRecentEvents, type EventLogDTO } from '@/services/eventService'

const levelTone: Record<string, string> = {
  info: 'blue',
  warn: 'gold',
  warning: 'gold',
  error: 'red',
  err: 'red'
}

type LevelFilter = 'all' | 'info' | 'warn' | 'error'

export function EventsPage(): JSX.Element {
  return (
    <Tabs
      defaultActiveKey="live"
      items={[
        { key: 'live', label: '实时（WebSocket）', children: <LiveEvents /> },
        { key: 'history', label: '历史（持久化）', children: <HistoryEvents /> }
      ]}
    />
  )
}

// ====== 实时事件流 ======

function LiveEvents(): JSX.Element {
  const events = useTaskStore((s) => s.events)
  const clearEvents = useTaskStore((s) => s.clearEvents)
  const [filter, setFilter] = useState<LevelFilter>('all')

  const visible = useMemo(() => {
    const filtered =
      filter === 'all' ? events : events.filter((e) => matchesLevel(e.level, filter))
    return [...filtered].reverse()
  }, [events, filter])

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
        <Space align="center" wrap>
          <Typography.Title level={4} style={{ margin: 0 }}>
            实时事件流
          </Typography.Title>
          <Typography.Text type="secondary">
            共 {events.length} 条（仅保留最近 200 条）
          </Typography.Text>
          <Segmented<LevelFilter>
            value={filter}
            onChange={(v) => setFilter(v)}
            options={[
              { value: 'all', label: '全部' },
              { value: 'info', label: 'INFO' },
              { value: 'warn', label: 'WARN' },
              { value: 'error', label: 'ERROR' }
            ]}
          />
          <Button size="small" onClick={() => clearEvents()}>
            清空
          </Button>
        </Space>
      </Col>
      <Col span={24}>
        <Card size="small">
          {visible.length === 0 ? (
            <Empty description="暂无事件" />
          ) : (
            <Table<TaskEvent>
              size="small"
              rowKey={(_, idx) => String(idx)}
              columns={columns}
              dataSource={visible}
              pagination={{ pageSize: 50, showSizeChanger: false }}
            />
          )}
        </Card>
      </Col>
    </Row>
  )
}

// ====== 历史持久化事件 ======

function HistoryEvents(): JSX.Element {
  const [loading, setLoading] = useState(false)
  const [records, setRecords] = useState<EventLogDTO[]>([])
  const [level, setLevel] = useState<LevelFilter>('all')
  const [keyword, setKeyword] = useState('')
  const [limit, setLimit] = useState<number>(100)

  // 拉取后端 EventService.ListRecent
  const reload = useCallback(async () => {
    setLoading(true)
    try {
      const list = await listRecentEvents({
        limit,
        level,
        keyword: keyword.trim()
      })
      setRecords(list)
    } catch (err) {
      void message.error(`加载历史事件失败：${(err as Error).message}`)
    } finally {
      setLoading(false)
    }
  }, [keyword, level, limit])

  // 首次进入 Tab 触发一次拉取
  useEffect(() => {
    void reload()
    // 仅在挂载时拉一次；后续依赖筛选条件的"查询"按钮触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const columns: ColumnsType<EventLogDTO> = [
    { title: '时间', dataIndex: 'timestamp', key: 'timestamp', width: 220 },
    {
      title: '级别',
      dataIndex: 'level',
      key: 'level',
      width: 80,
      render: (l: string) => (
        <Tag color={levelTone[(l ?? 'info').toLowerCase()] ?? 'default'}>
          {(l ?? 'INFO').toUpperCase()}
        </Tag>
      )
    },
    { title: '来源', dataIndex: 'source', key: 'source', width: 180, ellipsis: true },
    { title: '消息', dataIndex: 'message', key: 'message' }
  ]

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Space align="center" wrap>
          <Typography.Title level={4} style={{ margin: 0 }}>
            历史事件
          </Typography.Title>
          <Typography.Text type="secondary">共 {records.length} 条</Typography.Text>
          <Segmented<LevelFilter>
            value={level}
            onChange={(v) => setLevel(v)}
            options={[
              { value: 'all', label: '全部' },
              { value: 'info', label: 'INFO' },
              { value: 'warn', label: 'WARN' },
              { value: 'error', label: 'ERROR' }
            ]}
          />
          <Input
            allowClear
            placeholder="按消息关键字过滤"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={() => void reload()}
            style={{ width: 220 }}
          />
          <InputNumber
            min={10}
            max={500}
            step={10}
            value={limit}
            onChange={(v) => setLimit(typeof v === 'number' ? v : 100)}
            addonBefore="条数"
          />
          <Button
            type="primary"
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => void reload()}
          >
            查询
          </Button>
        </Space>
      </Col>
      <Col span={24}>
        <Card size="small">
          {records.length === 0 ? (
            <Empty description={loading ? '加载中…' : '暂无历史事件'} />
          ) : (
            <Table<EventLogDTO>
              size="small"
              rowKey={(_, idx) => String(idx)}
              loading={loading}
              columns={columns}
              dataSource={records}
              pagination={{ pageSize: 50, showSizeChanger: false }}
            />
          )}
        </Card>
      </Col>
    </Row>
  )
}

// 级别匹配；warning 视为 warn
function matchesLevel(level: string | undefined, want: LevelFilter): boolean {
  const lv = (level ?? 'info').toLowerCase()
  switch (want) {
    case 'info':
      return lv === 'info' || lv === ''
    case 'warn':
      return lv === 'warn' || lv === 'warning'
    case 'error':
      return lv === 'error' || lv === 'err'
    default:
      return true
  }
}
