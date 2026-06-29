import { create } from 'zustand'

// 任务进度信息（FR-AUTO-10 实时回传）
export interface TaskProgress {
  taskId?: string
  status: string        // idle / running / paused / done / failed / aborted
  stage?: string
  currentIndex?: number
  total?: number
  percent?: number
  message?: string
  currentAngle?: number
  targetVelocity?: number
  taskName?: string     // 当前任务名（用于顶栏显示）
  // 每个点位的状态（FR-AUTO-09 全量回传，便于 UI 渲染 scan-points 网格）
  points?: TaskPointResult[]
}

// 单点结果（FR-AUTO-04/AUTO-09）
export interface TaskPointResult {
  angle: number         // 角度（仅正向）
  vCalc?: number        // 该点稳态后的实测风速
  pass?: boolean        // 是否合格
  status?: 'pending' | 'running' | 'pass' | 'fail' | 'skip'
}

// 事件流（FR-EXC-05、FR-AUTO-09）
export interface TaskEvent {
  taskId?: string
  level?: string        // info / warn / error
  message: string
  time?: string
}

interface TaskStore {
  progress?: TaskProgress
  events: TaskEvent[]
  updatedAt?: number
  // 全局急停状态（FR-EXC-01/02）：true 表示已触发，等待用户复位
  estopActive: boolean
  setEstopActive: (active: boolean) => void
  updateProgress: (progress: TaskProgress) => void
  appendEvent: (event: TaskEvent) => void
  // 仅清空事件流，不影响进度与急停状态
  clearEvents: () => void
  reset: () => void
}

const MAX_EVENTS = 200

export const useTaskStore = create<TaskStore>((set) => ({
  events: [],
  estopActive: false,
  setEstopActive: (active) => set({ estopActive: active }),
  updateProgress: (progress) => set({ progress, updatedAt: Date.now() }),
  appendEvent: (event) => set((state) => ({
    events: [...state.events, event].slice(-MAX_EVENTS),
    updatedAt: Date.now()
  })),
  clearEvents: () => set({ events: [], updatedAt: Date.now() }),
  reset: () => set({
    progress: undefined,
    events: [],
    estopActive: false,
    updatedAt: Date.now()
  })
}))
