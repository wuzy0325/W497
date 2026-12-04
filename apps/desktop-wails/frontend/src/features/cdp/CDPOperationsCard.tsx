// W497 CDP 操作卡片（CalibratorPage Row 2 右，span=8）
//
// 提供清零 / 取消清零按钮、波特率切换下拉，以及操作说明文字。
// 交互逻辑（Modal.confirm / message / baudSelected 状态）封装在 useCDPOperations。

import { Button, Card, Select, Space, Typography } from 'antd'
import { ThunderboltOutlined, UndoOutlined } from '@ant-design/icons'
import { CDP_BAUD_RATES } from '@/shared/types/cdp'
import { useCDPOperations } from './useCDPOperations'

interface Props {
  /** CDP 设备 ID（来自 settingsStore.cdpDeviceId） */
  deviceId: string
}

/** CDP 操作卡片：清零 / 取消清零 / 波特率切换。 */
export function CDPOperationsCard({ deviceId }: Props): JSX.Element {
  const {
    loading,
    baudSelected,
    handleBaudChange,
    handleZeroClear,
    handleCancelZero
  } = useCDPOperations(deviceId)

  return (
    <Card size="small" title="操作" style={{ height: '100%' }}>
      <Space direction="vertical" style={{ width: '100%' }} size="middle">
        <Space wrap style={{ width: '100%' }}>
          <Button
            type="primary"
            danger
            icon={<ThunderboltOutlined />}
            loading={loading}
            onClick={handleZeroClear}
          >
            清零
          </Button>
          <Button
            icon={<UndoOutlined />}
            loading={loading}
            onClick={handleCancelZero}
          >
            取消清零
          </Button>
        </Space>

        <div>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            波特率切换
          </Typography.Text>
          <Select<number>
            style={{ width: '100%', marginTop: 4 }}
            value={baudSelected}
            onChange={(v) => void handleBaudChange(v)}
            options={CDP_BAUD_RATES.map((b) => ({ value: b, label: `${b} bps` }))}
          />
        </div>

        <Typography.Text type="secondary" style={{ fontSize: 11 }}>
          说明：清零操作会以当前压力为零点偏移；波特率切换需要设备硬件支持。
        </Typography.Text>
      </Space>
    </Card>
  )
}
