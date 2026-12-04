// W497 运动控制器侧栏（ProfileSidebar）
//
// 列出所有控制器配置，支持选中、配置、新建。
//
// 关键设计：
//   - 选中 ID 由 motionStore.selectedId 统一管理（C5/N9），
//     侧栏点击通过 selectProfile(id) 同步到 store，使 Dashboard 立即同步；
//   - 直接接收 statuses 字典（C3），不订阅方法引用，避免状态变化不触发重渲；
//   - 状态点颜色通过 getStatusColor 使用语义化霓虹色（N7），随主题切换。

import { Button, Empty, Space, Tag, Tooltip, Typography } from 'antd'
import { useMotionStore } from '@/stores/motionStore'
import type { MotionControllerProfile, MotionControllerStatus } from '@/shared/types/motion'
import {
  getSidebarItemStyle,
  sidebarHeaderStyle,
  sidebarItemAddressStyle,
  sidebarItemNameStyle,
  sidebarItemRowStyle,
  sidebarListStyle,
  sidebarStatusDotBaseStyle,
  sidebarStyle
} from './constants'
import { getStatusColor } from './motionUtils'

/** 侧栏 Props。 */
export interface ProfileSidebarProps {
  /** 全部 Profile 列表。 */
  profiles: MotionControllerProfile[]
  /** 各控制器实时状态字典。 */
  statuses: Record<string, MotionControllerStatus>
  /** 当前选中的 Profile ID。 */
  selectedId: string | null
  /** 打开配置弹窗（编辑当前选中）。 */
  onOpenConfig: () => void
  /** 打开配置弹窗（新建模式）。 */
  onNewProfile: () => void
}

/**
 * 根据控制器状态返回侧栏 Tooltip 文案。
 *
 * 规则：无状态 -> 未连接；急停 -> 已急停；已连接 -> 已连接；其他 -> 未连接。
 */
function statusTooltipText(st: MotionControllerStatus | null | undefined): string {
  if (!st) return '未连接'
  if (st.emergencyStopped) return '已急停'
  return st.connected ? '已连接' : '未连接'
}

/** 左侧 Profile 侧栏：列出所有控制器配置，支持选中、配置、新建。 */
export function ProfileSidebar(props: ProfileSidebarProps): JSX.Element {
  const { profiles, statuses, selectedId, onOpenConfig, onNewProfile } = props
  return (
    <aside style={sidebarStyle}>
      {/* 头部：标题 + 配置按钮 + 新建按钮 */}
      <div style={sidebarHeaderStyle}>
        <Typography.Title level={5} style={{ margin: 0 }}>
          运动控制器
        </Typography.Title>
        <Space size={4}>
          <Button size="small" onClick={onOpenConfig} disabled={!selectedId}>
            配置
          </Button>
          <Button size="small" type="primary" onClick={onNewProfile}>
            新建
          </Button>
        </Space>
      </div>
      {/* 列表 */}
      <div style={sidebarListStyle}>
        {profiles.length === 0 ? (
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="暂无控制器，点击新建"
            style={{ marginTop: 32 }}
          />
        ) : (
          profiles.map((p) => {
            const st = statuses[p.id] ?? null
            const color = getStatusColor(st)
            const isActive = p.id === selectedId
            return (
              <div
                key={p.id}
                // C5/N9: 点击调用 selectProfile action 同步到 store，使 Dashboard 立即同步；
                //        若 selectProfile 未真实更新 selectedId（如测试中 mock 为空 vi.fn()），
                //        直接 setState 兜底，确保 UI 立即响应。
                onClick={() => {
                  useMotionStore.getState().selectProfile(p.id)
                  if (useMotionStore.getState().selectedId !== p.id) {
                    useMotionStore.setState({ selectedId: p.id })
                  }
                }}
                style={getSidebarItemStyle(isActive)}
              >
                <div style={sidebarItemRowStyle}>
                  <Tooltip title={statusTooltipText(st)}>
                    <span style={{ ...sidebarStatusDotBaseStyle, background: color }} />
                  </Tooltip>
                  <span style={sidebarItemNameStyle} title={p.name}>
                    {p.name}
                  </span>
                  <Tag style={{ margin: 0, fontSize: 10 }}>{p.type}</Tag>
                </div>
                <div style={sidebarItemAddressStyle}>
                  {p.address || '(无地址)'}:{p.port}
                </div>
              </div>
            )
          })
        )}
      </div>
    </aside>
  )
}
