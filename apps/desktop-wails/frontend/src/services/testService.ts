export interface StartTaskRequest {
  name: string
  operator: string
  dutSn: string
  targetVelocity: number
  points: number[]
  stableEps?: number
  stableKeepS?: number
  stableTimeoutS?: number
  sampleWindowS?: number
  passThreshold?: number
  radiusM?: number
  pidKp?: number
  pidKi?: number
  pidKd?: number
}

export interface StartTaskResponse {
  taskId: string
  code: string
}

interface WailsRuntimeCall {
  ByName: <T>(name: string, ...args: unknown[]) => Promise<T>
}

interface WailsRuntime {
  Call?: WailsRuntimeCall
}

function runtimeCall(): WailsRuntimeCall {
  const candidates: Array<WailsRuntimeCall | undefined> = [
    (window as { wails?: WailsRuntime }).wails?.Call,
    (window as { _wails?: WailsRuntime })._wails?.Call
  ]
  for (const c of candidates) {
    if (c) return c
  }
  throw new Error('Wails 运行时未就绪')
}

export function startTask(req: StartTaskRequest): Promise<StartTaskResponse> {
  return runtimeCall().ByName<StartTaskResponse>('w497/desktop-wails/adapters/inbound/wails.TestService.StartTask', req)
}

export function stopTask(): Promise<void> {
  return runtimeCall().ByName<void>('w497/desktop-wails/adapters/inbound/wails.TestService.StopTask')
}
