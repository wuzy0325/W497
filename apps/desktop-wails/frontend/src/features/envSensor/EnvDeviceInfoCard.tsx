// W497 温湿度计设备信息卡片子组件
//
// 职责：展示温湿度计元数据（型号 / 协议 / 串口 / 从站 / 波特率 / 数据格式 / ID / 状态），
//   无操作按钮——温湿度计为只读传感器（无 SelfTest / 清零等命令）。
//
// 数据来源：
//   - deviceId / status 由父组件传入（来自 settingsStore / deviceStore）
//   - 串口 / 从站 / 波特率 / 自动连接 直接订阅 settingsStore，避免父组件传递过多 props

import { Card, Descriptions, Space, Tag, Typography } from 'antd'
import { useSettingsStore } from '@/stores/settingsStore'
import type { DeviceStatus } from '@/stores/deviceStore'
import { ENV_DATA_FORMAT, ENV_MODEL } from './types'

/** 设备信息卡片 Props。 */
interface EnvDeviceInfoCardProps {
  /** 温湿度计设备 ID（来自 settings.envDeviceId）。 */
  deviceId: string
  /** 当前连接状态（来自 deviceStore）。 */
  status: DeviceStatus | undefined
}

export function EnvDeviceInfoCard({ deviceId, status }: EnvDeviceInfoCardProps): JSX.Element {
  const envPort = useSettingsStore((s) => s.envPort)
  const envSlaveId = useSettingsStore((s) => s.envSlaveId)
  const envBaudRate = useSettingsStore((s) => s.envBaudRate)
  const envAutoConnect = useSettingsStore((s) => s.envAutoConnect)

  return (
    <Card
      size="small"
      title={
        <Space align="center">
          <Typography.Text strong>温湿度计</Typography.Text>
          <Tag color="cyan">{deviceId}</Tag>
          <Tag color={status === 'online' ? 'success' : 'default'}>
            {status ?? 'unknown'}
          </Tag>
          <Tag
            color={envAutoConnect ? 'processing' : 'warning'}
            title={
              envAutoConnect
                ? '启动时注册真实硬件驱动（Modbus RTU）'
                : '启动时注册 mock 驱动（无硬件联调）'
            }
          >
            {envAutoConnect ? '真实设备' : '模拟数据'}
          </Tag>
        </Space>
      }
    >
      <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3, lg: 4 }}>
        <Descriptions.Item label="型号">{ENV_MODEL}</Descriptions.Item>
        <Descriptions.Item label="通信协议">Modbus RTU</Descriptions.Item>
        <Descriptions.Item label="串口号">{envPort}</Descriptions.Item>
        <Descriptions.Item label="从站地址">{envSlaveId}</Descriptions.Item>
        <Descriptions.Item label="波特率">{envBaudRate} bps</Descriptions.Item>
        <Descriptions.Item label="数据格式">{ENV_DATA_FORMAT}</Descriptions.Item>
        <Descriptions.Item label="设备 ID">{deviceId}</Descriptions.Item>
        <Descriptions.Item label="连接状态">{status ?? 'unknown'}</Descriptions.Item>
      </Descriptions>
    </Card>
  )
}
