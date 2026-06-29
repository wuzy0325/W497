// W497 主仪表盘页面
//
// 按 UI-Design-v1 §3 的 6 分区布局组织：
//   [A] 环境监测       → EnvPanel
//   [B] 实时速度核心区  → VelocityPanel
//   [C] PID 调参与调试  → PidPanel
//   [D] 变频器手/自动   → InverterPanel
//   [E] 运动控制摘要+点位 → MotionSummaryPanel + ScanPointsGrid
//   [F] 自动测试控制    → TaskFormPanel
//
// 本文件只负责"组件装配 + 栅格布局"，逻辑全部下沉到子面板，
// 保证单文件 ≤ 编码规范 §4.2 要求的 300 行硬性上限。
import { Card, Col, Row } from 'antd'
import { useTaskStore } from '@/stores/taskStore'
import { EnvPanel } from './panels/EnvPanel'
import { VelocityPanel } from './panels/VelocityPanel'
import { PidPanel } from './panels/PidPanel'
import { InverterPanel } from './panels/InverterPanel'
import { MotionSummaryPanel, ScanPointsGrid } from './panels/MotionSummaryPanel'
import { TaskFormPanel } from './panels/TaskFormPanel'

export function DashboardPage(): JSX.Element {
  // 仅订阅扫描点位计数，避免 metric 高频 update 触发整页重渲
  const currentIndex = useTaskStore((s) => s.progress?.currentIndex ?? 0)
  const total = useTaskStore((s) => s.progress?.total ?? 0)

  return (
    <Row gutter={[12, 12]}>
      <Col span={6}>
        <EnvPanel />
      </Col>
      <Col span={12}>
        <VelocityPanel />
      </Col>
      <Col span={6}>
        <PidPanel />
      </Col>
      <Col span={12}>
        <InverterPanel />
      </Col>
      <Col span={6}>
        <MotionSummaryPanel />
      </Col>
      <Col span={18}>
        <Card title={`扫描点位（${currentIndex}/${total}）`} size="small">
          <ScanPointsGrid />
        </Card>
      </Col>
      <Col span={24}>
        <TaskFormPanel />
      </Col>
    </Row>
  )
}
