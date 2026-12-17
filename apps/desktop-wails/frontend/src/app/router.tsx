// W497 路由配置
//
// 按 UI-Design-v1 §2.3 的导航表配置 9 个一级页面，统一被 ThemeProvider 包裹。
import { createHashRouter, RouterProvider, Navigate } from 'react-router-dom'
import { AppShell } from './AppShell'
import { ThemeProvider } from './ThemeProvider'
import { DashboardPage } from '@/features/dashboard/DashboardPage'
import { DevicesPage } from '@/features/devices/DevicesPage'
import { PointsPage } from '@/features/points/PointsPage'
import { MotionPage } from '@/features/motion/MotionPage'
import { HistoryPage } from '@/features/history/HistoryPage'
import { EventsPage } from '@/features/events/EventsPage'
import { SettingsPage } from '@/features/settings/SettingsPage'
import { CalibratorPage } from '@/features/cdp/CalibratorPage'
import { PressureScannerPage } from '@/features/pressureScanner/PressureScannerPage'
import { EnvSensorPage } from '@/features/envSensor/EnvSensorPage'

const router = createHashRouter([
  {
    path: '/',
    element: <AppShell />,
    children: [
      { index: true, element: <Navigate to="/dashboard" replace /> },
      { path: 'dashboard', element: <DashboardPage /> },
      { path: 'devices', element: <DevicesPage /> },
      { path: 'points', element: <PointsPage /> },
      { path: 'motion', element: <MotionPage /> },
      // 压力校验仪（CDP）独立页面：按需读取，不参与 100ms WS 轮询
      { path: 'calibrator', element: <CalibratorPage /> },
      // 压力扫描阀（DAQ-P-1604）独立页面：18 通道快照轮询 + 置零/切单位/局域网发现
      { path: 'pressure-scanner', element: <PressureScannerPage /> },
      // 温湿度计（HMP60/HMP110）独立页面：实时读数 + 历史趋势 + 连接配置
      { path: 'env-sensor', element: <EnvSensorPage /> },
      { path: 'history', element: <HistoryPage /> },
      { path: 'events', element: <EventsPage /> },
      { path: 'settings', element: <SettingsPage /> }
    ]
  }
])

export function AppRouter() {
  return (
    <ThemeProvider>
      <RouterProvider router={router} />
    </ThemeProvider>
  )
}
