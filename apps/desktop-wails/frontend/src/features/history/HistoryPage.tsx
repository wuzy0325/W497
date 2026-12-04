// W497 历史记录页
//
// 职责：
//   1. 查询任务列表，支持按 operator / dutSn / passed 过滤
//   2. 行内"详情"展开点位结果
//   3. "导出 Excel"按钮触发 ReportService.ExportTask
//
// 设计要点：
//   - 仅做 UI 编排与 DTO 展示，所有数据来自 services/reportService
//   - 列表与详情解耦，详情按需懒加载，避免长列表卡顿
import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Button,
  Card,
  Drawer,
  Form,
  Input,
  Select,
  Space,
  Table,
  Tag,
  message
} from 'antd'
import type { ColumnsType } from 'antd/es/table'
import {
  exportTask,
  getTaskDetail,
  listTasks,
  type HistoryQuery,
  type PointResultDTO,
  type TaskDetailDTO,
  type TaskSummaryDTO
} from '@/services/reportService'

// 顶部筛选表单字段
interface FilterFormValues {
  operator?: string
  dutSn?: string
  passed?: '' | 'true' | 'false'
}

export function HistoryPage(): JSX.Element {
  // ===== 列表状态 =====
  const [loading, setLoading] = useState(false)
  const [tasks, setTasks] = useState<TaskSummaryDTO[]>([])
  const [filter, setFilter] = useState<HistoryQuery>({})

  // ===== 详情抽屉状态 =====
  const [detailOpen, setDetailOpen] = useState(false)
  const [detailLoading, setDetailLoading] = useState(false)
  const [detail, setDetail] = useState<TaskDetailDTO | null>(null)

  // ===== 导出按钮 loading =====
  const [exportingId, setExportingId] = useState<string | null>(null)

  // 拉取列表（包装 try/catch 与 loading）
  const reload = useCallback(
    async (q: HistoryQuery) => {
      setLoading(true)
      try {
        const list = await listTasks(q)
        setTasks(list)
      } catch (err) {
        message.error(`加载历史任务失败：${(err as Error).message}`)
      } finally {
        setLoading(false)
      }
    },
    []
  )

  // 首次挂载与筛选条件变化触发刷新
  useEffect(() => {
    void reload(filter)
  }, [filter, reload])

  // 提交筛选表单
  const handleSearch = (values: FilterFormValues) => {
    setFilter({
      operator: values.operator?.trim() ?? '',
      dutSn: values.dutSn?.trim() ?? '',
      passed: values.passed ?? ''
    })
  }

  // 打开详情
  const handleOpenDetail = useCallback(
    async (taskID: string) => {
      setDetail(null)
      setDetailOpen(true)
      setDetailLoading(true)
      try {
        const d = await getTaskDetail(taskID)
        setDetail(d)
      } catch (err) {
        message.error(`加载任务详情失败：${(err as Error).message}`)
      } finally {
        setDetailLoading(false)
      }
    },
    []
  )

  // 导出 Excel
  const handleExport = useCallback(
    async (taskID: string) => {
      setExportingId(taskID)
      try {
        const res = await exportTask(taskID)
        message.success(`导出成功：${res.outputPath}`)
      } catch (err) {
        message.error(`导出失败：${(err as Error).message}`)
      } finally {
        setExportingId(null)
      }
    },
    []
  )

  const columns = useMemo<ColumnsType<TaskSummaryDTO>>(
    () => [
      { title: '编号', dataIndex: 'code', key: 'code', width: 180, ellipsis: true },
      { title: '任务名', dataIndex: 'name', key: 'name', ellipsis: true },
      { title: '操作员', dataIndex: 'operator', key: 'operator', width: 120 },
      { title: 'DUT SN', dataIndex: 'dutSn', key: 'dutSn', width: 160, ellipsis: true },
      {
        title: '目标风速',
        dataIndex: 'targetVelocity',
        key: 'targetVelocity',
        width: 110,
        render: (v: number) => `${v.toFixed(2)} m/s`
      },
      { title: '点位数', dataIndex: 'pointCount', key: 'pointCount', width: 80 },
      {
        title: '状态',
        dataIndex: 'status',
        key: 'status',
        width: 110,
        render: (s: string) => <Tag color={statusColor(s)}>{s}</Tag>
      },
      {
        title: '结论',
        dataIndex: 'conclusion',
        key: 'conclusion',
        width: 100,
        render: (c: string) => <Tag color={conclusionColor(c)}>{c || '—'}</Tag>
      },
      { title: '创建时间', dataIndex: 'createdAt', key: 'createdAt', width: 200 },
      {
        title: '操作',
        key: 'actions',
        width: 200,
        fixed: 'right',
        render: (_, row) => (
          <Space size="small">
            <Button size="small" onClick={() => void handleOpenDetail(row.id)}>
              详情
            </Button>
            <Button
              size="small"
              type="primary"
              loading={exportingId === row.id}
              onClick={() => void handleExport(row.id)}
            >
              导出 Excel
            </Button>
          </Space>
        )
      }
    ],
    [exportingId, handleExport, handleOpenDetail]
  )

  return (
    <Card title="历史记录" size="small">
      <Form<FilterFormValues>
        layout="inline"
        onFinish={handleSearch}
        initialValues={{ operator: '', dutSn: '', passed: '' }}
        style={{ marginBottom: 12 }}
      >
        <Form.Item name="operator" label="操作员">
          <Input allowClear placeholder="模糊匹配" />
        </Form.Item>
        <Form.Item name="dutSn" label="DUT SN">
          <Input allowClear placeholder="模糊匹配" />
        </Form.Item>
        <Form.Item name="passed" label="合格状态">
          <Select
            style={{ width: 140 }}
            options={[
              { value: '', label: '全部' },
              { value: 'true', label: '合格' },
              { value: 'false', label: '不合格' }
            ]}
          />
        </Form.Item>
        <Form.Item>
          <Space>
            <Button type="primary" htmlType="submit">
              查询
            </Button>
            <Button onClick={() => void reload(filter)}>刷新</Button>
          </Space>
        </Form.Item>
      </Form>

      <Table<TaskSummaryDTO>
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={tasks}
        columns={columns}
        scroll={{ x: 1200 }}
        pagination={{ pageSize: 20, showSizeChanger: true }}
      />

      <Drawer
        title={detail ? `任务详情：${detail.summary.code}` : '任务详情'}
        width={760}
        open={detailOpen}
        onClose={() => setDetailOpen(false)}
        destroyOnClose
      >
        {detail ? (
          <DetailContent detail={detail} loading={detailLoading} />
        ) : (
          <div>{detailLoading ? '加载中…' : '暂无数据'}</div>
        )}
      </Drawer>
    </Card>
  )
}

