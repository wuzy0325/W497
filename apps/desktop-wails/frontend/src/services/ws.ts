// W497 WebSocket 客户端
//
// 职责：
//   - 连接 ws://127.0.0.1:{wsPort}/ws （端口由 Wails Flags 传入）
//   - 收到消息按 type 路由到对应 store
//   - onclose 自动重连（指数退避，封顶 5s）
//     注：当前未启用应用层 ping/pong 心跳；本地 Wails 链路 RTT 极短，
//     连接异常会立即触发 onclose 走重连逻辑。
import { useMetricStore, type MetricSnapshot } from '@/stores/metricStore'
import { useDeviceStore, type DeviceStatus } from '@/stores/deviceStore'
import { useTaskStore, type TaskEvent, type TaskProgress, type TaskPointResult } from '@/stores/taskStore'
import type { MotionControllerStatus } from '../shared/types/motion'

/** WS 消息信封 */
interface WSEnvelope {
  type: string
  ts?: string
  data: unknown
}

interface EventPayload {
  taskId?: string
  TaskID?: string
  level?: string
  Level?: string
  message?: string
  Message?: string
  time?: string
  Time?: string
  ts?: string
  TS?: string
}

let ws: WebSocket | null = null
let backoff = 200
const MAX_BACKOFF = 5000

// 重连次数追踪：达到上限后停止重连，避免后端长期不可达时无限重试。
let reconnectAttempts = 0
const MAX_RECONNECT_ATTEMPTS = 10

// ============================================================================
// 类型守卫（type guard）：替代路由分支中的 `as` 断言，先校验结构再窄化类型
// ============================================================================

/**
 * 判断 payload 是否为 device.status 事件结构。
 *
 * 仅校验为非空对象，字段存在性由调用方按需检查；
 * 不强约束字段类型，避免后端字段增减导致误判。
 */
function isDeviceStatusPayload(
  d: unknown
): d is { id?: string; type?: string; status?: string; fields?: Record<string, number> } {
  return typeof d === 'object' && d !== null
}

/**
 * 判断 payload 是否为 motion.status 事件结构。
 *
 * 仅校验 controllers 字段存在且为数组；
 * 数组元素的具体类型由调用方在使用处进一步窄化。
 */
function isMotionStatusPayload(d: unknown): d is { controllers: unknown[] } {
  if (typeof d !== 'object' || d === null) return false
  const obj = d as Record<string, unknown>
  return Array.isArray(obj.controllers)
}

// motion.status 事件订阅者集合。
//
// 设计说明：
//   - 与 metric.update / device.status 等直接调用 store 的路由不同，
//     motion.status 采用 listener 模式：motionStore 在挂载时订阅、
//     卸载时取消订阅，避免 ws.ts → motionStore 的循环依赖；
//   - emitMotionStatus 在 routeWSEnvelope 的 'motion.status' 分支中
//     被调用，将最新的控制器状态数组分发给所有已注册的 listener。
const motionStatusListeners = new Set<(controllers: MotionControllerStatus[]) => void>()

/**
 * 订阅 WS motion.status 事件。
 *
 * @param listener 接收控制器状态数组的回调函数
 * @returns 取消订阅函数（调用后移除该 listener），符合AttachStatusListener 返回契约
 */
export function subscribeMotionStatus(
  listener: (controllers: MotionControllerStatus[]) => void
): () => void {
  motionStatusListeners.add(listener)
  return () => {
    motionStatusListeners.delete(listener)
  }
}

/**
 * 内部方法：将 motion.status 推送的状态数组广播给所有订阅者。
 *
 * 遍历 listener 集合时对每个回调进行 try/catch 隔离，
 * 避免单个 listener 抛错影响其他订阅者收到事件。
 */
function emitMotionStatus(controllers: MotionControllerStatus[]): void {
  for (const listener of motionStatusListeners) {
    try {
      listener(controllers)
    } catch {
      // 静默忽略单个 listener 异常，避免影响其他订阅者
    }
  }
}

