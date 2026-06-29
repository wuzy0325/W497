// W497 应用外壳
//
// 顶栏 (TopBar) + 左侧栏 (SideNav) + 主内容区 (Outlet)
// 与 UI-Design-v1 §2.1 / 2.2 保持一致：
//   顶栏 = Logo / 设备汇总灯 / 当前任务名 / 系统时间 / 主题切换
//   全局急停按钮以悬浮形式覆盖（z-index 最高）
import { Layout, Menu, Switch, Typography, Tooltip, Space, Badge, Tag } from 'antd'
import {
  DashboardOutlined,
  ApiOutlined,
  EnvironmentOutlined,
  AimOutlined,
  HistoryOutlined,
  FileTextOutlined,
  SettingOutlined,
  BulbOutlined
} from '@ant-design/icons'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useThemeStore } from '@/stores/themeStore'
import { useDeviceStore } from '@/stores/deviceStore'
import { useTaskStore } from '@/stores/taskStore'
import { useEffect, useMemo, useState } from 'react'
import { GlobalEStopButton } from '@/shared/GlobalEStopButton'

const { Header, Sider, Content } = Layout
const { Text } = Typography

const navItems = [
  { key: '/dashboard', icon: <DashboardOutlined />, label: '主仪表盘' },
  { key: '/devices', icon: <ApiOutlined />, label: '设备管理' },
  { key: '/points', icon: <EnvironmentOutlined />, label: '布点画面' },
  { key: '/motion', icon: <AimOutlined />, label: '运动控制' },
  { key: '/history', icon: <HistoryOutlined />, label: '历史记录' },
  { key: '/events', icon: <FileTextOutlined />, label: '事件日志' },
  { key: '/settings', icon: <SettingOutlined />, label: '系统设置' }
]

// 聚合状态灯：任一 error → 红，任一 reconnecting/connecting → 黄，全 online → 绿
type AggLight = 'green' | 'yellow' | 'red' | 'gray'

function aggregateStatus(rows: { status: string }[]): AggLight {
  if (rows.length === 0) return 'gray'
  if (rows.some((r) => r.status === 'error' || r.status === 'disconnected')) return 'red'
  if (rows.some((r) => r.status === 'connecting' || r.status === 'reconnecting')) return 'yellow'
  if (rows.every((r) => r.status === 'online')) return 'green'
  return 'yellow'
}

const lightColor: Record<AggLight, string> = {
  green: '#52c41a',
  yellow: '#faad14',
  red: '#cf1322',
  gray: '#bfbfbf'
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

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Header
        style={{
          display: 'flex',
          alignItems: 'center',
          paddingInline: 16,
          background: mode === 'dark' ? '#0f1419' : '#fff',
          borderBottom: '1px solid rgba(0,0,0,0.06)'
        }}
      >
        <Text strong style={{ fontSize: 16 }}>
          W497 工业测试与控制中心
        </Text>
        <Tooltip title={`${lightText[agg]}（共 ${devices.length} 个设备）`}>
          <Space size={6} style={{ marginLeft: 24 }}>
            <Badge color={lightColor[agg]} />
            <Text type="secondary">{lightText[agg]}</Text>
          </Space>
        </Tooltip>
        <Tag
          color={progress?.status === 'running' ? 'processing' : 'default'}
          style={{ marginLeft: 16 }}
        >
          当前任务：{taskLabel}
        </Tag>
        <div style={{ flex: 1 }} />
        <Space size="middle">
          <Text type="secondary">{now}</Text>
          <Tooltip title={mode === 'dark' ? '切换到浅色' : '切换到深色'}>
            <Space>
              <BulbOutlined />
              <Switch checked={mode === 'dark'} onChange={toggle} />
            </Space>
          </Tooltip>
        </Space>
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
          <Outlet />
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
