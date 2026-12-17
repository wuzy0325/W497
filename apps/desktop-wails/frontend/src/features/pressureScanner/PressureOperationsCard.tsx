// W497 压力扫描阀设备操作卡片
//
// 提供两类协议级操作：
//   - 压力单位切换：v01101 写入 EU 系数（设备数据流压力值按新单位换算）
//   - 零点校准：h 命令对全部 16 路压力通道置零（仅更新设备内存零点，不持久化）
import { Button, Card, Divider, Popconfirm, Select, Space, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { useP1604Store } from '@/stores/p1604Store'
import { P1604_UNITS, type P1604PressureUnit } from '@/shared/types/p1604'

interface PressureOperationsCardProps {
  deviceId: string
}

export function PressureOperationsCard({ deviceId }: PressureOperationsCardProps): JSX.Element {
  const snapshotUnit = useP1604Store((s) => s.snapshot?.unit)
  const loading = useP1604Store((s) => s.loading)
  const zeroCalibrate = useP1604Store((s) => s.zeroCalibrate)
  const setUnit = useP1604Store((s) => s.setUnit)
  const settingsUnit = useSettingsStore((s) => s.p1604Unit)
  const [selectedUnit, setSelectedUnit] = useState<P1604PressureUnit>(
    (snapshotUnit as P1604PressureUnit) || settingsUnit
  )

  // 设备实际单位变化时同步下拉框选项
  useEffect(() => {
    if (snapshotUnit && P1604_UNITS.includes(snapshotUnit as P1604PressureUnit)) {
      setSelectedUnit(snapshotUnit as P1604PressureUnit)
    }
  }, [snapshotUnit])

  const handleSetUnit = async (): Promise<void> => {
    await setUnit(deviceId, selectedUnit)
    const err = useP1604Store.getState().lastError
    if (err) {
      void message.error(`切换压力单位失败：${err}`)
      return
    }
    useSettingsStore.getState().update({ p1604Unit: selectedUnit })
    void message.success(`压力单位已切换为 ${selectedUnit}`)
  }

  const handleZeroCalibrate = async (): Promise<void> => {
    await zeroCalibrate(deviceId)
    const err = useP1604Store.getState().lastError
    if (err) {
      void message.error(`零点校准失败：${err}`)
      return
    }
    void message.success('零点校准完成（h 命令已返回零位系数）')
  }

  return (
    <Card size="small" title="设备操作" style={{ height: '100%' }}>
      <Space direction="vertical" size={8} style={{ width: '100%' }}>
        <div>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            当前设备压力单位：{snapshotUnit ?? '--'}
          </Typography.Text>
        </div>
        <Space wrap>
          <Select<P1604PressureUnit>
            style={{ width: 120 }}
            value={selectedUnit}
            options={P1604_UNITS.map((u) => ({ value: u, label: u }))}
            onChange={(u) => setSelectedUnit(u)}
          />
          <Button type="primary" ghost loading={loading} onClick={() => void handleSetUnit()}>
            应用单位
          </Button>
        </Space>
        <Divider style={{ margin: '4px 0' }} />
        <Popconfirm
          title="确认执行零点校准？"
          description="请确保 16 路压力通道均处于零压状态；当前压力会被写成零点。校准仅更新设备内存零点系数（不写入非易失存储）。"
          okText="确认校零"
          cancelText="取消"
          onConfirm={() => void handleZeroCalibrate()}
        >
          <Button danger loading={loading}>
            零点校准（h）
          </Button>
        </Popconfirm>
      </Space>
    </Card>
  )
}
