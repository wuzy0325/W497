import { create } from 'zustand'

export interface TaskProgress {
  taskId?: string
  status: string
  stage?: string
  currentIndex?: number
  total?: number
  percent?: number
  message?: string
  currentAngle?: number
  targetVelocity?: number
}

export interface TaskEvent {
  taskId?: string
  level?: string
  message: string
  time?: string
}

interface TaskStore {
  progress?: TaskProgress
  events: TaskEvent[]
  updatedAt?: number
  updateProgress: (progress: TaskProgress) => void
  appendEvent: (event: TaskEvent) => void
  reset: () => void
}

const MAX_EVENTS = 50

export const useTaskStore = create<TaskStore>((set) => ({
  events: [],
  updateProgress: (progress) => set({ progress, updatedAt: Date.now() }),
  appendEvent: (event) => set((state) => ({
    events: [...state.events, event].slice(-MAX_EVENTS),
    updatedAt: Date.now()
  })),
  reset: () => set({ progress: undefined, events: [], updatedAt: Date.now() })
}))
