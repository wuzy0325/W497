// W497 单轴卡片组件（AxisCard）
//
// 显示单根轴的：
//   - 标题（轴名 + 状态胶囊：运动中 / 到位 / 已回零）；
//   - 位置读数（24px 大字号 + 单位 ° 或 mm）；
//   - 监视区（正向 / 负向限位指示灯 + 归零按钮 + 停止按钮）；
//   - 点动区（步进输入 + 前进 / 后退按钮，按步长 moveBy）；
//   - 定位区（目标输入 + 移动到按钮，含限位校验）。
//
// 为了控制单函数规模（≤60 行），将各区块拆分为独立的子组件，
// 状态与事件处理逻辑集中到 useAxisCard hook 中。

import { Badge, Button, Card, InputNumber, Space, message } from 'antd'
import { useState } from 'react'
import { useMotionStore } from '@/stores/motionStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { semantic, withAlpha } from '@/theme/colors'
import type { CSSProperties } from 'react'
import type { AxisConfig, AxisKind, AxisName, MotionControllerStatus } from '@/shared/types/motion'
import {
  JOG_STEP,
  sectionHeaderStyle,
  type AxisBadgeStatus
} from './constants'
import {
  formatAngle,
  getAxisUnit,
  statusPillStatus,
  statusPillText,
  validateTargetPosition
} from './motionUtils'
import { AngleGauge } from './AngleGauge'

/** AxisCard 组件 Props。 */
export interface AxisCardProps {
  /** 轴配置。 */
  axis: AxisConfig
  /** 当前选中的控制器 ID。 */
  selectedId: string
  /** 当前控制器是否已连接。 */
  connected: boolean
  /** 当前控制器实时状态（用于读取该轴的实时数据）。 */
  status: MotionControllerStatus | null
  /** store 是否处于异步操作中。 */
  pending: boolean
}

/** 限位指示灯样式计算：active=true 显示霓虹危险色 + 同色辉光，否则中性灰边框色。 */
function limitIndicatorStyle(active: boolean): CSSProperties {
  return {
    display: 'inline-block',
    width: 8,
    height: 8,
    borderRadius: '50%',
    background: active ? semantic.danger : 'var(--border-strong)',
    boxShadow: active ? `0 0 4px ${semantic.danger}` : 'none'
  }
}

/**
 * 轴卡片状态与事件处理 hook。
 *
 * 集中维护：
 *   - store 方法订阅（moveTo / moveBy / stop / definePosition）；
 *   - 本地状态（步进 step、目标位置 target）；
 *   - 派生数据（轴状态、单位、运动 / 限位标志、限位校验）；
 *   - 事件处理器（点动前进 / 后退、移动到、归零、停止）。
 */
