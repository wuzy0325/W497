// W497 主仪表盘页面
//
// 按 UI-Design-v1 §3 的 6 分区布局组织（24 栅格）：
//   Row 1：[A] 环境监测(6)  │ [B] 实时速度核心区(12) │ [C] PID 调参(6)
//   Row 2：[D] 变频器(6)    │ [E] 运动控制摘要(6)    │ 扫描点位(12)
//   Row 3：[F] 自动测试控制(24)
//
// 设计要点：
//   - 三行均满 24 列，消除原布局 Row 2/3 的留白
//   - Row 2 按"内容重量"分配：变频器/运动摘要内容稀疏各占 6 列，
//     扫描点位动态变化占 12 列，让动态内容获得更多展开空间
//   - 通过 .dashboard-grid-row 让同行 Card 等高，视觉对齐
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
    <Row className="dashboard-grid-row" gutter={[12, 12]}>
      {/* Row 1：环境 / 实时速度 / PID 调参 */}
      <Col span={6}>
        <EnvPanel />
      </Col>
      <Col span={12}>
        <VelocityPanel />
      </Col>
      <Col span={6}>
        <PidPanel />
      </Col>

      {/* Row 2：变频器 / 运动控制 / 扫描点位 —— 按内容重量 6/6/12 分配 */}
      <Col span={6}>
        <InverterPanel />
      </Col>
      <Col span={6}>
        <MotionSummaryPanel />
      </Col>
      <Col span={12}>
        <Card title={`扫描点位（${currentIndex}/${total}）`} size="small">
          <ScanPointsGrid />
        </Card>
      </Col>

      {/* Row 3：自动测试控制 —— 全宽 */}
      <Col span={24}>
        <TaskFormPanel />
      </Col>
    </Row>
  )
}
