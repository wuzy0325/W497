// W497 压力扫描阀单通道卡片子组件
import { Card, Statistic } from 'antd'
import { semantic } from '@/theme/colors'
import { channelTitle, formatValue } from './pressureUtils'

interface PressureChannelCardProps {
  /** 通道下标 0~15（对应 CH1~CH16）。 */
  index: number
  /** 通道当前值（undefined 表示尚无数据）。 */
  value: number | undefined
  /** 通道显示单位。 */
  unit: string
}

export function PressureChannelCard({ index, value, unit }: PressureChannelCardProps): JSX.Element {
  return (
    <Card size="small" styles={{ body: { padding: '8px 12px' } }}>
      <Statistic
        title={channelTitle(index)}
        value={formatValue(value, 3)}
        suffix={unit}
        valueStyle={{
          fontSize: 20,
          fontFamily: 'var(--font-mono)',
          color: semantic.primary,
          fontWeight: 600
        }}
      />
    </Card>
  )
}
