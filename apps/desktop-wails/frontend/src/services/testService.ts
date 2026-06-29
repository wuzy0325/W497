// W497 测试任务 / 控制服务（前端 → Wails 后端）
//
// 通过 Wails 运行时 `Call.ByName` 调用后端注册的方法。
// 任何接口若后端尚未实现，前端在调用处自行处理 `Promise.reject`。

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

export interface PidGains {
  kp: number
  ki: number
  kd: number
}

export type ControlMode = 'auto' | 'manual'

interface WailsRuntimeCall {
  ByName: <T>(name: string, ...args: unknown[]) => Promise<T>
}

interface WailsRuntime {
  Call?: WailsRuntimeCall
}

// 获取 Wails 运行时；若未就绪则抛错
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

const SVC_TASK = 'w497/desktop-wails/adapters/inbound/wails.TestService'
const SVC_DEVICE = 'w497/desktop-wails/adapters/inbound/wails.DeviceService'

// ===== 任务生命周期 =====

export function startTask(req: StartTaskRequest): Promise<StartTaskResponse> {
  return runtimeCall().ByName<StartTaskResponse>(`${SVC_TASK}.StartTask`, req)
}

export function stopTask(): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_TASK}.StopTask`)
}

// ===== PID 在线调参（FR-PID-03） =====

export function setPidGains(gains: PidGains): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_TASK}.SetPidGains`, gains)
}

// ===== 手/自动模式切换（FR-INV-04/05） =====

export function setControlMode(mode: ControlMode, manualOutput?: number): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_TASK}.SetControlMode`, { mode, manualOutput })
}

// ===== 运动控制：jog / 急停 / 复位（FR-MOT-03 / FR-EXC-01/02） =====

export interface JogRequest {
  axisId: string
  deltaDeg: number
}

export function jog(req: JogRequest): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_DEVICE}.Jog`, req)
}

export function moveTo(axisId: string, angleDeg: number): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_DEVICE}.MoveTo`, { axisId, angleDeg })
}

export function emergencyStop(): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_DEVICE}.EmergencyStop`)
}

export function resetEmergencyStop(): Promise<void> {
  return runtimeCall().ByName<void>(`${SVC_DEVICE}.ResetEmergencyStop`)
}
