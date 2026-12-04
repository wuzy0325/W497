// W497 主题 store
//
// 通过 Zustand 管理 light/dark 主题状态，持久化到 localStorage。
import { create } from 'zustand'

/** 主题模式 */
export type ThemeMode = 'light' | 'dark'

interface ThemeState {
  mode: ThemeMode
  setMode: (mode: ThemeMode) => void
  toggle: () => void
}

const STORAGE_KEY = 'w497.theme.mode'

/**
 * 从 localStorage 读取初始主题。
 * 默认深色（Cold Data Monitoring 为深色优先的设计语言，与参考原型一致）；
 * 仅当用户此前显式选择浅色时才使用浅色。
 *
 * 异常容忍：
 *   - 浏览器隐私模式 / 禁用 cookies / localStorage 配额超限时
 *     访问 localStorage 会抛 SecurityError 或 QuotaExceededError；
 *   - 捕获后回退默认深色主题，避免初始化阶段崩溃。
 */
function readInitialMode(): ThemeMode {
  if (typeof window === 'undefined') return 'dark'
  try {
    return window.localStorage.getItem(STORAGE_KEY) === 'light' ? 'light' : 'dark'
  } catch {
    // 隐私模式 / cookies 禁用 / storage 配额超限时回退默认主题
    return 'dark'
  }
}

/** 全局主题 store */
export const useThemeStore = create<ThemeState>((set, get) => ({
  mode: readInitialMode(),
  setMode: (mode: ThemeMode) => {
    window.localStorage.setItem(STORAGE_KEY, mode)
    set({ mode })
  },
  toggle: () => {
    const next: ThemeMode = get().mode === 'light' ? 'dark' : 'light'
    window.localStorage.setItem(STORAGE_KEY, next)
    set({ mode: next })
  }
}))
