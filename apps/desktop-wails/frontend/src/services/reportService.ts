// W497 历史记录 / 报表导出服务（前端 → Wails ReportService）
//
// 通过 Wails 运行时 `Call.ByName` 调用后端注册的方法。
// 与 testService 复用同一种调用约定，但单独抽出便于按页面拆分依赖。

import { runtimeCall } from '../shared/wailsRuntime'

export interface HistoryQuery {
  operator?: string
  dutSn?: string
  passed?: '' | 'true' | 'false'
}

export interface TaskSummaryDTO {
  id: string
  code: string
  name: string
  operator: string
  dutSn: string
  status: string
  conclusion: string
  createdAt: string
  startAt?: string
  endAt?: string
  pointCount: number
  targetVelocity: number
}

export interface PointResultDTO {
  pointIndex: number
  angleDeg: number
  displacementM: number
  vCalcAvg: number
  vDUTAvg: number
  devAbs: number
  devRel: number
  stddev: number
  sampleCount: number
  stableState: string
  passed: boolean
}

export interface TaskDetailDTO {
  summary: TaskSummaryDTO
  points: PointResultDTO[]
}

export interface ExportResultDTO {
  outputPath: string
  sizeBytes: number
}

const SVC = 'w497/desktop-wails/adapters/inbound/wails.ReportService'

// 查询任务列表
export function listTasks(query: HistoryQuery = {}): Promise<TaskSummaryDTO[]> {
  return runtimeCall<TaskSummaryDTO[]>(SVC, 'ListTasks', {
    operator: query.operator ?? '',
    dutSn: query.dutSn ?? '',
    passed: query.passed ?? ''
  })
}

// 查询任务详情
export function getTaskDetail(taskID: string): Promise<TaskDetailDTO> {
  return runtimeCall<TaskDetailDTO>(SVC, 'GetTaskDetail', taskID)
}

// 导出任务为 Excel；outputPath 为空时由后端使用默认路径
export function exportTask(taskID: string, outputPath = ''): Promise<ExportResultDTO> {
  return runtimeCall<ExportResultDTO>(SVC, 'ExportTask', taskID, outputPath)
}
