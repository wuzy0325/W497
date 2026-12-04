// W497 应用外壳
//
// 顶栏 (TopBar) + 左侧栏 (SideNav) + 主内容区 (Outlet)
// 视觉语言：Cold Data Monitoring — 纯黑底 + 霓虹强调（参考 Qoder Canvas 原型）
//   顶栏 = 霓虹 Logo / 设备汇总状态灯（脉冲）/ 当前任务 / 单色系统时间 / 主题切换
//   全局急停按钮以悬浮形式覆盖（z-index 最高）
import { Layout, Menu, Switch, Typography, Tooltip, Tag } from 'antd'
import {
  DashboardOutlined,
  ApiOutlined,
  EnvironmentOutlined,
  AimOutlined,
  ExperimentOutlined,
  CloudOutlined,
  HistoryOutlined,
  FileTextOutlined,
  SettingOutlined,
  BulbOutlined
} from '@ant-design/icons'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useThemeStore } from '@/stores/themeStore'
import { useDeviceStore, DEVICE_STATUS } from '@/stores/deviceStore'
import { useTaskStore } from '@/stores/taskStore'
import { useEffect, useMemo, useState } from 'react'
import { GlobalEStopButton } from '@/shared/GlobalEStopButton'
import { semantic, withAlpha } from '@/theme/colors'
import { ErrorBoundary } from './ErrorBoundary'

const { Header, Sider, Content } = Layout
const { Text } = Typography

const navItems = [
  { key: '/dashboard', icon: <DashboardOutlined />, label: '主仪表盘' },
  { key: '/devices', icon: <ApiOutlined />, label: '设备管理' },
  { key: '/points', icon: <EnvironmentOutlined />, label: '布点画面' },
  { key: '/motion', icon: <AimOutlined />, label: '运动控制' },
  { key: '/calibrator', icon: <ExperimentOutlined />, label: '压力校验仪' },
  { key: '/env-sensor', icon: <CloudOutlined />, label: '温湿度计' },
  { key: '/history', icon: <HistoryOutlined />, label: '历史记录' },
  { key: '/events', icon: <FileTextOutlined />, label: '事件日志' },
  { key: '/settings', icon: <SettingOutlined />, label: '系统设置' }
]

// 聚合状态灯：任一 error → 红，任一 reconnecting/connecting → 黄，全 online → 绿
type AggLight = 'green' | 'yellow' | 'red' | 'gray'

function aggregateStatus(rows: { status: string }[]): AggLight {
  if (rows.length === 0) return 'gray'
  if (rows.some((r) => r.status === DEVICE_STATUS.ERROR || r.status === DEVICE_STATUS.DISCONNECTED))
    return 'red'
  if (
    rows.some(
      (r) => r.status === DEVICE_STATUS.CONNECTING || r.status === DEVICE_STATUS.RECONNECTING
    )
  )
    return 'yellow'
  if (rows.every((r) => r.status === DEVICE_STATUS.ONLINE)) return 'green'
  return 'yellow'
}

/** 聚合状态对应的霓虹前景色 */
const lightColor: Record<AggLight, string> = {
  green: semantic.safe,
  yellow: semantic.warning,
  red: semantic.danger,
  gray: semantic.muted
}

const lightText: Record<AggLight, string> = {
  green: '全部在线',
  yellow: '部分异常',
  red: '设备故障',
  gray: '未连接'
}