function useAxisCard(props: AxisCardProps): {
  axis: AxisConfig
  unit: string
  position: number
  moving: boolean
  homed: boolean
  posLimit: boolean
  negLimit: boolean
  step: number
  setStep: (v: number) => void
  target: number
  setTarget: (v: number) => void
  actionDisabled: boolean
  limitExceeded: boolean
  validationWarning?: string
  connected: boolean
  pending: boolean
  handleJogForward: () => void
  handleJogReverse: () => void
  handleMoveTo: () => void
  handleSetZero: () => void
  handleStopAxis: () => void
} {
  const { axis, selectedId, connected, status, pending } = props

  // ===== store 方法 =====
  const moveTo = useMotionStore((s) => s.moveTo)
  const moveBy = useMotionStore((s) => s.moveBy)
  const stop = useMotionStore((s) => s.stop)
  const definePosition = useMotionStore((s) => s.definePosition)

  // ===== settings =====
  const defaultJogStep = useSettingsStore((s) => s.motionDefaultJogStep)

  // ===== 本地状态 =====
  const [step, setStep] = useState<number>(defaultJogStep)
  const [target, setTarget] = useState<number>(0)

  // ===== 派生数据 =====
  const axisStatus = status?.axes.find((a) => a.name === axis.name) ?? null
  const unit = getAxisUnit(axis)
  const moving = Boolean(axisStatus?.moving)
  const homed = Boolean(axisStatus?.homed)
  const posLimit = Boolean(axisStatus?.posLimit)
  const negLimit = Boolean(axisStatus?.negLimit)
  const position = axisStatus?.position ?? 0

  // 限位校验
  const validation = validateTargetPosition(axis, target)
  const limitExceeded = !validation.valid

  // 操作禁用条件：未连接 / store 异步中 / 当前轴运动中
  const actionDisabled = !connected || pending || moving

  // ===== handlers =====
  const handleJogForward = (): void => {
    if (actionDisabled) return
    if (!Number.isFinite(step) || step <= 0) {
      void message.error('步长必须为正数')
      return
    }
    if (posLimit) {
      void message.warning('正向限位已触发，禁止继续点动')
      return
    }
    void moveBy(selectedId, axis.name as AxisName, step).catch(() => {
      /* 错误已写入 store.error */
    })
  }

  const handleJogReverse = (): void => {
    if (actionDisabled) return
    if (!Number.isFinite(step) || step <= 0) {
      void message.error('步长必须为正数')
      return
    }
    if (negLimit) {
      void message.warning('负向限位已触发，禁止继续点动')
      return
    }
    void moveBy(selectedId, axis.name as AxisName, -step).catch(() => {
      /* 错误已写入 store.error */
    })
  }

  const handleMoveTo = (): void => {
    if (actionDisabled || limitExceeded) return
    if (!Number.isFinite(target)) {
      void message.error('无效的目标位置')
      return
    }
    void moveTo(selectedId, axis.name as AxisName, target).catch(() => {
      /* 错误已写入 store.error */
    })
  }

  const handleSetZero = (): void => {
    if (actionDisabled) return
    void definePosition(selectedId, axis.name as AxisName, 0).catch(() => {
      /* 错误已写入 store.error */
    })
  }

  const handleStopAxis = (): void => {
    if (!connected || pending) return
    void stop(selectedId, axis.name as AxisName).catch(() => {
      /* 错误已写入 store.error */
    })
  }

  return {
    axis,
    unit,
    position,
    moving,
    homed,
    posLimit,
    negLimit,
    step,
    setStep: (v: number) => setStep(v),
    target,
    setTarget: (v: number) => setTarget(v),
    actionDisabled,
    limitExceeded,
    validationWarning: validation.warning,
    connected,
    pending,
    handleJogForward,
    handleJogReverse,
    handleMoveTo,
    handleSetZero,
    handleStopAxis
  }
}

/** 卡片头部 Props。 */
interface AxisCardHeaderProps {
  /** 轴名（X/Y/Z/U）。 */
  name: AxisName
  /** 状态胶囊文案。 */
  pillText: string
  /** 状态胶囊 Badge 状态值。 */
  pillStatus: AxisBadgeStatus
}

/** 卡片头部：轴名 + 状态胶囊（运动中 / 已回零 / 到位）。 */
function AxisCardHeader(props: AxisCardHeaderProps): JSX.Element {
  return (
    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
      <span>轴 {props.name}</span>
      <Badge status={props.pillStatus} text={props.pillText} />
    </div>
  )
}

/** 位置读数区 Props。 */
interface AxisPositionReadoutProps {
  /** 当前位置数值。 */
  position: number
  /** 单位字符串（° 或 mm）。 */
  unit: string
  /** 轴类型：旋转轴显示圆形仪表盘，直线轴仅显示数字。 */
  kind: AxisKind
}

