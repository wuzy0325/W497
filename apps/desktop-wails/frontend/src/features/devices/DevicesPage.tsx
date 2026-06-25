// W497 设备管理页（占位）
//
// 完整 Tab + 连接配置 + 原始数据将在后续计划补全。
import { Card, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useDeviceStore, type DeviceRow } from '@/stores/deviceStore'

const statusColor: Record<string, string> = {
  online: 'green',
  connecting: 'gold',
  reconnecting: 'gold',
  error: 'red',
  disconnected: 'default'
}

const columns: ColumnsType<DeviceRow> = [
  { title: '设备 ID', dataIndex: 'id' },
  { title: '类型', dataIndex: 'type' },
  {
    title: '状态',
    dataIndex: 'status',
    render: (s: string) => <Tag color={statusColor[s] ?? 'default'}>{s}</Tag>
  }
]

export function DevicesPage() {
  const list = useDeviceStore((s) => s.list)
  return (
    <Card title="设备管理（占位）">
      <Typography.Paragraph type="secondary">
        当前页面用于展示 device.status 事件流；完整 Tab/连接配置/原始数据将在后续计划补全。
      </Typography.Paragraph>
      <Table<DeviceRow>
        rowKey="id"
        columns={columns}
        dataSource={list}
        size="small"
        pagination={false}
      />
    </Card>
  )
}
