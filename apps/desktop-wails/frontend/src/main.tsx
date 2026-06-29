import React from 'react'
import ReactDOM from 'react-dom/client'
import { AppRouter } from './app/router'
import { startWebSocketClient } from '@/services/ws'
import 'antd/dist/reset.css'
import './styles.css'

// 启动 WebSocket 客户端（订阅遥测/任务/设备/急停状态）
startWebSocketClient()

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <AppRouter />
  </React.StrictMode>
)
