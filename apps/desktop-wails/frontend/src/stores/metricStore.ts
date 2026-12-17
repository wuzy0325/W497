// metricStore: 实时遥测数据 + 趋势缓冲
//
// 数据由 services/ws.ts 在收到 metric.update / pid.debug 消息时增量推送。
// 增量更新原则：未在该次消息出现的字段保留旧值，避免不同采集源互相覆盖。
import { create } from 'zustand'

/** 单次遥测快照（合并多源数据） */
export interface MetricSnapshot {
  pressure?: number     // 大气压 Pa（压力扫描阀 CH1 env_pressure，前端展示换算为 kPa）
  temperature?: number  // 温度 ℃（来自 envsensor Driver.ReadOnce）
  humidity?: number     // 湿度 %RH（来自 envsensor Driver.ReadOnce）
  dewpoint?: number     // 露点 ℃（来自 envsensor Driver.ReadOnce，HMP60/HMP110 派生量）
  deltaP?: number       // 差压 Pa
  vCalc?: number        // 经过气压/温度补偿后的实测风速 m/s
  vDut?: number         // 被测设备读回的风速 m/s
  vRaw?: number         // 风速传感器原始值 m/s
  vTarget?: number      // 目标风速 m/s
  angle?: number        // 当前角度 °
  freq?: number         // 变频器频率 Hz
  current?: number      // 变频器电流 A
  outputPct?: number    // PID 输出百分比

  // PID 调试字段（FR-PID-06）
  pidError?: number     // 误差 e = vTarget - vCalc
  pidP?: number         // 比例项贡献
  pidI?: number         // 积分项贡献
  pidD?: number         // 微分项贡献
  pidU?: number         // 控制器总输出 u
  pidOutputHz?: number  // PID 输出频率（Hz），现场频率给定单位

  ts?: number           // 最近一次更新时间（毫秒）
}

/** 趋势缓冲点（用于实时折线图） */
export interface TrendPoint {
  ts: number
  vCalc?: number
  vTarget?: number
  vDut?: number
}

// 趋势窗口最大长度（采样上限 10 Hz × 60s + 缓冲）
const TREND_MAX = 600

interface MetricStore {
  snapshot: MetricSnapshot
  trend: TrendPoint[]
  /** 增量更新字段；只有在 patch 中显式赋值的字段会写入。 */
  update: (patch: Partial<MetricSnapshot>) => void
  /** 主动重置（任务结束或断开重连时调用） */
  reset: () => void
}

export const useMetricStore = create<MetricStore>((set) => ({
  snapshot: {},
  trend: [],
  update: (patch) =>
    set((s) => {
      const now = Date.now()
      const nextSnap: MetricSnapshot = { ...s.snapshot, ...patch, ts: now }
      // 若包含风速类字段，追加到趋势缓冲
      let nextTrend = s.trend
      if (
        patch.vCalc !== undefined ||
        patch.vTarget !== undefined ||
        patch.vDut !== undefined
      ) {
        const point: TrendPoint = {
          ts: now,
          vCalc: nextSnap.vCalc,
          vTarget: nextSnap.vTarget,
          vDut: nextSnap.vDut
        }
        nextTrend = [...s.trend, point]
        if (nextTrend.length > TREND_MAX) {
          nextTrend = nextTrend.slice(nextTrend.length - TREND_MAX)
        }
      }
      return { snapshot: nextSnap, trend: nextTrend }
    }),
  reset: () => set({ snapshot: {}, trend: [] })
}))
