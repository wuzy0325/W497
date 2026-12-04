// W497 运动控制页常量定义
//
// 集中维护 MotionPage / AxisCard / PidLiveChart 等组件用到的常量与样式，
// 便于统一调整与跨文件复用。包含：
//   - 布局尺寸（侧栏宽度、卡片栅格列数等）；
//   - 点动步进预设值；
//   - PID 曲线缓冲区大小；
//   - 限位接近余量百分比；
//   - 区块小标题统一样式；
//   - 侧栏与主面板各区块统一样式。

import type { CSSProperties } from 'react'

/** 侧栏宽度（px）。布局约束：左 240 + 右 flex-1。 */
export const SIDEBAR_WIDTH = 240

/** 4 轴卡片栅格每列占据的 antd Col span（24 栅格 / 4 列 = 6）。 */
export const AXIS_COL_SPAN = 6

/**
 * 点动步进预设值（单位由轴类型决定：旋转轴为 °，直线轴为 mm）。
 *
 * 用作 InputNumber 的步进刻度与默认值上下界。
 */
export const JOG_STEP = {
  /** 最小步进值，禁止更小。 */
  MIN: 0,
  /** 步进刻度（点击 InputNumber 增减按钮时的步长）。 */
  STEP: 0.1,
  /** 默认步进值，由 settingsStore.motionDefaultJogStep 提供，此处仅作为兜底默认值。 */
  DEFAULT: 1
} as const

/** PID 实时曲线本地环形缓冲最大点数。10Hz 推送约保留 30 秒。 */
export const PID_BUFFER_MAX = 300

/** PID 曲线图高度（px）。 */
export const PID_CHART_HEIGHT = 320

/** 限位接近余量百分比：进入 [minLimit, minLimit + range * MARGIN] 视为接近限位。 */
export const LIMIT_MARGIN_RATIO = 0.1

/** 区块小标题统一样式（监视 / 点动 / 定位）。 */
export const sectionHeaderStyle: CSSProperties = {
  fontSize: 11,
  color: '#8c8c8c',
  marginBottom: 4,
  textTransform: 'uppercase',
  letterSpacing: '0.04em'
}

/** 轴状态胶囊可用的 Badge 状态值。 */
export type AxisBadgeStatus = 'success' | 'processing' | 'default'

// ============================================================================
// MotionPage 侧栏样式
// ============================================================================

/** 侧栏容器样式。 */
export const sidebarStyle: CSSProperties = {
  width: SIDEBAR_WIDTH,
  flexShrink: 0,
  background: '#fafafa',
  borderRight: '1px solid #f0f0f0',
  display: 'flex',
  flexDirection: 'column',
  padding: 12
}

/** 侧栏头部样式（标题 + 按钮组）。 */
export const sidebarHeaderStyle: CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  marginBottom: 12,
  paddingBottom: 8,
  borderBottom: '1px solid #f0f0f0'
}

/** 侧栏列表容器样式。 */
export const sidebarListStyle: CSSProperties = {
  flex: 1,
  overflow: 'auto'
}

/** 侧栏 Profile 项第一行样式（状态点 + 名称 + 类型 Badge）。 */
export const sidebarItemRowStyle: CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: 8
}

/** 侧栏 Profile 项名称样式（加粗 + 溢出省略）。 */
export const sidebarItemNameStyle: CSSProperties = {
  flex: 1,
  fontWeight: 600,
  overflow: 'hidden',
  textOverflow: 'ellipsis',
  whiteSpace: 'nowrap'
}

/** 侧栏 Profile 项地址行样式（小字 + 灰色 + 溢出省略）。 */
export const sidebarItemAddressStyle: CSSProperties = {
  marginTop: 4,
  paddingLeft: 16,
  fontSize: 11,
  color: '#8c8c8c',
  overflow: 'hidden',
  textOverflow: 'ellipsis',
  whiteSpace: 'nowrap'
}

/** 侧栏状态点基础样式（width/height/borderRadius/flexShrink），background 由调用方动态传入。 */
export const sidebarStatusDotBaseStyle: CSSProperties = {
  display: 'inline-block',
  width: 8,
  height: 8,
  borderRadius: '50%',
  flexShrink: 0
}

/**
 * 计算侧栏 Profile 项样式。
 *
 * @param isActive 是否为当前选中项
 */
export function getSidebarItemStyle(isActive: boolean): CSSProperties {
  return {
    cursor: 'pointer',
    padding: '8px 10px',
    marginBottom: 4,
    borderRadius: 4,
    background: isActive ? '#e6f7ff' : 'transparent',
    border: isActive ? '1px solid #91d5ff' : '1px solid transparent',
    transition: 'all 0.15s'
  }
}

// ============================================================================
// MotionPage 主面板样式
// ============================================================================

/** 主面板容器样式。 */
export const mainPanelStyle: CSSProperties = {
  flex: 1,
  padding: 16,
  overflow: 'auto',
  minWidth: 0
}

/** 主面板头部样式（名称 + 类型 + 状态 + 按钮组）。 */
export const mainHeaderStyle: CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  marginBottom: 12,
  flexWrap: 'wrap',
  gap: 12
}

/** 主面板状态点基础样式，background 由调用方动态传入。 */
export const mainStatusDotBaseStyle: CSSProperties = {
  display: 'inline-block',
  width: 8,
  height: 8,
  borderRadius: '50%'
}

/** 主面板状态文案样式。 */
export const mainStatusTextStyle: CSSProperties = {
  fontSize: 12,
  color: '#8c8c8c'
}

/** PID 曲线容器样式。 */
export const chartContainerStyle: CSSProperties = {
  marginTop: 16
}