/** 从 Wails Flags 获取 WS 端口；若无则用默认 9080（开发态调试用）。 */
function getWsPort(): number {
  // Wails v3 把 Flags 暴露在 globalThis.wails 上；当前 alpha API 可能为
  // (window as any).wails?.flags?.wsPort 或 (window as any)._wails?.flags?.wsPort
  // 为兼容性，遍历多种位置。
  const candidates: Array<unknown> = [
    (window as { wails?: { flags?: { wsPort?: number } } }).wails?.flags?.wsPort,
    (window as { _wails?: { flags?: { wsPort?: number } } })._wails?.flags?.wsPort
  ]
  for (const c of candidates) {
    if (typeof c === 'number' && c > 0) return c
  }
  return 9080
}

/** 启动 WebSocket 客户端，注册到全局。 */
export function startWebSocketClient(): void {
  connect()
}

function connect(): void {
  const port = getWsPort()
  const url = `ws://127.0.0.1:${port}/ws`
  ws = new WebSocket(url)

  ws.onopen = () => {
    // 连接成功，重置指数退避与重连计数
    backoff = 200
    reconnectAttempts = 0
  }
  ws.onmessage = (ev: MessageEvent<string>) => {
    try {
      const env = JSON.parse(ev.data) as WSEnvelope
      routeWSEnvelope(env)
    } catch {
      // 静默忽略畸形消息
    }
  }
  ws.onclose = () => scheduleReconnect()
  ws.onerror = () => {
    try {
      ws?.close()
    } catch {
      // ignore
    }
  }
}

function scheduleReconnect(): void {
  // 达到最大重连次数后停止重连，避免后端长期不可达时无限重试。
  if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
    console.warn('[ws] 已达最大重连次数，停止重连')
    return
  }
  reconnectAttempts++
  const delay = backoff
  backoff = Math.min(backoff * 2, MAX_BACKOFF)
  window.setTimeout(connect, delay)
}

/** 只将 src 中存在（非 undefined）的字段写入 store，避免覆盖其他线程推送的字段。 */
function applyFields(
  src: Record<string, unknown>,
  mappings: Array<[string, keyof MetricSnapshot]>
): void {
  const patch: Partial<MetricSnapshot> = {}
  for (const [srcKey, storeKey] of mappings) {
    const v = numField(src[srcKey])
    if (v !== undefined) {
      ;(patch as Record<string, number | undefined>)[storeKey as string] = v
    }
  }
  if (Object.keys(patch).length > 0) {
    useMetricStore.getState().update(patch)
  }
}