/** 位置读数区：旋转轴左侧仪表盘 + 右侧大字号数字；直线轴仅居中显示数字。 */
function AxisPositionReadout(props: AxisPositionReadoutProps): JSX.Element {
  const { position, unit, kind } = props
  // 直线轴：保持原居中布局
  if (kind === 'LINEAR') {
    return (
      <div
        style={{
          background: 'var(--bg-muted)',
          borderRadius: 4,
          padding: '8px 12px',
          marginBottom: 12,
          textAlign: 'center'
        }}
      >
        <div style={{ display: 'flex', alignItems: 'baseline', justifyContent: 'center', gap: 4 }}>
          <span
            style={{
              fontSize: 24,
              fontWeight: 700,
              fontFamily: 'var(--font-mono, monospace)',
              fontVariantNumeric: 'tabular-nums',
              color: 'var(--fg-primary)'
            }}
          >
            {formatAngle(position)}
          </span>
          <span style={{ fontSize: 12, color: 'var(--fg-tertiary)' }}>{unit}</span>
        </div>
        <div style={{ fontSize: 11, color: 'var(--fg-tertiary)', marginTop: 2 }}>当前位置</div>
      </div>
    )
  }

  // 旋转轴：左侧仪表盘 + 右侧数字读数（UI-Design §4.3 圆形仪表盘可视化）
  return (
    <div
      style={{
        background: 'var(--bg-muted)',
        borderRadius: 4,
        padding: '8px 12px',
        marginBottom: 12,
        display: 'flex',
        alignItems: 'center',
        gap: 12
      }}
    >
      <AngleGauge angle={position} size={80} />
      <div style={{ flex: 1, textAlign: 'center' }}>
        <div style={{ display: 'flex', alignItems: 'baseline', justifyContent: 'center', gap: 4 }}>
          <span
            style={{
              fontSize: 22,
              fontWeight: 700,
              fontFamily: 'var(--font-mono, monospace)',
              fontVariantNumeric: 'tabular-nums',
              color: 'var(--fg-primary)'
            }}
          >
            {formatAngle(position)}
          </span>
          <span style={{ fontSize: 12, color: 'var(--fg-tertiary)' }}>{unit}</span>
        </div>
        <div style={{ fontSize: 11, color: 'var(--fg-tertiary)', marginTop: 2 }}>当前位置</div>
      </div>
    </div>
  )
}

/** 监视区 Props。 */
interface AxisMonitorSectionProps {
  /** 是否触发负向限位。 */
  negLimit: boolean
  /** 是否触发正向限位。 */
  posLimit: boolean
  /** 操作禁用（未连接 / store 异步中 / 运动中）。 */
  actionDisabled: boolean
  /** 当前控制器是否已连接。 */
  connected: boolean
  /** store 是否处于异步操作中。 */
  pending: boolean
  /** 归零回调。 */
  onSetZero: () => void
  /** 停止该轴回调。 */
  onStop: () => void
}

/** 监视区：负向 / 正向限位指示灯 + 归零 + 停止按钮。 */
function AxisMonitorSection(props: AxisMonitorSectionProps): JSX.Element {
  const { negLimit, posLimit, actionDisabled, connected, pending, onSetZero, onStop } = props
  return (
    <div style={{ marginBottom: 12 }}>
      <div style={sectionHeaderStyle}>监视</div>
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          marginBottom: 6
        }}
      >
        <Space size={4}>
          <span style={limitIndicatorStyle(negLimit)} />
          <span style={{ fontSize: 11 }}>负向限位</span>
        </Space>
        <Space size={4}>
          <span style={{ fontSize: 11 }}>正向限位</span>
          <span style={limitIndicatorStyle(posLimit)} />
        </Space>
      </div>
      <div style={{ display: 'flex', gap: 4 }}>
        <Button size="small" disabled={actionDisabled} onClick={onSetZero} style={{ flex: 1 }}>
          归零
        </Button>
        <Button size="small" disabled={!connected || pending} onClick={onStop} style={{ flex: 1 }}>
          停止
        </Button>
      </div>
    </div>
  )
}

/** 点动区 Props。 */
interface AxisJogSectionProps {
  /** 单位字符串（° 或 mm）。 */
  unit: string
  /** 当前步进值。 */
  step: number
  /** 更新步进值。 */
  setStep: (v: number) => void
  /** 操作禁用。 */
  actionDisabled: boolean
  /** 点动前进回调。 */
  onJogForward: () => void
  /** 点动后退回调。 */
  onJogReverse: () => void
}

