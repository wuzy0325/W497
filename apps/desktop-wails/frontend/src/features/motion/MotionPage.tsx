// W497 运动控制页（UI-Design §4.4，FR-MOT 系列）
//
// 布局：左侧 Profile 侧栏 + 右侧主面板（4 轴卡片 + PID 曲线）。
//
// 关键设计（详见 useMotionPage.ts / ProfileSidebar.tsx）：
//   - 选中 ID 由 motionStore.selectedId 统一管理（C5/N9），使 Dashboard 立即同步；
//   - 直接订阅 statuses 字典（C3），避免订阅方法引用导致控制器状态变化不触发重渲；
//   - 主 useEffect 使用 cancelled 标志位（C6），防止严格模式下 WS listener 泄漏；
//   - 急停 Modal.confirm 的 onOk 捕获 Promise 拒收（I10），store.error 通过顶部 Alert 展示。
//
// 本文件只负责布局与 JSX 渲染，状态订阅 / 事件处理集中在 useMotionPage hook 中。

import { Alert, Button, Col, Empty, Row, Space, Tag, Typography } from 'antd'
import { useMotionStore } from '@/stores/motionStore'
import type { MotionControllerStatus } from '@/shared/types/motion'
import { MotionControllerConfigDialog } from './MotionControllerConfigDialog'
import { AxisCard } from './AxisCard'
import { PidLiveChart } from './PidLiveChart'
import { ProfileSidebar } from './ProfileSidebar'
import { useMotionPage } from './useMotionPage'
import {
  AXIS_COL_SPAN,
  chartContainerStyle,
  mainHeaderStyle,
  mainPanelStyle,
  mainStatusDotBaseStyle,
  mainStatusTextStyle
} from './constants'
import { getStatusColor } from './motionUtils'

/** 主面板头部按钮组 Props。 */
interface MotionMainHeaderProps {
  /** 控制器显示名称。 */
  name: string
  /** 控制器型号。 */
  type: string
  /** 实时状态。 */
  status: MotionControllerStatus | null
  /** 是否已连接。 */
  connected: boolean
  /** store 是否处于异步操作中。 */
  pending: boolean
  /** 是否有选中的 Profile。 */
  hasSelected: boolean
  /** 各按钮回调。 */
  onConnect: () => void
  onDisconnect: () => void
  onStop: () => void
  onEstop: () => void
}

/** 主面板头部：名称 + 类型 + 状态点 + 按钮（连接 / 断开 / 停止 / 急停）。 */
function MotionMainHeader(props: MotionMainHeaderProps): JSX.Element {
  const {
    name,
    type,
    status,
    connected,
    pending,
    hasSelected,
    onConnect,
    onDisconnect,
    onStop,
    onEstop
  } = props
  const statusText = status?.emergencyStopped
    ? '已急停'
    : status?.connected
      ? '已连接'
      : '未连接'
  return (
    <div style={mainHeaderStyle}>
      <Space align="center">
        <Typography.Title level={3} style={{ margin: 0 }}>
          {name}
        </Typography.Title>
        <Tag color="blue">{type}</Tag>
        <Space size={4}>
          <span
            style={{ ...mainStatusDotBaseStyle, background: getStatusColor(status) }}
          />
          <span style={mainStatusTextStyle}>{statusText}</span>
        </Space>
      </Space>
      <Space>
        <Button
          type="primary"
          onClick={onConnect}
          disabled={!hasSelected || connected || pending}
        >
          连接
        </Button>
        <Button
          onClick={onDisconnect}
          disabled={!hasSelected || !connected || pending}
        >
          断开
        </Button>
        <Button onClick={onStop} disabled={!hasSelected || !connected || pending}>
          停止
        </Button>
        <Button danger onClick={onEstop} disabled={!hasSelected || pending}>
          急停
        </Button>
      </Space>
    </div>
  )
}

/**
 * 运动控制页面主组件。
 *
 * 布局：左侧 Profile 侧栏 + 右侧主面板（flex-1）。
 * 状态 / 副作用 / 事件处理全部委托给 useMotionPage hook，本组件仅负责渲染。
 */
export function MotionPage(): JSX.Element {
  const s = useMotionPage()
  const clearError = useMotionStore((s) => s.clearError)

  return (
    <div style={{ display: 'flex', height: '100%' }}>
      <ProfileSidebar
        profiles={s.profiles}
        statuses={s.statuses}
        selectedId={s.selectedId}
        onOpenConfig={s.handleOpenConfig}
        onNewProfile={s.handleNewProfile}
      />

      <main style={mainPanelStyle}>
        {s.selectedProfile ? (
          <>
            {/* 主面板头部：名称 + 类型 + 状态 + 按钮组 */}
            <MotionMainHeader
              name={s.selectedProfile.name}
              type={s.selectedProfile.type}
              status={s.selectedStatus}
              connected={s.connected}
              pending={s.pending}
              hasSelected={Boolean(s.selectedId)}
              onConnect={s.handleConnect}
              onDisconnect={s.handleDisconnect}
              onStop={s.handleStop}
              onEstop={s.handleEstop}
            />

            {/* I10: 顶部错误 Alert（store.error） */}
            {s.error && (
              <Alert
                style={{ marginBottom: 12 }}
                type="error"
                message="操作错误"
                description={s.error}
                showIcon
                closable
                onClose={clearError}
              />
            )}

            {/* 告警横幅：急停 / 控制器错误 */}
            {s.selectedStatus?.emergencyStopped && (
              <Alert
                style={{ marginBottom: 12 }}
                type="error"
                message="已触发急停"
                description="按 Esc 或点击下方按钮解除"
                showIcon
              />
            )}
            {s.selectedStatus?.lastError && (
              <Alert
                style={{ marginBottom: 12 }}
                type="warning"
                message="控制器错误"
                description={s.selectedStatus.lastError}
                showIcon
              />
            )}

            {/* 4 轴卡片网格：每轴 span=6（4 轴一行），仅显示 enabled=true 的轴 */}
            <Row gutter={[12, 12]}>
              {s.selectedProfile.axes
                .filter((a) => a.enabled)
                .map((axis) => (
                  <Col key={axis.name} span={AXIS_COL_SPAN}>
                    <AxisCard
                      axis={axis}
                      selectedId={s.selectedId as string}
                      connected={s.connected}
                      status={s.selectedStatus}
                      pending={s.pending}
                    />
                  </Col>
                ))}
            </Row>

            {/* PID 实时曲线 */}
            <div style={chartContainerStyle}>
              <PidLiveChart />
            </div>
          </>
        ) : (
          <Empty description="请选择控制器" style={{ marginTop: 120 }} />
        )}
      </main>

      {/* 配置弹窗：新建 / 编辑模式由 configProfile 是否为 null 决定 */}
      <MotionControllerConfigDialog
        open={s.showConfig}
        profile={s.configProfile}
        onClose={s.handleCloseConfig}
      />
    </div>
  )
}
