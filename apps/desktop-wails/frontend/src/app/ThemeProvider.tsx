// W497 主题 Provider
//
// 包裹 AntD ConfigProvider，将 "Cold Data Monitoring"（纯黑 + 霓虹）设计令牌
// 注入 antd，使所有 antd 组件自动获得霓虹深色外观；同时把 data-theme 同步到
// <html>，驱动 styles.css 中的 CSS 变量做明暗切换。
import { ConfigProvider, theme } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import { useEffect, type PropsWithChildren } from 'react'
import { useThemeStore } from '@/stores/themeStore'
import type { ThemeMode } from '@/stores/themeStore'

/** 与 styles.css 中 --font-* 保持一致的字体栈 */
const FONT_SANS =
  "'IBM Plex Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif"

/** 深色主题令牌（主力，对应参考原型） */
function darkTokens() {
  return {
    colorBgBase: '#06080e',
    colorBgLayout: '#06080e',
    colorBgContainer: '#0c1018',
    colorBgElevated: '#111722',
    colorBgSpotlight: '#151d2b',
    colorText: '#d0d8e8',
    colorTextSecondary: '#6b7a94',
    colorTextTertiary: '#3d4a5e',
    colorTextQuaternary: '#2a3548',
    colorBorder: '#1e2a3c',
    colorBorderSecondary: '#151d2b',
    colorPrimary: '#00e5a0',
    colorSuccess: '#00e5a0',
    colorWarning: '#ffb800',
    colorError: '#ff3355',
    colorInfo: '#00c8ff',
    colorLink: '#00c8ff',
    colorFill: '#151d2b',
    colorFillSecondary: '#111722',
    colorFillTertiary: '#0c1018',
    colorFillQuaternary: '#06080e',
    fontFamily: FONT_SANS,
    fontSize: 13,
    borderRadius: 3,
    borderRadiusLG: 3,
    borderRadiusSM: 3,
    borderRadiusXS: 2,
    wireframe: false
  } as const
}

/** 浅色主题令牌（自适应变体） */
function lightTokens() {
  return {
    colorBgBase: '#f4f6fa',
    colorBgLayout: '#f4f6fa',
    colorBgContainer: '#ffffff',
    colorBgElevated: '#ffffff',
    colorBgSpotlight: '#ffffff',
    colorText: '#1a2332',
    colorTextSecondary: '#5c6b80',
    colorTextTertiary: '#9ca8b8',
    colorTextQuaternary: '#c0c8d4',
    colorBorder: '#e8ecf2',
    colorBorderSecondary: '#f0f2f5',
    colorPrimary: '#00b37e',
    colorSuccess: '#00b37e',
    colorWarning: '#c68a00',
    colorError: '#e0245e',
    colorInfo: '#0096c7',
    colorLink: '#0096c7',
    colorFill: '#f0f2f5',
    colorFillSecondary: '#f4f6fa',
    colorFillTertiary: '#f8fafc',
    colorFillQuaternary: '#ffffff',
    fontFamily: FONT_SANS,
    fontSize: 13,
    borderRadius: 3,
    borderRadiusLG: 3,
    borderRadiusSM: 3,
    borderRadiusXS: 2,
    wireframe: false
  } as const
}

/** 组件级令牌（按主题切换，用于微调 Layout/Menu/Card/Table 等外观） */
function componentsFor(mode: ThemeMode) {
  const dark = mode === 'dark'
  return {
    Layout: dark
      ? { headerBg: '#0c1018', siderBg: '#0c1018', bodyBg: '#06080e', triggerBg: '#0c1018' }
      : { headerBg: '#ffffff', siderBg: '#ffffff', bodyBg: '#f4f6fa', triggerBg: '#ffffff' },
    Card: {
      headerBg: 'transparent',
      paddingLG: 14,
      paddingSM: 12,
      boxShadowTertiary: 'none',
      headerFontSize: 12,
      headerHeight: 34
    },
    Menu: dark
      ? {
          darkItemBg: 'transparent',
          darkSubMenuItemBg: 'transparent',
          darkItemHoverBg: '#151d2b',
          darkItemSelectedBg: 'rgba(0, 229, 160, 0.10)',
          darkItemColor: '#6b7a94',
          darkItemSelectedColor: '#00e5a0',
          itemHeight: 38
        }
      : {
          itemBg: 'transparent',
          itemHoverBg: '#e8ecf1',
          itemSelectedBg: 'rgba(0, 179, 126, 0.10)',
          itemColor: '#5c6b80',
          itemSelectedColor: '#00b37e',
          itemHeight: 38
        },
    Table: dark
      ? { headerBg: '#111722', rowHoverBg: '#151d2b', borderColor: '#151d2b', headerColor: '#6b7a94' }
      : { headerBg: '#f0f2f5', rowHoverBg: '#e8ecf1', borderColor: '#e8ecf2', headerColor: '#5c6b80' },
    Segmented: dark
      ? { itemSelectedBg: '#111722', itemSelectedColor: '#00e5a0', trackBg: '#0c1018' }
      : { itemSelectedBg: '#ffffff', itemSelectedColor: '#00b37e', trackBg: '#f0f2f5' },
    Progress: { defaultColor: dark ? '#00e5a0' : '#00b37e' },
    Tag: { defaultBg: dark ? '#111722' : '#f0f2f5' },
    Button: dark
      ? { primaryShadow: 'none', defaultBg: '#111722', defaultBorderColor: '#1e2a3c', defaultColor: '#d0d8e8' }
      : { primaryShadow: 'none', defaultBg: '#ffffff', defaultBorderColor: '#d0d6e0', defaultColor: '#1a2332' },
    Modal: dark
      ? { contentBg: '#0c1018', headerBg: '#0c1018', titleColor: '#d0d8e8' }
      : { contentBg: '#ffffff', headerBg: '#ffffff', titleColor: '#1a2332' },
    Tooltip: dark
      ? { colorBgSpotlight: '#0c1018', colorTextLightSolid: '#d0d8e8' }
      : { colorBgSpotlight: '#ffffff', colorTextLightSolid: '#1a2332' },
    InputNumber: { handleVisible: true }
  } as const
}

export function ThemeProvider({ children }: PropsWithChildren) {
  const mode = useThemeStore((s) => s.mode)

  // 将主题模式同步到 <html data-theme>，驱动 styles.css 的 CSS 变量切换。
  // 注意：首次渲染前 data-theme 尚未设置，styles.css 中 :root 默认即深色令牌，
  // 因此首屏不会出现闪烁。
  useEffect(() => {
    document.documentElement.dataset.theme = mode
  }, [mode])

  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        algorithm: mode === 'dark' ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: mode === 'dark' ? darkTokens() : lightTokens(),
        components: componentsFor(mode),
        cssVar: true
      }}
    >
      {children}
    </ConfigProvider>
  )
}
