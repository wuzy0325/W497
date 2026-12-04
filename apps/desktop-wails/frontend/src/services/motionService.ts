// W497 运动控制器前端服务（前端 → Wails 后端）
//
// 通过共享的 Wails 运行时封装 `runtimeCall` 调用后端 MotionService 暴露的方法，
// 覆盖运动控制器的配置管理、连接管理、运动控制、急停/复位、状态查询等场景。
//
// 设计说明：
//   - 运行时调用统一抽取到 ../shared/wailsRuntime.ts，避免与 cdpService / testService
//     重复实现 Call.ByName 探测逻辑；
//   - 所有方法均通过变参形式调用 `runtimeCall<T>(SVC, methodName, ...args)`，
//     由 Wails 运行时完成 JSON 序列化并转发至后端；
//   - 类型定义统一来自 `../shared/types/motion`，与后端 Go 类型字段对齐。

import type {
  AxisName,
  MotionControllerProfile,
  MotionControllerStatus
} from '../shared/types/motion'
import { runtimeCall } from '../shared/wailsRuntime'

// 后端 MotionService 在 Wails 路由中的服务名前缀
const SVC_MOTION = 'w497/desktop-wails/adapters/inbound/wails.MotionService'

// ============================================================================
// SubTask 12.3: Profile 管理
// ============================================================================

/**
 * 列出全部运动控制器配置档案。
 *
 * @returns 全部 Profile 列表；若无任何配置则返回空数组。
 */
export function listProfiles(): Promise<MotionControllerProfile[]> {
  return runtimeCall<MotionControllerProfile[]>(SVC_MOTION, 'MotionListProfiles')
}

/**
 * 新增或更新运动控制器配置档案。
 *
 * 若 `profile.id` 在后端已存在则更新，否则新增。
 *
 * @param profile 控制器配置档案。
 */
export function upsertProfile(profile: MotionControllerProfile): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionUpsertProfile', profile)
}

/**
 * 删除指定 ID 的运动控制器配置档案。
 *
 * @param id 控制器唯一标识。
 */
export function deleteProfile(id: string): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionDeleteProfile', id)
}

// ============================================================================
// SubTask 12.4: 连接管理
// ============================================================================

/**
 * 连接指定 ID 的运动控制器。
 *
 * @param id 控制器唯一标识。
 */
export function connect(id: string): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionConnect', id)
}

/**
 * 断开指定 ID 的运动控制器连接。
 *
 * @param id 控制器唯一标识。
 */
export function disconnect(id: string): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionDisconnect', id)
}

// ============================================================================
// SubTask 12.5: 运动控制
// ============================================================================

/**
 * 控制指定轴移动到绝对目标位置。
 *
 * @param id       控制器唯一标识。
 * @param axis     轴名称（X/Y/Z/U）。
 * @param position 目标位置（直线轴为 mm，旋转轴为 °）。
 */
export function moveTo(id: string, axis: AxisName, position: number): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionMoveTo', id, axis, position)
}

/**
 * 控制指定轴相对当前位置移动指定增量。
 *
 * @param id    控制器唯一标识。
 * @param axis  轴名称（X/Y/Z/U）。
 * @param delta 位移增量（直线轴为 mm，旋转轴为 °，可正可负）。
 */
export function moveBy(id: string, axis: AxisName, delta: number): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionMoveBy', id, axis, delta)
}

/**
 * 以指定速度点动（Jog）指定轴。
 *
 * @param id       控制器唯一标识。
 * @param axis     轴名称（X/Y/Z/U）。
 * @param velocity 目标速度（直线轴为 mm/s，旋转轴为 °/s，可正可负）。
 */
export function jog(id: string, axis: AxisName, velocity: number): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionJog', id, axis, velocity)
}

// ============================================================================
// SubTask 12.6: 其他操作（回原点 / 停止 / 急停 / 复位 / 定义位置）
// ============================================================================

/**
 * 控制指定轴执行回原点（Home）操作。
 *
 * @param id   控制器唯一标识。
 * @param axis 轴名称（X/Y/Z/U）。
 */
export function home(id: string, axis: AxisName): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionHome', id, axis)
}

/**
 * 停止指定轴的运动。
 *
 * 当 `axis` 传入空字符串时，由后端解释为停止全部轴。
 *
 * @param id   控制器唯一标识。
 * @param axis 轴名称（X/Y/Z/U），或空字符串表示全部轴。
 */
export function stop(id: string, axis: AxisName | ''): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionStop', id, axis)
}

/**
 * 触发指定控制器的急停（Emergency Stop）。
 *
 * 急停后控制器进入急停状态，需调用 `resetEmergencyStop` 复位后方可继续运动。
 *
 * @param id 控制器唯一标识。
 */
export function emergencyStop(id: string): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionEmergencyStop', id)
}

/**
 * 复位指定控制器的急停状态。
 *
 * @param id 控制器唯一标识。
 */
export function resetEmergencyStop(id: string): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionResetEmergencyStop', id)
}

/**
 * 定义指定轴的当前位置为给定值（设置坐标原点偏置）。
 *
 * @param id       控制器唯一标识。
 * @param axis     轴名称（X/Y/Z/U）。
 * @param position 要设定的当前位置值（直线轴为 mm，旋转轴为 °）。
 */
export function definePosition(id: string, axis: AxisName, position: number): Promise<void> {
  return runtimeCall<void>(SVC_MOTION, 'MotionDefinePosition', id, axis, position)
}

// ============================================================================
// SubTask 12.7: 状态查询
// ============================================================================

/**
 * 查询全部运动控制器的实时状态。
 *
 * 后端返回所有已注册控制器（无论是否已连接）的状态列表，
 * 前端可据此刷新 UI 上的连接指示与各轴位置。
 *
 * @returns 控制器状态列表；若无控制器则返回空数组。
 */
export function getStatus(): Promise<MotionControllerStatus[]> {
  return runtimeCall<MotionControllerStatus[]>(SVC_MOTION, 'MotionGetStatus')
}
