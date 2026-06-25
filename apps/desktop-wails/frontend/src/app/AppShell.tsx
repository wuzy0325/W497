// W497 应用外壳
//
// 顶栏 (TopBar) + 左侧栏 (SideNav) + 主内容区 (Outlet)
// 与 UI-Design-v1 §2.1 / 2.2 保持一致。
import { Layout, Menu, Switch, Typography, Tooltip, Space } from 'antd'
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
import { useEffect, useState } from 'react'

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

export function AppShell() {
  const navigate = useNavigate()
  const location = useLocation()
  const mode = useThemeStore((s) => s.mode)
  const toggle = useThemeStore((s) => s.toggle)
  const [now, setNow] = useState<string>(currentTimeText())

  // 每秒刷新顶栏系统时间（FR-SYS-01）
  useEffect(() => {
    const t = setInterval(() => setNow(currentTimeText()), 1000)
    return () => clearInterval(t)
  }, [])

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
