import type { TaskProgress } from '@/stores/taskStore'

export interface StartTaskRequest {
  name: string
  operator: string
  dutSn: string
  targetVelocity: number
  points: number[]
  stableEps: number
  stableKeepS: number
  stableTimeoutS: number
  sampleWindowS: number
  passThreshold: number
  radiusM: number
  pidKp: number
  pidKi: number
  pidKd: number
}

export interface StartTaskResponse {
  taskId: string
  code: string
}

declare global {
  interface Window {
    go?: {
      wails?: {
        TestService?: {
          StartTask?: (req: StartTaskRequest) => Promise<StartTaskResponse>
          StopTask?: () => Promise<void>
          Status?: () => Promise<TaskProgress>
        }
      }
    }
  }
}

export async function startTask(req: StartTaskRequest): Promise<StartTaskResponse> {
  const fn = window.go?.wails?.TestService?.StartTask
  if (!fn) {
    return { taskId: `mock-${Date.now()}`, code: 'DEV-MOCK' }
  }
  return fn(req)
}

export async function stopTask(): Promise<void> {
  const fn = window.go?.wails?.TestService?.StopTask
  if (!fn) return
  await fn()
}

export async function getTaskStatus(): Promise<TaskProgress | undefined> {
  return window.go?.wails?.TestService?.Status?.()
}
