// [A] 环境监测面板（PRD §2.2 + UI §3.A）
//
// 4 项环境指标垂直均分排列：在等高布局下，每个 MetricCard 撑满 1/4 高度，
// 视觉饱满且与右侧 VelocityPanel 高度对齐。
import { Card } from 'antd'
import { MetricCard } from '@/shared/MetricCard'
import { useMetricStore } from '@/stores/metricStore'
import { useMemo } from 'react'

/**
 * 仅订阅 snapshot 中环境相关字段，避免速度/PID 等无关字段变化触发重渲染。
 */
export function EnvPanel(): JSX.Element {
  const pressure = useMetricStore((s) => s.snapshot.pressure)
  const temperature = useMetricStore((s) => s.snapshot.temperature)
  const humidity = useMetricStore((s) => s.snapshot.humidity)
  const deltaP = useMetricStore((s) => s.snapshot.deltaP)

  // 大气压 Pa → kPa（PRD §2.2）
  const pressureKpa = useMemo(
    () => (typeof pressure === 'number' ? pressure / 1000 : undefined),
    [pressure]
  )

  return (
    <Card title="环境监测" size="small">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 4, height: '100%' }}>
        <MetricCard
          label="大气压"
          value={pressureKpa}
          unit="kPa"
          fontSize={24}
          align="center"
          style={{ flex: 1, height: '100%' }}
        />
        <MetricCard
          label="温度"
          value={temperature}
          unit="°C"
          fontSize={24}
          align="center"
          style={{ flex: 1, height: '100%' }}
        />
        <MetricCard
          label="湿度"
          value={humidity}
          unit="%RH"
          fontSize={24}
          align="center"
          style={{ flex: 1, height: '100%' }}
        />
        <MetricCard
          label="ΔP"
          value={deltaP}
          unit="Pa"
          fontSize={24}
          align="center"
          style={{ flex: 1, height: '100%' }}
        />
      </div>
    </Card>
  )
}
