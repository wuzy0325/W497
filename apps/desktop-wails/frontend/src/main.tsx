// W497 前端入口
//
// 责任：挂载 React 根、注入主题提供者、加载路由
import React from 'react'
import ReactDOM from 'react-dom/client'
import { ThemeProvider } from '@/app/ThemeProvider'
import { AppRouter } from '@/app/router'
import { startWebSocketClient } from '@/services/ws'
import 'antd/dist/reset.css'
import './index.css'

// 启动 WebSocket 客户端（订阅实时指标 / 设备状态）
startWebSocketClient()

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ThemeProvider>
      <AppRouter />
    </ThemeProvider>
  </React.StrictMode>
)
