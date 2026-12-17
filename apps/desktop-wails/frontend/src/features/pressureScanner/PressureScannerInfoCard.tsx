// W497 压力扫描阀设备信息卡片子组件
//
// 展示 DAQ-P-1604 元数据（型号/协议/IP/端口/采样周期/压力单位/设备 ID/状态/当前数据来源）。
import { Card, Descriptions, Space, Tag, Typography } from 'antd'
import { useSettingsStore } from '@/stores/settingsStore'
import { useP1604Store } from '@/stores/p1604Store'
import type { DeviceStatus } from '@/stores/deviceStore'

interface PressureScannerInfoCardProps {
  deviceId: string
  status: DeviceStatus | undefined
  /** 当前实际驱动名（"mock" = 模拟数据，其余真实驱动 = 真实设备）。 */
  driver?: string
}

/** 根据当前实际驱动推导数据来源标签（不依赖已保存的自动连接配置）。 */
function sourceTag(driver: string | undefined): { color: string; text: string; title: string } {
  if (driver === 'mock') {
    return {
      color: 'warning',
      text: '模拟数据',
      title: '当前由 mock 驱动提供模拟数据'
    }
  }
  if (driver) {
    return {
      color: 'processing',
      text: '真实设备',
      title: `当前由真实驱动 ${driver} 提供数据`
    }
  }
  return {
    color: 'default',
    text: '未知来源',
    title: '设备尚未注册或驱动来源未知'
  }
}

export function PressureScannerInfoCard({
  deviceId,
  status,
  driver
}: PressureScannerInfoCardProps): JSX.Element {
  const p1604Host = useSettingsStore((s) => s.p1604Host)
  const p1604Port = useSettingsStore((s) => s.p1604Port)
  const p1604SamplePeriodMs = useSettingsStore((s) => s.p1604SamplePeriodMs)
  const p1604Unit = useSettingsStore((s) => s.p1604Unit)
  // 实际压力单位以设备快照为准（连接后由硬件 EU 系数同步），尚无快照时回退配置值
  const snapshotUnit = useP1604Store((s) => s.snapshot?.unit)
  const unit = snapshotUnit || p1604Unit
  const rateHz = p1604SamplePeriodMs > 0 ? 1000 / p1604SamplePeriodMs : 0
  const source = sourceTag(driver)

  return (
    <Card
      size="small"
      title={
        <Space align="center">
          <Typography.Text strong>压力扫描阀（DAQ-P-1604）</Typography.Text>
          <Tag color="cyan">{deviceId}</Tag>
          <Tag color={status === 'online' ? 'success' : 'default'}>{status ?? 'unknown'}</Tag>
          <Tag color={source.color} title={source.title}>
            {source.text}
          </Tag>
        </Space>
      }
    >
      <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3, lg: 4 }}>
        <Descriptions.Item label="型号">DAQ-P-1604</Descriptions.Item>
        <Descriptions.Item label="通信协议">TCP/IP（w1601 长度前缀模式）</Descriptions.Item>
        <Descriptions.Item label="设备 IP">{p1604Host}</Descriptions.Item>
        <Descriptions.Item label="TCP 端口">{p1604Port}</Descriptions.Item>
        <Descriptions.Item label="采样周期">
          {p1604SamplePeriodMs} ms{rateHz > 0 ? `（约 ${rateHz.toFixed(1)} Hz）` : ''}
        </Descriptions.Item>
        <Descriptions.Item label="压力单位（CH1-CH16）">{unit}</Descriptions.Item>
        <Descriptions.Item label="总通道数">18（16 压力 + 大气压 + 大气温）</Descriptions.Item>
        <Descriptions.Item label="设备 ID">{deviceId}</Descriptions.Item>
      </Descriptions>
    </Card>
  )
}