export function AppShell() {
  const navigate = useNavigate()
  const location = useLocation()
  const mode = useThemeStore((s) => s.mode)
  const toggle = useThemeStore((s) => s.toggle)
  const devices = useDeviceStore((s) => s.list)
  const progress = useTaskStore((s) => s.progress)
  const [now, setNow] = useState<string>(currentTimeText())

  // 每秒刷新顶栏系统时间（FR-SYS-01）
  useEffect(() => {
    const t = setInterval(() => setNow(currentTimeText()), 1000)
    return () => clearInterval(t)
  }, [])

  // 设备汇总状态灯（UI-Design §2.2）
  const agg = useMemo(() => aggregateStatus(devices), [devices])

  // 当前任务展示文案
  const taskLabel = useMemo(() => {
    if (!progress) return '空闲'
    const name = progress.taskName ?? progress.taskId ?? '任务'
    return `${name} · ${progress.status}`
  }, [progress])

  const aggColor = lightColor[agg]
  const aggLive = agg !== 'gray'

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Header
        style={{
          display: 'flex',
          alignItems: 'center',
          gap: 16,
          paddingInline: 16,
          height: 52,
          lineHeight: '52px',
          background: 'var(--bg-surface)',
          borderBottom: '1px solid var(--border-subtle)'
        }}
      >
        {/* 霓虹 Logo 标记 */}
        <div
          style={{
            width: 30,
            height: 30,
            flex: 'none',
            borderRadius: 3,
            border: '1px solid var(--border-strong)',
            display: 'grid',
            placeItems: 'center',
            color: 'var(--color-primary)',
            fontFamily: 'var(--font-mono)',
            fontWeight: 600,
            fontSize: 15,
            boxShadow: 'var(--glow-primary)',
            background: 'var(--bg-muted)'
          }}
        >
          W
        </div>
        <div style={{ display: 'flex', flexDirection: 'column', lineHeight: 1.1 }}>
          <Text strong style={{ fontSize: 14, color: 'var(--fg-primary)' }}>
            W497 风速标定控制中心
          </Text>
          <span
            style={{
              fontFamily: 'var(--font-mono)',
              fontSize: 11,
              letterSpacing: '0.18em',
              color: 'var(--fg-tertiary)'
            }}
          >
            MAIN CONSOLE
          </span>
        </div>

        {/* 设备汇总状态药丸 */}
        <Tooltip title={`${lightText[agg]}（共 ${devices.length} 个设备）`}>
          <span
            className="status-pill"
            style={{
              marginLeft: 8,
              color: aggColor,
              background: withAlpha(aggColor, 0.1),
              borderColor: withAlpha(aggColor, 0.3)
            }}
          >
            <span
              className={`status-dot${aggLive ? ' status-dot--live' : ''}`}
              style={{ background: aggColor, boxShadow: `0 0 8px ${aggColor}` }}
            />
            {lightText[agg]}
          </span>
        </Tooltip>

        {/* 当前任务 */}
        <Tag
          color={progress?.status === 'running' ? 'processing' : 'default'}
          style={{ marginInlineStart: 4 }}
        >
          当前任务：{taskLabel}
        </Tag>

        <div style={{ flex: 1 }} />

        {/* 单色系统时间 + 主题切换 */}
        <span className="mono-time" style={{ fontSize: 13 }}>
          {now}
        </span>
        <Tooltip title={mode === 'dark' ? '切换到浅色' : '切换到深色'}>
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, color: 'var(--fg-secondary)' }}>
            <BulbOutlined style={{ color: 'var(--color-warning)' }} />
            <Switch checked={mode === 'dark'} onChange={toggle} size="small" />
          </span>
        </Tooltip>
      </Header>
      <Layout>
        <Sider collapsible width={200} collapsedWidth={56} theme={mode}>
          <Menu
            theme={mode}
            mode="inline"
            selectedKeys={[location.pathname]}
            items={navItems}
            onClick={({ key }) => navigate(key)}
          />
        </Sider>
        <Content style={{ padding: 16, overflow: 'auto' }}>
          {/* ErrorBoundary 包裹路由子树，避免单个页面渲染异常导致整个应用白屏 */}
          <ErrorBoundary>
            <Outlet />
          </ErrorBoundary>
        </Content>
      </Layout>
      {/* 全局悬浮急停按钮（永远渲染） */}
      <GlobalEStopButton />
    </Layout>
  )
}

function currentTimeText(): string {
  const d = new Date()
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}
