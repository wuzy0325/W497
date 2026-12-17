// W497 设备管理页（UI-Design §4.2，FR-DEV 系列）
//
// 展示所有设备的当前状态。状态来源：
//   1. 后端 device.status 事件实时推送（deviceStore）
//   2. 手动"刷新"按钮调用 DeviceService.List 主动拉一遍最新状态
import { Alert, Button, Card, Col, Row, Space, Table, Tag, Typography, message } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { useCallback, useState } from 'react'
import { isWailsReady } from '@/shared/wailsRuntime'
import { useDeviceStore, type DeviceRow } from '@/stores/deviceStore'
import { fetchDeviceRows } from '@/services/deviceService'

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
  inverter: '变频器',
  cdp_calibrator: '压力校验仪',
  pressure_scanner: '压力扫描阀'
}

export function DevicesPage(): JSX.Element {
  const devices = useDeviceStore((s) => s.list)
  const setList = useDeviceStore((s) => s.setList)
  const [loading, setLoading] = useState(false)

  // 手动拉取设备列表（FR-DEV-04 调试路径）
  const handleRefresh = useCallback(async () => {
    if (!isWailsReady()) {
      void message.warning(
        '当前不在 Wails 运行时中，无法读取设备列表。请用 `task dev` 启动桌面应用后重试。'
      )
      return
    }
    setLoading(true)
    try {
      const rows = await fetchDeviceRows()
      setList(rows)
      void message.success(`已刷新 ${rows.length} 个设备`)
    } catch (err) {
      void message.error(`刷新失败：${(err as Error).message}`)
    } finally {
      setLoading(false)
    }
  }, [setList])

  const wailsReady = isWailsReady()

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
    },
    {
      title: '来源',
      dataIndex: 'driver',
      key: 'driver',
      width: 140,
      render: (driver: string | undefined) => {
        if (!driver) return <Tag>未知</Tag>
        if (driver === 'mock') return <Tag>模拟</Tag>
        return <Tag color="blue">真实·{driver === 'plc_inverter' ? 'PLC' : driver}</Tag>
      }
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
      {!wailsReady && (
        <Col span={24}>
          <Alert
            type="warning"
            showIcon
            message="未检测到 Wails 运行时"
            description="当前页面未在 Wails 桌面窗口中运行，设备列表无法从后端读取。请通过 `task dev` 启动桌面应用（或运行构建出的 w497-app.exe）后使用本页面。"
          />
        </Col>
      )}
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
