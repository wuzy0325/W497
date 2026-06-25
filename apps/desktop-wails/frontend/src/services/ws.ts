// W497 WebSocket 客户端
//
// 职责：
//   - 连接 ws://127.0.0.1:{wsPort}/ws （端口由 Wails Flags 传入）
//   - 收到消息按 type 路由到对应 store
//   - 心跳超时 / 自动重连（指数退避，封顶 5s）
import { useMetricStore } from '@/stores/metricStore'
import { useDeviceStore, type DeviceStatus } from '@/stores/deviceStore'
import { useTaskStore, type TaskProgress } from '@/stores/taskStore'

/** WS 消息信封 */
interface WSEnvelope {
  type: string
  ts?: string
  data: unknown
}

interface FieldMap {
  [k: string]: number | string | boolean | undefined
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
      route(env)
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

/** 按 type 把消息路由到对应 store。 */
function route(env: WSEnvelope): void {
  switch (env.type) {
    case 'metric.update': {
      const fields = (env.data as { Fields?: FieldMap; fields?: FieldMap } | undefined)?.Fields
        ?? (env.data as { Fields?: FieldMap; fields?: FieldMap } | undefined)?.fields
        ?? (env.data as FieldMap | undefined)
        ?? {}
      useMetricStore.getState().update({
        pressure: numField(fields.pressure),
        temperature: numField(fields.temperature),
        humidity: numField(fields.humidity),
        deltaP: numField(fields.delta_p),
        vDut: numField(fields.v_dut),
        angle: numField(fields.angle),
        freq: numField(fields.freq),
        current: numField(fields.current),
        outputPct: numField(fields.output_pct)
      })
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
      useTaskStore.getState().updateProgress(env.data as TaskProgress)
      break
    }
    default:
      // 暂未消费其他主题
      break
  }
}

function numField(v: unknown): number | undefined {
  return typeof v === 'number' ? v : undefined
}
