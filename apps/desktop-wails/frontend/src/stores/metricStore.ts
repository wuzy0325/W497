// W497 实时指标 store
//
// 订阅 metric.update 推送，集中存放最新一帧物理量。
import { create } from 'zustand'

/** 关键实时指标 */
export interface MetricSnapshot {
  pressure?: number      // Pa
  temperature?: number   // °C
  humidity?: number      // %RH
  density?: number       // kg/m³
  deltaP?: number        // Pa
  vCalc?: number         // m/s
  vDut?: number          // m/s
  vTarget?: number       // m/s
  angle?: number         // °
  freq?: number          // Hz
  current?: number       // A
  outputPct?: number     // %
  updatedAt?: number     // unix ms
}

interface MetricStore extends MetricSnapshot {
  update: (patch: Partial<MetricSnapshot>) => void
  reset: () => void
}

/** 全局指标 store，应被 WS 客户端 update。 */
export const useMetricStore = create<MetricStore>((set) => ({
  update: (patch) => set({ ...patch, updatedAt: Date.now() }),
  reset: () => set({ updatedAt: Date.now() })
}))
