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

/** 从 localStorage 读取初始主题；默认浅色 */
function readInitialMode(): ThemeMode {
  if (typeof window === 'undefined') return 'light'
  const v = window.localStorage.getItem(STORAGE_KEY)
  return v === 'dark' ? 'dark' : 'light'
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
