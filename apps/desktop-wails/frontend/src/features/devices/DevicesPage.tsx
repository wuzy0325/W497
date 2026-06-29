// W497 设备管理页（UI-Design §4.2，FR-DEV 系列）
//
// 展示所有设备的当前状态。状态来源：
//   1. 后端 device.status 事件实时推送（deviceStore）
//   2. 手动"刷新"按钮调用 DeviceService.List 主动拉一遍最新状态
import { Button, Card, Col, Row, Space, Table, Tag, Typography, message } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { useCallback, useState } from 'react'
import { useDeviceStore, type DeviceRow, type DeviceStatus } from '@/stores/deviceStore'

interface WailsRuntimeCall {
  ByName: <T>(name: string, ...args: unknown[]) => Promise<T>
}

interface DeviceDTO {
  id: string
  type: string
  status: string
}

// 直接获取 Wails 运行时调用入口（与其它 service 一致）
function runtimeCall(): WailsRuntimeCall {
  const candidates: Array<WailsRuntimeCall | undefined> = [
    (window as { wails?: { Call?: WailsRuntimeCall } }).wails?.Call,
    (window as { _wails?: { Call?: WailsRuntimeCall } })._wails?.Call
  ]
  for (const c of candidates) {
    if (c) return c
  }
  throw new Error('Wails 运行时未就绪')
}

const SVC_DEVICE = 'w497/desktop-wails/adapters/inbound/wails.DeviceService'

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
  const setList = useDeviceStore((s) => s.setList)
  const [loading, setLoading] = useState(false)

  // 手动拉取设备列表（FR-DEV-04 调试路径）
  const handleRefresh = useCallback(async () => {
    setLoading(true)
    try {
      const list = await runtimeCall().ByName<DeviceDTO[]>(`${SVC_DEVICE}.List`)
      setList(
        list.map((d) => ({
          id: d.id,
          type: d.type,
          status: (d.status as DeviceStatus) ?? 'disconnected'
        }))
      )
      void message.success(`已刷新 ${list.length} 个设备`)
    } catch (err) {
      void message.error(`刷新失败：${(err as Error).message}`)
    } finally {
      setLoading(false)
    }
  }, [setList])

  const columns: ColumnsType<DeviceRow> = [
    {
      title: '设备 ID',
      dataIndex: 'id',
      key: 'id',
      width: 220
    },
    {
      title: '类型',
      dataIndex: 'type',
      key: 'type',
      width: 180,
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
          <Typography.Title level={4} style={{ margin: 0 }}>
            设备管理
          </Typography.Title>
          <Typography.Text type="secondary">共 {devices.length} 个设备</Typography.Text>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => void handleRefresh()}
          >
            刷新
          </Button>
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
            locale={{ emptyText: '尚未注册任何设备，点击"刷新"以拉取列表' }}
          />
        </Card>
      </Col>
    </Row>
  )
}
