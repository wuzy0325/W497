import { create } from 'zustand'

export interface TaskProgress {
  taskId: string
  status: string
  stage: string
  currentIndex: number
  total: number
  percent: number
  message: string
  currentAngle: number
  targetVelocity: number
}

interface TaskStore {
  progress?: TaskProgress
  running: boolean
  updateProgress: (progress: TaskProgress) => void
  reset: () => void
}

export const useTaskStore = create<TaskStore>((set) => ({
  running: false,
  updateProgress: (progress) => set({ progress, running: progress.status === 'running' }),
  reset: () => set({ progress: undefined, running: false })
}))
