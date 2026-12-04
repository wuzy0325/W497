/**
 * 运动控制器前端类型定义
 *
 * 本文件定义运动控制器相关的前端 TypeScript 类型，与后端 Go 类型
 * (apps/desktop-wails/adapters/outbound/device/motion/profile.go) 通过 JSON 字段对齐。
 *
 * 用途：
 *   - 描述运动控制器配置（MotionControllerProfile / AxisConfig）；
 *   - 上报控制器与各轴的实时状态（MotionControllerStatus / AxisStatus）；
 *   - 提供控制器型号、轴名等枚举常量与默认配置，供 UI 下拉选择与初始化使用。
 *
 * 字段命名约定：
 *   - 接口名使用 PascalCase；
 *   - 字段名使用 camelCase，与后端 JSON tag 对齐；
 *   - 联合类型使用单引号字符串字面量；
 *   - 数值类字段若后端使用指针 + omitempty，则前端标记为可选 (`?:`)。
 */

// ============================================================================
// SubTask 11.1: 控制器型号枚举
// ============================================================================

/**
 * 运动控制器型号字面量。
 *
 * W497 项目运动控制仅使用 B140 一种型号，前端不再暴露型号选择 UI，
 * 因此将类型收窄为单一字面量 'B140-MC'，避免误用其它型号。
 *
 * 后端仍保留 ControllerTypeSimulated 常量用于单元测试（SimulatedController），
 * 但生产路径与前端不会出现该值。
 */
export type MotionControllerType = 'B140-MC';

// ============================================================================
// SubTask 11.2: 轴名、轴类型、位置来源枚举
// ============================================================================

/**
 * 轴名称联合类型（X/Y/Z/U 四轴）。
 */
export type AxisName = 'X' | 'Y' | 'Z' | 'U';

/**
 * 轴类型联合类型。
 *   - 'LINEAR' : 直线轴；
 *   - 'ROTARY' : 旋转轴。
 */
export type AxisKind = 'LINEAR' | 'ROTARY';

/**
 * 位置来源联合类型。
 *   - 'register' : 使用寄存器位置（脉冲累计）；
 *   - 'encoder'  : 使用编码器位置（实际反馈）。
 */
export type PositionSource = 'register' | 'encoder';

// ============================================================================
// SubTask 11.3: 接口定义
// ============================================================================

/**
 * 单个轴的配置。
 *
 * 数值类字段对应后端指针类型 + omitempty 语义，未配置时不出现在 JSON 中，
 * 前端标记为可选 (`?:`)，便于与默认值合并。
 */
export interface AxisConfig {
  /** 轴名称（X/Y/Z/U）。 */
  name: AxisName;
  /** 是否启用该轴。 */
  enabled: boolean;
  /** 轴类型（直线 / 旋转）。 */
  kind: AxisKind;
  /** 每转脉冲数（脉冲/转），如 200 步电机对应 200。 */
  stepsPerRev?: number;
  /** 细分数。 */
  microSteps?: number;
  /** 丝杠螺距（mm），旋转轴可省略。 */
  lead?: number;
  /** 减速比（电机端 : 负载端）。 */
  gearRatio?: number;
  /** 最大速度（单位由轴类型决定：mm/s 或 °/s）。 */
  maxSpeed?: number;
  /** 负向行程限位（最小位置）。 */
  minLimit?: number;
  /** 正向行程限位（最大位置）。 */
  maxLimit?: number;
  /** 电机方向是否反转。 */
  inverted: boolean;
  /** 编码器方向是否反转。 */
  encoderInverted: boolean;
  /** 位置来源（寄存器 / 编码器）。 */
  positionSource: PositionSource;
  /** 编码器刻度（每脉冲对应的物理量）。 */
  encoderScale?: number;
}

/**
 * 运动控制器配置档案。
 *
 * 一个 Profile 描述一台运动控制器的连接参数与各轴配置，
 * 可持久化到配置文件，也可通过 JSON 下发给前端。
 */
export interface MotionControllerProfile {
  /** 控制器唯一标识。 */
  id: string;
  /** 控制器显示名称。 */
  name: string;
  /** 控制器型号。 */
  type: MotionControllerType;
  /** 控制器 IP 地址或主机名。 */
  address: string;
  /** 控制器 TCP 端口。 */
  port: number;
  /** 是否在系统启动时自动连接。 */
  autoConnect: boolean;
  /** 各轴配置列表。 */
  axes: AxisConfig[];
}

/**
 * 单个轴的实时状态。
 */
export interface AxisStatus {
  /** 轴名称。 */
  name: AxisName;
  /** 当前位置（直线轴为 mm，旋转轴为 °）。 */
  position: number;
  /** 目标位置。 */
  targetPosition: number;
  /** 是否正在运动。 */
  moving: boolean;
  /** 是否已回原点。 */
  homed: boolean;
  /** 是否触发正向限位。 */
  posLimit: boolean;
  /** 是否触发负向限位。 */
  negLimit: boolean;
  /** 位置误差（目标位置 - 实际位置）。 */
  positionError: number;
}

/**
 * 控制器实时状态。
 */
export interface MotionControllerStatus {
  /** 控制器唯一标识。 */
  id: string;
  /** 控制器显示名称。 */
  name: string;
  /** 控制器型号。 */
  type: MotionControllerType;
  /** 是否已连接。 */
  connected: boolean;
  /** 是否处于急停状态。 */
  emergencyStopped: boolean;
  /** 各轴实时状态列表。 */
  axes: AxisStatus[];
  /** 最近一次错误描述，无错误时为空（可选）。 */
  lastError?: string;
}

// ============================================================================
// SubTask 11.4: 导出常量
// ============================================================================

/**
 * 全部轴名称列表，供 UI 下拉选择与遍历使用。
 */
export const AXIS_NAMES: AxisName[] = ['X', 'Y', 'Z', 'U'];

/**
 * B140 控制器默认 TCP 端口（Galil DMC-B140-M 控制器 ASCII 协议默认端口）。
 *
 * 历史上此处曾通过 CONTROLLER_TYPES 数组按型号联动端口；当前 W497 项目
 * 仅使用 B140 一种型号，型号选择 UI 已移除，端口默认值直接以常量暴露。
 */
export const B140_DEFAULT_PORT = 23;

/**
 * 默认轴配置。
 *
 * 用于新建轴时的初始值，按旋转轴（ROTARY）典型参数预设：
 *   - 200 步/转、8 细分、减速比 1:1；
 *   - 行程 0° ~ 360°、最大速度 10°/s；
 *   - 位置来源为寄存器。
 *
 * 复制后需根据实际轴名（name）与方向（inverted/encoderInverted）调整。
 */
export const DEFAULT_AXIS_CONFIG: AxisConfig = {
  name: 'U',
  enabled: true,
  kind: 'ROTARY',
  stepsPerRev: 200,
  microSteps: 8,
  gearRatio: 1,
  maxSpeed: 10,
  minLimit: 0,
  maxLimit: 360,
  inverted: false,
  encoderInverted: false,
  positionSource: 'register',
};
