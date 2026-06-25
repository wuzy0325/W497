// W497 主题 Provider
//
// 包裹 AntD ConfigProvider，根据 themeStore 切换 light/dark 算法。
import { ConfigProvider, theme } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import type { PropsWithChildren } from 'react'
import { useThemeStore } from '@/stores/themeStore'

export function ThemeProvider({ children }: PropsWithChildren) {
  const mode = useThemeStore((s) => s.mode)
  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        algorithm: mode === 'dark' ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
          colorPrimary: mode === 'dark' ? '#4096ff' : '#1677ff'
        }
      }}
    >
      {children}
    </ConfigProvider>
  )
}