/** 点动区：步进输入 + 前进 / 后退按钮。 */
function AxisJogSection(props: AxisJogSectionProps): JSX.Element {
  const { unit, step, setStep, actionDisabled, onJogForward, onJogReverse } = props
  return (
    <div style={{ marginBottom: 12 }}>
      <div style={sectionHeaderStyle}>点动</div>
      <div style={{ display: 'flex', gap: 4, alignItems: 'center' }}>
        <Button
          size="small"
          disabled={actionDisabled}
          onClick={onJogReverse}
          style={{ flexShrink: 0 }}
        >
          后退
        </Button>
        <InputNumber
          size="small"
          min={JOG_STEP.MIN}
          step={JOG_STEP.STEP}
          value={step}
          onChange={(v) => setStep(typeof v === 'number' ? v : 0)}
          addonAfter={unit}
          style={{ flex: 1, minWidth: 0 }}
          disabled={actionDisabled}
        />
        <Button
          size="small"
          disabled={actionDisabled}
          onClick={onJogForward}
          style={{ flexShrink: 0 }}
        >
          前进
        </Button>
      </div>
    </div>
  )
}

/** 定位区 Props。 */
interface AxisPositionSectionProps {
  /** 单位字符串（° 或 mm）。 */
  unit: string
  /** 目标位置。 */
  target: number
  /** 更新目标位置。 */
  setTarget: (v: number) => void
  /** 操作禁用。 */
  actionDisabled: boolean
  /** 是否超出限位。 */
  limitExceeded: boolean
  /** 限位校验警告描述。 */
  validationWarning?: string
  /** 移动到回调。 */
  onMoveTo: () => void
}

/** 定位区：目标输入 + 移动到按钮，含限位校验提示。 */
function AxisPositionSection(props: AxisPositionSectionProps): JSX.Element {
  const {
    unit,
    target,
    setTarget,
    actionDisabled,
    limitExceeded,
    validationWarning,
    onMoveTo
  } = props
  return (
    <div>
      <div style={sectionHeaderStyle}>定位</div>
      <div style={{ display: 'flex', gap: 4, alignItems: 'center' }}>
        <InputNumber
          size="small"
          value={target}
          onChange={(v) => setTarget(typeof v === 'number' ? v : 0)}
          addonAfter={unit}
          style={{
            flex: 1,
            minWidth: 0,
            borderColor: limitExceeded ? semantic.danger : undefined,
            background: limitExceeded ? withAlpha(semantic.danger, 0.08) : undefined
          }}
          disabled={actionDisabled}
        />
        <Button
          size="small"
          type="primary"
          disabled={actionDisabled || limitExceeded}
          onClick={onMoveTo}
          style={{ flexShrink: 0 }}
        >
          移动到
        </Button>
      </div>
      {limitExceeded && (
        <div style={{ marginTop: 4, fontSize: 11, color: semantic.danger }}>{validationWarning}</div>
      )}
    </div>
  )
}

/**
 * 单轴卡片主组件。
 *
 * 通过 useAxisCard hook 集中获取状态与事件处理器，
 * 再分发给各子区块组件渲染，保证主函数规模 ≤60 行。
 */
export function AxisCard(props: AxisCardProps): JSX.Element {
  const s = useAxisCard(props)
  const pillText = statusPillText(s.moving, s.homed)
  const pillStatus = statusPillStatus(s.moving, s.homed)

  return (
    <Card
      size="small"
      title={<AxisCardHeader name={s.axis.name} pillText={pillText} pillStatus={pillStatus} />}
    >
      <AxisPositionReadout position={s.position} unit={s.unit} kind={s.axis.kind} />
      <AxisMonitorSection
        negLimit={s.negLimit}
        posLimit={s.posLimit}
        actionDisabled={s.actionDisabled}
        connected={s.connected}
        pending={s.pending}
        onSetZero={s.handleSetZero}
        onStop={s.handleStopAxis}
      />
      <AxisJogSection
        unit={s.unit}
        step={s.step}
        setStep={s.setStep}
        actionDisabled={s.actionDisabled}
        onJogForward={s.handleJogForward}
        onJogReverse={s.handleJogReverse}
      />
      <AxisPositionSection
        unit={s.unit}
        target={s.target}
        setTarget={s.setTarget}
        actionDisabled={s.actionDisabled}
        limitExceeded={s.limitExceeded}
        validationWarning={s.validationWarning}
        onMoveTo={s.handleMoveTo}
      />
    </Card>
  )
}
