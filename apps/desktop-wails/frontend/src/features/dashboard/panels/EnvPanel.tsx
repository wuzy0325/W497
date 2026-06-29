// [A] 环境监测面板（PRD §2.2 + UI §3.A）
import { Card, Col, Row } from 'antd'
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
      <Row gutter={[8, 8]}>
        <Col span={24}>
          <MetricCard label="大气压" value={pressureKpa} unit="kPa" fontSize={22} />
        </Col>
        <Col span={24}>
          <MetricCard label="温度" value={temperature} unit="°C" fontSize={22} />
        </Col>
        <Col span={24}>
          <MetricCard label="湿度" value={humidity} unit="%RH" fontSize={22} />
        </Col>
        <Col span={24}>
          <MetricCard label="ΔP" value={deltaP} unit="Pa" fontSize={22} />
        </Col>
      </Row>
    </Card>
  )
}
