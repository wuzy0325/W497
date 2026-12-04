// W497 CDP 设备信息卡片（CalibratorPage Row 1）
//
// 展示设备 ID、连接状态、软件版本、传感器类型、精度、校准日期、量程、
// 当前波特率与原始读数。卡片右上角提供「刷新」按钮，触发 store.refresh 全量拉取。
//
// 设计：
//   - 自包含数据订阅（deviceInfo / range / measurement / loading），
//     父组件仅需传入 deviceId；
//   - 连接状态从 deviceStore 派生，与设备列表保持单一信息源；
//   - 原始读数与实时压力卡片共用 formatRawValue，保证两处展示一致。

import { Button, Card, Descriptions, Space, Tag, Typography } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { useCDPStore } from '@/stores/cdpStore'
import { useDeviceStore } from '@/stores/deviceStore'
import { formatRawValue, isMockDevice, sensorTypeLabel } from './calibratorUtils'

interface Props {
  /** CDP 设备 ID（来自 settingsStore.cdpDeviceId） */
  deviceId: string
}

/** CDP 设备信息卡片：展示设备元数据 + 手动刷新入口。 */
export function CDPDeviceInfoCard({ deviceId }: Props): JSX.Element {
  // 按需订阅 cdpStore 字段，避免无关重渲染
  const deviceInfo = useCDPStore((s) => s.deviceInfo)
  const range = useCDPStore((s) => s.range)
  const measurement = useCDPStore((s) => s.measurement)
  const loading = useCDPStore((s) => s.loading)
  const refresh = useCDPStore((s) => s.refresh)
  // 连接状态：从 deviceStore 列表中按 ID 查找，缺失时回退 disconnected
  const deviceStatus = useDeviceStore(
    (s) => s.list.find((d) => d.id === deviceId)?.status ?? 'disconnected'
  )
  // 数据来源：依据软件版本判定 mock / 真实（mock 模式固定返回 "MOCK-v1.0"）
  const isMock = deviceInfo ? isMockDevice(deviceInfo) : null

  return (
    <Card
      size="small"
      title={
        <Space align="center">
          <Typography.Text strong>压力校验仪</Typography.Text>
          <Tag color="cyan">{deviceId}</Tag>
          <Tag color={deviceStatus === 'online' ? 'success' : 'default'}>{deviceStatus}</Tag>
          {isMock !== null && (
            <Tag
              color={isMock ? 'warning' : 'processing'}
              title={
                isMock
                  ? '当前为模拟驱动，数据非真实硬件测量（软件版本显示 MOCK-v1.0）'
                  : '当前为真实硬件驱动，数据来自实际压力校验仪'
              }
            >
              {isMock ? '模拟数据' : '真实设备'}
            </Tag>
          )}
        </Space>
      }
      extra={
        <Button size="small" icon={<ReloadOutlined />} loading={loading} onClick={() => void refresh(deviceId)}>
          刷新
        </Button>
      }
    >
      <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3, lg: 4 }}>
        <Descriptions.Item label="软件版本">{deviceInfo?.softwareVersion || '--'}</Descriptions.Item>
        <Descriptions.Item label="传感器类型">
          {deviceInfo ? sensorTypeLabel[deviceInfo.sensorType] : '--'}
        </Descriptions.Item>
        <Descriptions.Item label="精度等级">{deviceInfo?.accuracy || '--'}</Descriptions.Item>
        <Descriptions.Item label="校准日期">{deviceInfo?.calibrationDate || '--'}</Descriptions.Item>
        <Descriptions.Item label="量程下限">{range?.minValue || '--'}</Descriptions.Item>
        <Descriptions.Item label="量程上限">{range?.maxValue || '--'}</Descriptions.Item>
        <Descriptions.Item label="当前波特率">{deviceInfo?.baudRate ?? '--'}</Descriptions.Item>
        <Descriptions.Item label="原始读数">{formatRawValue(measurement)}</Descriptions.Item>
      </Descriptions>
    </Card>
  )
}
