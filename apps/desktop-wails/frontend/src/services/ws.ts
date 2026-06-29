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
    backoff = 200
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
        ['pressure', 'pressure'],
        ['temperature', 'temperature'],
        ['humidity', 'humidity'],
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
      const d = env.data as { id?: string; type?: string; status?: string }
      if (d.id && d.type && d.status) {
        useDeviceStore.getState().upsert({
          id: d.id,
          type: d.type,
          status: d.status as DeviceStatus
        })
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
        ['output', 'outputPct'],
        ['output_pct', 'outputPct'],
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
