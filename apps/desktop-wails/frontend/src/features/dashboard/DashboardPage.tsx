// W497 主仪表盘页面
//
// 按 UI-Design-v1 §3 的 6 分区布局占位；
// 实际控制按钮、PID 调试面板等将在下一计划「业务用例」补全。
import { Card, Col, Row, Typography } from 'antd'
import { MetricCard } from '@/shared/MetricCard'
import { useMetricStore } from '@/stores/metricStore'

export function DashboardPage() {
  const m = useMetricStore()

  return (
    <Row gutter={[12, 12]}>
      {/* [A] 环境监测区 */}
      <Col span={6}>
        <Card title="环境监测" size="small">
          <Row gutter={[8, 8]}>
            <Col span={24}>
              <MetricCard label="大气压" value={m.pressure} unit="Pa" fontSize={22} />
            </Col>
            <Col span={24}>
              <MetricCard label="温度" value={m.temperature} unit="°C" fontSize={22} />
            </Col>
            <Col span={24}>
              <MetricCard label="湿度" value={m.humidity} unit="%RH" fontSize={22} />
            </Col>
          </Row>
        </Card>
      </Col>

      {/* [B] 实时速度核心区 */}
      <Col span={12}>
        <Card title="实时速度核心区" size="small">
          <Row gutter={12}>
            <Col span={8}>
              <MetricCard label="v_target" value={m.vTarget} unit="m/s" fontSize={48} />
            </Col>
            <Col span={8}>
              <MetricCard label="v_calc" value={m.vCalc} unit="m/s" fontSize={48} tone="success" />
            </Col>
            <Col span={8}>
              <MetricCard label="v_dut" value={m.vDut} unit="m/s" fontSize={48} />
            </Col>
          </Row>
          <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
            （实时曲线图占位：将在下一计划接入 ECharts）
          </Typography.Paragraph>
        </Card>
      </Col>

      {/* [C] 差压与位移区 */}
      <Col span={6}>
        <Card title="差压与位移" size="small">
          <Row gutter={[8, 8]}>
            <Col span={24}>
              <MetricCard label="ΔP" value={m.deltaP} unit="Pa" fontSize={22} />
            </Col>
            <Col span={24}>
              <MetricCard label="当前角度" value={m.angle} unit="°" fontSize={22} />
            </Col>
          </Row>
        </Card>
      </Col>

      {/* [D] 变频器/PID */}
      <Col span={12}>
        <Card title="变频器 / PID（占位）" size="small">
          <Row gutter={12}>
            <Col span={8}>
              <MetricCard label="频率" value={m.freq} unit="Hz" fontSize={28} />
            </Col>
            <Col span={8}>
              <MetricCard label="电流" value={m.current} unit="A" fontSize={28} />
            </Col>
            <Col span={8}>
              <MetricCard label="输出" value={m.outputPct} unit="%" fontSize={28} />
            </Col>
          </Row>
        </Card>
      </Col>

      {/* [E] 运动控制摘要 */}
      <Col span={12}>
        <Card title="运动控制摘要（占位）" size="small">
          <Typography.Paragraph type="secondary">
            jog/绝对定位按钮 与 软件急停 将在下一计划接入 DeviceService.MoveTo / EmergencyStop。
          </Typography.Paragraph>
        </Card>
      </Col>

      {/* [F] 自动测试控制区 */}
      <Col span={24}>
        <Card title="自动测试控制（占位）" size="small">
          <Typography.Paragraph type="secondary">
            任务信息表单 + 点位表 + 开始/暂停/继续/停止/急停 将在「业务用例」计划补全。
          </Typography.Paragraph>
        </Card>
      </Col>
    </Row>
  )
}
