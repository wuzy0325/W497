// W497 设备管理页（UI-Design §4.2，FR-DEV 系列）
//
// 展示所有设备的当前状态。状态来源 deviceStore（由 WebSocket device.status 推送）。
import { Card, Col, Row, Space, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useDeviceStore, type DeviceRow } from '@/stores/deviceStore'

const statusTone: Record<string, string> = {
  online: 'success',
  connecting: 'processing',
  reconnecting: 'warning',
  error: 'error',
  disconnected: 'default'
}

const typeLabel: Record<string, string> = {
  motion: '运动控制器',
  env_sensor: '温湿度计',
  dut: '被测风速设备',
  pressure: '压力传感器',
  inverter: '变频器'
}

export function DevicesPage(): JSX.Element {
  const devices = useDeviceStore((s) => s.list)

  const columns: ColumnsType<DeviceRow> = [
    {
      title: '设备 ID',
      dataIndex: 'id',
      key: 'id'
    },
    {
      title: '类型',
      dataIndex: 'type',
      key: 'type',
      render: (t: string) => typeLabel[t] ?? t
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      render: (s: string) => <Tag color={statusTone[s] ?? 'default'}>{s}</Tag>
    }
  ]

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Space align="center">
          <Typography.Title level={4} style={{ margin: 0 }}>设备管理</Typography.Title>
          <Typography.Text type="secondary">共 {devices.length} 个设备</Typography.Text>
        </Space>
      </Col>
      <Col span={24}>
        <Card size="small">
          <Table<DeviceRow>
            size="small"
            rowKey="id"
            columns={columns}
            dataSource={devices}
            pagination={false}
            locale={{ emptyText: '尚未注册任何设备' }}
          />
        </Card>
      </Col>
    </Row>
  )
}