// ====== 详情抽屉内容（独立组件，便于复用与测试） ======

function DetailContent({
  detail,
  loading
}: {
  detail: TaskDetailDTO
  loading: boolean
}): JSX.Element {
  const pointColumns: ColumnsType<PointResultDTO> = [
    { title: '#', dataIndex: 'pointIndex', key: 'pointIndex', width: 50 },
    {
      title: '角度',
      dataIndex: 'angleDeg',
      key: 'angleDeg',
      width: 90,
      render: (v: number) => `${v.toFixed(2)}°`
    },
    {
      title: 'VCalc 均值',
      dataIndex: 'vCalcAvg',
      key: 'vCalcAvg',
      width: 110,
      render: (v: number) => `${v.toFixed(3)}`
    },
    {
      title: 'VDUT 均值',
      dataIndex: 'vDUTAvg',
      key: 'vDUTAvg',
      width: 110,
      render: (v: number) => `${v.toFixed(3)}`
    },
    {
      title: '绝对偏差',
      dataIndex: 'devAbs',
      key: 'devAbs',
      width: 100,
      render: (v: number) => v.toFixed(3)
    },
    {
      title: '标准差',
      dataIndex: 'stddev',
      key: 'stddev',
      width: 100,
      render: (v: number) => v.toFixed(3)
    },
    { title: '采样数', dataIndex: 'sampleCount', key: 'sampleCount', width: 80 },
    {
      title: '稳态',
      dataIndex: 'stableState',
      key: 'stableState',
      width: 90
    },
    {
      title: '合格',
      dataIndex: 'passed',
      key: 'passed',
      width: 80,
      render: (b: boolean) => (
        <Tag color={b ? 'success' : 'error'}>{b ? '合格' : '不合格'}</Tag>
      )
    }
  ]

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Card size="small" title="基础信息">
        <p>
          <b>任务编号：</b>
          {detail.summary.code} &nbsp;&nbsp; <b>名称：</b>
          {detail.summary.name}
        </p>
        <p>
          <b>操作员：</b>
          {detail.summary.operator} &nbsp;&nbsp; <b>DUT：</b>
          {detail.summary.dutSn}
        </p>
        <p>
          <b>目标风速：</b>
          {detail.summary.targetVelocity.toFixed(2)} m/s &nbsp;&nbsp;
          <b>点位数：</b>
          {detail.summary.pointCount}
        </p>
        <p>
          <b>状态：</b>
          <Tag color={statusColor(detail.summary.status)}>{detail.summary.status}</Tag>
          &nbsp;<b>结论：</b>
          <Tag color={conclusionColor(detail.summary.conclusion)}>
            {detail.summary.conclusion || '—'}
          </Tag>
        </p>
        <p>
          <b>创建：</b>
          {detail.summary.createdAt} &nbsp;&nbsp;
          <b>开始：</b>
          {detail.summary.startAt || '—'} &nbsp;&nbsp;
          <b>结束：</b>
          {detail.summary.endAt || '—'}
        </p>
      </Card>

      <Card size="small" title={`点位明细（${detail.points.length}）`}>
        <Table<PointResultDTO>
          size="small"
          loading={loading}
          rowKey="pointIndex"
          dataSource={detail.points}
          columns={pointColumns}
          pagination={false}
          scroll={{ x: 800 }}
        />
      </Card>
    </Space>
  )
}

// ====== 公共工具：状态颜色映射（与项目其它页面 Tag 语义色统一） ======

function statusColor(s: string): string {
  switch (s) {
    case 'completed':
      return 'success'
    case 'running':
      return 'processing'
    case 'paused':
      return 'warning'
    case 'aborted':
      return 'warning'
    case 'failed':
      return 'error'
    default:
      return 'default'
  }
}

function conclusionColor(c: string): string {
  switch (c) {
    case 'pass':
      return 'success'
    case 'fail':
      return 'error'
    default:
      return 'default'
  }
}
