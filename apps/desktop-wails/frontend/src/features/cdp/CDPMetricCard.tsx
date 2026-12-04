// W497 CDP 实时压力值卡片（CalibratorPage Row 2 左，span=16）
//
// 大字号展示归一化为 Pa 的压力值，并附原始读数与归一化说明。
//
// 设计：
//   - 仅订阅 measurement，无 props，自包含；
//   - 数值归一化为 Pa 显示，避免单位混乱；
//   - 等宽字体 + 主强调色霓虹辉光，与全局「Cold Data Monitoring」风格一致。

import { Card, Statistic, Typography } from 'antd'
import { useCDPStore } from '@/stores/cdpStore'
import { semantic } from '@/theme/colors'
import { deriveUnitText, formatPa, formatRawValue } from './calibratorUtils'

/** CDP 实时压力值卡片：大数字展示归一化 Pa 值 + 原始读数说明。 */
export function CDPMetricCard(): JSX.Element {
  // 仅订阅 measurement，避免无关重渲染
  const measurement = useCDPStore((s) => s.measurement)

  // 派生展示值：归一化 Pa 数值 / 单位文本 / 原始读数字符串
  const currentValue = measurement?.valuePa ?? null
  const unitText = deriveUnitText(measurement)
  const rawValueText = formatRawValue(measurement)

  return (
    <Card size="small" title="实时压力值" style={{ height: '100%' }}>
      <Statistic
        title={`归一化压力 ${unitText}`}
        value={formatPa(currentValue)}
        precision={2}
        suffix="Pa"
        valueStyle={{
          fontSize: 48,
          fontFamily: 'var(--font-mono)',
          color: semantic.primary,
          fontWeight: 600
        }}
      />
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        原始读数：{rawValueText} · 归一化为 Pa（KPA×1000 / MPA×1e6）
      </Typography.Text>
    </Card>
  )
}
