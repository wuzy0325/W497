// W497 事件日志服务（前端 → Wails EventService）
//
// 与实时 WebSocket 流（event.log）互补：本服务负责拉取持久化的历史事件。

export interface EventLogQuery {
  limit?: number
  level?: '' | 'all' | 'info' | 'warn' | 'error'
  keyword?: string
}

export interface EventLogDTO {
  timestamp: string
  source: string
  level: string
  message: string
  detailJson?: string
}

interface WailsRuntimeCall {
  ByName: <T>(name: string, ...args: unknown[]) => Promise<T>
}

interface WailsRuntime {
  Call?: WailsRuntimeCall
}

// 与其它 service 保持一致：从 window.wails 或 window._wails 获取 Call 入口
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

const SVC = 'w497/desktop-wails/adapters/inbound/wails.EventService'

// 拉取持久化历史事件日志。
//
// 后端规则：
//   - limit ≤ 0 时仓储自动使用默认值 50
//   - level === 'all' 或为空时不过滤
//   - keyword 在后端做大小写不敏感子串匹配
export function listRecentEvents(query: EventLogQuery = {}): Promise<EventLogDTO[]> {
  return runtimeCall().ByName<EventLogDTO[]>(`${SVC}.ListRecent`, {
    limit: query.limit ?? 100,
    level: query.level ?? '',
    keyword: query.keyword ?? ''
  })
}