/** 按 type 把消息路由到对应 store。 */
export function routeWSEnvelope(env: WSEnvelope): void {
  switch (env.type) {
    case 'metric.update': {
      const src = extractFields(env.data)
      applyFields(src, [
        // 主仪表盘大气压只认压力扫描阀 CH1 换算的 env_pressure（Pa），
        // 忽略 env_sensor / CDP 等设备推送的通用 pressure 字段，避免互相覆盖。
        ['env_pressure', 'pressure'],
        ['temperature', 'temperature'],
        ['humidity', 'humidity'],
        ['dewpoint', 'dewpoint'],
        ['delta_p', 'deltaP'],
        ['v_calc', 'vCalc'],
        ['v_dut', 'vDut'],
        ['v_target', 'vTarget'],
        ['angle', 'angle'],
        ['freq', 'freq'],
        ['current', 'current'],
        ['output_pct', 'outputPct']
      ])
      break
    }
    case 'device.status': {
      // 使用 type guard 替代 as 断言：先确认 payload 为非空对象，
      // 再按需读取字段；status 字段经 DeviceStatus 类型断言写入 store。
      if (isDeviceStatusPayload(env.data)) {
        const d = env.data
        if (d.id && d.type && d.status) {
          useDeviceStore.getState().upsert({
            id: d.id,
            type: d.type,
            status: d.status as DeviceStatus
          })
        }
        // 压力扫描阀是主仪表盘大气压的唯一来源；离线/异常时清除旧值，避免前端残留。
        if (d.type === 'pressure_scanner' && d.status !== 'online') {
          useMetricStore.getState().update({ pressure: undefined })
        }
      }
      break
    }
    case 'motion.status': {
      // 后端推送运动控制器状态数组（payload.controllers），
      // 转发给所有通过 subscribeMotionStatus 注册的订阅者。
      // type guard 确认 controllers 为数组后，窄化为具体状态类型传给 emit。
      if (isMotionStatusPayload(env.data)) {
        emitMotionStatus(env.data.controllers as MotionControllerStatus[])
      }
      break
    }
    case 'task.progress': {
      useTaskStore.getState().updateProgress(normalizeProgress(env.data))
      break
    }
    case 'pid.debug': {
      const src = env.data as Record<string, unknown>
      applyFields(src, [
        ['feedback', 'vCalc'],
        ['v_calc', 'vCalc'],
        ['setpoint', 'vTarget'],
        ['v_target', 'vTarget'],
        ['freq', 'freq'],
        // PID 下发值单位是 Hz，不是百分比，不得写入 outputPct
        ['output_hz', 'pidOutputHz'],
        ['error', 'pidError'],
        ['e', 'pidError'],
        ['p', 'pidP'],
        ['i', 'pidI'],
        ['d', 'pidD'],
        ['u', 'pidU']
      ])
      break
    }
    case 'estop.status': {
      // FR-EXC-01/02：后端推送急停状态（active=true 表示触发中，false 表示已复位）
      const d = env.data as { active?: boolean }
      if (typeof d.active === 'boolean') {
        useTaskStore.getState().setEstopActive(d.active)
      }
      break
    }
    case 'event.log': {
      const event = normalizeEvent(env.data)
      if (event.message) {
        useTaskStore.getState().appendEvent(event)
      }
      break
    }
    default:
      break
  }
}

function normalizeProgress(data: unknown): TaskProgress {
  const p = data as Partial<TaskProgress> & {
    TaskID?: string
    Status?: string
    Stage?: string
    CurrentIndex?: number
    Total?: number
    Percent?: number
    Message?: string
    CurrentAngle?: number
    TargetVelocity?: number
    TaskName?: string
    Name?: string
    name?: string
    Points?: TaskPointResult[]
  }
  return {
    taskId: p.taskId ?? p.TaskID,
    status: p.status ?? p.Status ?? 'unknown',
    stage: p.stage ?? p.Stage,
    currentIndex: p.currentIndex ?? p.CurrentIndex,
    total: p.total ?? p.Total,
    percent: p.percent ?? p.Percent,
    message: p.message ?? p.Message,
    currentAngle: p.currentAngle ?? p.CurrentAngle,
    targetVelocity: p.targetVelocity ?? p.TargetVelocity,
    taskName: p.taskName ?? p.TaskName ?? p.Name ?? p.name,
    points: p.points ?? p.Points
  }
}

function normalizeEvent(data: unknown): TaskEvent {
  const e = data as EventPayload
  return {
    taskId: e.taskId ?? e.TaskID,
    level: e.level ?? e.Level,
    message: e.message ?? e.Message ?? '',
    time: e.time ?? e.Time ?? e.ts ?? e.TS
  }
}

function numField(v: unknown): number | undefined {
  return typeof v === 'number' ? v : undefined
}

/**
 * 从 envelope.data 抽取字段表。
 *
 * 后端在不同消息格式下使用三种字段命名：
 *   1. zap 默认大写："Fields"
 *   2. json tag 小写："fields"
 *   3. 扁平结构：data 本身就是字段对象
 *
 * 集中在此处兜底，避免散落的三连 fallback 表达式。
 */
function extractFields(data: unknown): Record<string, unknown> {
  if (!data || typeof data !== 'object') return {}
  const d = data as { Fields?: unknown; fields?: unknown }
  if (d.Fields && typeof d.Fields === 'object') return d.Fields as Record<string, unknown>
  if (d.fields && typeof d.fields === 'object') return d.fields as Record<string, unknown>
  return data as Record<string, unknown>
}
