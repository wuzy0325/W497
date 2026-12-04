# 添加 B140 运动控制器驱动与 UI 增强 Spec

## Why

当前 W497 项目运动控制器驱动 `apps/desktop-wails/adapters/outbound/device/motion/driver.go` 仅有 TCP 连接骨架，`ReadOnce`/`WriteOnce` 直接返回"协议未实现"错误；前端 `MotionPage.tsx` 仅提供简化版 4 轴 jog/绝对定位 UI，缺乏控制器 profile 管理、连接配置、轴配置、回零、急停复位、限位监视等关键能力。

参考 `motion-controller` 项目的 B140（Galil DMC-B140-M，TCP ASCII 协议）成熟实现，将运动控制器驱动落地，并同步重构前端 UI 以满足 SRS-v2 §3.6 FR-MOT-01~06 与 §3.10 FR-EXC-01/02 的功能要求。

## What Changes

### 后端（Go）

- **新增** `motion/b140/protocol.go`：B140 Galil DMC ASCII 协议常量与命令构造工具（轴映射 X→A/Y→B/Z→C/U→D，命令以 `\r` 结尾，响应 `:` 成功 / `?` 失败）
- **新增** `motion/b140/controller.go`：完整实现 `MotionController` 行为，包含 Connect/Disconnect/MoveTo/MoveBy/Jog/Home/Stop/EmergencyStop/ResetEmergencyStop/DefinePosition/Status，支持方向反转（`MT=-2`、`CE=2`）、位置源（register/encoder）、编码器补偿
- **新增** `motion/profile.go`：`MotionControllerProfile` 配置结构（ID/Name/Type/Address/Port/AutoConnect/Axes 多轴），与参考代码 `shared/device-sdk/go/motion/core/types.go` 字段对齐
- **新增** `motion/store.go`：Profile YAML 持久化（`%APPDATA%/W497/motion-profiles.yaml`），支持 Load/Save/Upsert/Delete
- **重构** `motion/driver.go`：将 `Driver` 改造为多控制器类型的分发器；通过 `DeviceConfig.Options["controllerType"]` 选择具体实现（`b140` / `simulated` / `mock`），未指定时回退 `mock` 保持兼容
- **扩展** `motion/driver.go`：`ReadOnce` 返回 `ports.Reading.Fields` 包含 `angle`/`target`/`moving`/`homed`/`posLimit`/`negLimit`；`WriteOnce` 支持 `move_to`/`move_by`/`jog`/`home`/`stop`/`estop`/`reset_estop`/`define_position` 命令
- **新增** `application/motion/usecase.go`：`MotionManager` 编排层，管理多个控制器实例的生命周期与状态轮询（独立 goroutine，100ms 节拍，满足用户规则 9）
- **新增** `adapters/inbound/wails/motion_service.go`：Wails Service 暴露 `MotionListProfiles`/`MotionUpsertProfile`/`MotionDeleteProfile`/`MotionConnect`/`MotionDisconnect`/`MotionMoveTo`/`MotionMoveBy`/`MotionJog`/`MotionHome`/`MotionStop`/`MotionEmergencyStop`/`MotionResetEmergencyStop`/`MotionDefinePosition`/`MotionGetStatus`
- **扩展** `adapters/inbound/wails/app.go`：在 `Startup` 中初始化 `MotionManager` 与 `MotionService`，注入到 Wails 应用
- **扩展** `adapters/inbound/wsx/hub.go`（如需要）：广播 `motion.status` 事件，100ms 节拍推送所有控制器状态
- **扩展** `main.go`：注册 `MotionService` 为 Wails 服务
- **修改** `factory.go`：`motion` 驱动分支根据 `controllerType` 创建对应驱动实例

### 前端（React + TypeScript + Ant Design）

- **新增** `frontend/src/shared/types/motion.ts`：`MotionControllerType`/`AxisName`/`AxisKind`/`PositionSource`/`AxisConfig`/`MotionControllerProfile`/`AxisStatus`/`MotionControllerStatus` 类型定义，与后端 Go 结构对齐
- **新增** `frontend/src/services/motionService.ts`：封装 Wails 调用（`listProfiles`/`upsertProfile`/`deleteProfile`/`connect`/`disconnect`/`moveTo`/`moveBy`/`jog`/`home`/`stop`/`emergencyStop`/`resetEmergencyStop`/`definePosition`/`getStatus`）
- **新增** `frontend/src/stores/motionStore.ts`：Zustand store，维护 profiles 列表、当前选中 ID、各控制器实时状态、操作 pending 标记；订阅 WS `motion.status` 事件
- **重构** `frontend/src/features/motion/MotionPage.tsx`：参考 `MotionControlPanel.vue` 设计，分为左侧 Profile 侧栏 + 右侧主面板
  - 侧栏：Profile 列表（含连接状态点）、"配置"按钮打开配置弹窗
  - 主面板头部：控制器名称/类型徽章/连接状态/连接/断开/停止/急停按钮组
  - 主面板内容：4 轴卡片网格，每张卡片含位置读数（含历史梯度条）、监视区（限位指示 + 归零/停止）、点动区（步进按钮）、定位区（目标输入 + 移动按钮，含限位校验）
  - 错误/急停告警横幅
- **新增** `frontend/src/features/motion/MotionControllerConfigDialog.tsx`：控制器配置弹窗
  - 基本信息：ID/名称/类型（B140-MC/SIMULATED-MC/WTNMC4A-MC）/地址/端口/自动连接
  - 轴配置卡片：每轴 enabled/kind(线性/旋转)/stepsPerRev/microSteps/lead/gearRatio/maxSpeed/minLimit/maxLimit/inverted/encoderInverted/positionSource/encoderScale
- **修改** `frontend/src/features/dashboard/panels/MotionSummaryPanel.tsx`：保留 4 按钮 jog 简化交互；当 motion profile 中第一根启用轴非默认 `motion-1.axis0` 时，自动选用该轴
- **修改** `frontend/src/features/settings/SettingsPage.tsx`：新增"运动控制全局参数"区块（默认 jog 步长、默认定位速度、急停复位确认开关）
- **修改** `frontend/src/features/dashboard/DashboardPage.tsx`：在挂载时调用 `motionStore.refreshProfiles()` 以确保 Dashboard 的 jog 操作能命中正确轴

### 数据契约（前后端对齐）

- `MotionControllerProfile` JSON 字段：`id`/`name`/`type`/`address`/`port`/`autoConnect`/`axes[]`
- `AxisConfig` JSON 字段：`name`/`enabled`/`kind`/`stepsPerRev`/`microSteps`/`lead`/`gearRatio`/`maxSpeed`/`minLimit`/`maxLimit`/`inverted`/`encoderInverted`/`positionSource`/`encoderScale`
- `MotionControllerStatus` JSON 字段：`id`/`name`/`type`/`connected`/`emergencyStopped`/`axes[]`/`lastError`
- `AxisStatus` JSON 字段：`name`/`position`/`moving`/`homed`/`posLimit`/`negLimit`/`positionError`
- WS 事件 `motion.status`：`{ controllers: MotionControllerStatus[] }`，100ms 节拍

## Impact

- **Affected specs**：SRS-v2 §3.6 FR-MOT-01~06（运动控制）、§3.10 FR-EXC-01/02（异常处理）、§3.11 FR-SYS-02/03（系统状态与设备在线汇总）、§11 TBD-02（回零策略，本 spec 暂采用"上电机械零点 = 当前位置 + DefinePosition(0)"假设）
- **Affected code**:
  - 后端：`apps/desktop-wails/adapters/outbound/device/motion/`（重构 + 新增子包）、`apps/desktop-wails/application/motion/`（新增）、`apps/desktop-wails/adapters/inbound/wails/`（新增 MotionService + 扩展 App）、`apps/desktop-wails/adapters/outbound/device/factory.go`（修改 motion 分支）、`apps/desktop-wails/main.go`（注册服务）
  - 前端：`apps/desktop-wails/frontend/src/features/motion/`（重构 MotionPage + 新增配置弹窗）、`apps/desktop-wails/frontend/src/features/dashboard/panels/MotionSummaryPanel.tsx`、`apps/desktop-wails/frontend/src/features/settings/SettingsPage.tsx`、`apps/desktop-wails/frontend/src/shared/types/motion.ts`（新增）、`apps/desktop-wails/frontend/src/services/motionService.ts`（新增）、`apps/desktop-wails/frontend/src/stores/motionStore.ts`（新增）
- **BREAKING**：无。旧 `motion` driver 的 `ReadOnce`/`WriteOnce` 此前直接返回错误，无任何业务依赖；本次重构保留 `DeviceConfig.Options["host"]/["port"]` 兼容入口，新增 `controllerType` 选择项
- **依赖**：新增 `gopkg.in/yaml.v3` Go 依赖（用于 Profile 持久化）；前端无新依赖（复用 antd / zustand / recharts）

## ADDED Requirements

### Requirement: B140 运动控制器驱动

系统 SHALL 提供 Galil DMC-B140-M TCP ASCII 协议的完整驱动实现，覆盖连接、断开、绝对定位、相对定位、点动、回零、停止、急停、急停复位、位置定义、状态读取共 11 项操作。

#### Scenario: B140 控制器建立连接

- **WHEN** 用户在前端点击"连接"按钮，调用 `MotionConnect(profileId)`
- **THEN** 后端通过 TCP 拨号到 `profile.Address:profile.Port`（默认端口 23）
- **AND** 连接成功后发送 `SH`（Servo Here）使能伺服
- **AND** 根据每轴 `inverted` 配置发送 `MT<轴>=±2` + `CE<轴>=0/2`
- **AND** 控制器状态变为 `connected=true`，WS 推送 `motion.status` 事件

#### Scenario: B140 绝对定位

- **WHEN** 调用 `MotionMoveTo(profileId, axis, position)`
- **WHEN** 目标位置在 `[minLimit, maxLimit]` 范围内
- **THEN** 驱动依次发送 `SP<轴>=<速度>`（设置速度）→ `PA<轴>=<脉冲>`（绝对位置，工程单位经 `EngineeringToPulse` 转换）→ `BG<轴>`（开始运动）
- **AND** 命令成功返回（响应 `:`）后无错误

#### Scenario: B140 急停与复位

- **WHEN** 调用 `MotionEmergencyStop(profileId)`
- **THEN** 驱动发送 `AB`（Abort All Motion），立即中止所有轴运动
- **AND** 控制器状态 `emergencyStopped=true`
- **WHEN** 调用 `MotionResetEmergencyStop(profileId)`
- **THEN** 驱动重新发送 `SH` 恢复伺服使能，并重应用方向配置
- **AND** 控制器状态 `emergencyStopped=false`

#### Scenario: B140 状态读取

- **WHEN** `MotionManager` 状态轮询 goroutine 每 100ms 调用 `Status(ctx)`
- **THEN** 驱动依次发送 `TD`（读寄存器位置）+ `TS`（读状态字节）+ `MG _LF<轴>` + `MG _LR<轴>`（限位）
- **WHEN** 轴配置 `positionSource == "encoder"`
- **THEN** 额外发送 `TP<轴>` 读编码器位置，并使用 `EncoderCountToEngineering` 转换
- **AND** 返回 `AxisStatus` 含 `position`/`moving`（TS bit7）/`homed`（位置在 ±0.01 内且无限位）/`posLimit`/`negLimit`

### Requirement: 运动控制器 Profile 持久化

系统 SHALL 将运动控制器配置以 YAML 文件持久化到 `%APPDATA%/W497/motion-profiles.yaml`，支持多 Profile，应用启动时自动加载。

#### Scenario: 首次启动无配置文件

- **WHEN** 应用启动且 `motion-profiles.yaml` 不存在
- **THEN** `MotionManager.LoadProfiles()` 返回空列表，不报错
- **AND** 前端 Profile 侧栏显示"暂无控制器配置，点击配置添加"空状态

#### Scenario: 保存 Profile

- **WHEN** 用户在配置弹窗点击"保存"
- **THEN** 后端 `MotionUpsertProfile(profile)` 写入 YAML 文件
- **AND** 前端 Profile 列表立即刷新，新 Profile 出现在侧栏

#### Scenario: 自动连接

- **WHEN** Profile `autoConnect=true` 且应用启动
- **THEN** `MotionManager` 在加载 Profile 后自动调用 `Connect` 失败不阻塞应用启动

### Requirement: 运动控制 UI 增强

系统 SHALL 在 `/motion` 页面提供完整的多控制器管理 UI，包含侧栏 Profile 列表、主面板操作区、4 轴卡片网格、配置弹窗。

#### Scenario: 用户切换控制器

- **WHEN** 用户在侧栏点击不同 Profile
- **THEN** 主面板切换显示该控制器的状态与轴卡片
- **AND** 头部状态点与连接/断开按钮可用性同步更新

#### Scenario: 用户在轴卡片定位

- **WHEN** 用户在 X 轴卡片输入目标位置 90 并点击"移动到"
- **WHEN** 目标位置在 `[minLimit, maxLimit]` 范围内
- **THEN** 调用 `MotionMoveTo(selectedId, 'X', 90)`
- **AND** 轴卡片状态变为 `moving=true`，位置读数实时更新
- **WHEN** 目标位置超出限位
- **THEN** 输入框红色高亮，下方显示限位警告，移动按钮禁用

#### Scenario: 键盘急停快捷键

- **WHEN** 用户在 `/motion` 页面按下 `Escape` 键
- **THEN** 调用 `MotionEmergencyStop(selectedId)`
- **AND** 显示急停告警横幅与"解除急停"按钮

#### Scenario: 用户配置控制器

- **WHEN** 用户点击侧栏"配置"按钮
- **THEN** 弹出 `MotionControllerConfigDialog`
- **AND** 表单含基本信息（ID/名称/类型/地址/端口/自动连接）与 4 轴配置卡片
- **AND** 类型切换时端口自动联动（B140→23、WTNMC4A→5000、SIMULATED→5176）
- **AND** 保存后调用 `MotionUpsertProfile`，关闭弹窗并刷新列表

### Requirement: 运动控制实时状态推送

系统 SHALL 通过 WebSocket 以 100ms 节拍推送所有运动控制器的实时状态给前端。

#### Scenario: 控制器状态变化

- **WHEN** `MotionManager` 状态轮询发现某控制器 `connected`/`emergencyStopped`/`axes[].moving` 任一字段变化
- **THEN** 通过 WS 广播 `motion.status` 事件，payload 含全部控制器状态快照
- **AND** 前端 `motionStore` 更新 `statuses` 字段，触发 UI 重渲

## MODIFIED Requirements

### Requirement: 运动控制页面

SRS-v2 §3.6 FR-MOT-01~06 完整需求由 `MotionPage.tsx` + `MotionControllerConfigDialog.tsx` + `motionService.ts` + `motionStore.ts` 共同实现，覆盖：

- FR-MOT-01：单轴（角度轴）控制器架构预留多轴扩展 → 实际实现 4 轴卡片
- FR-MOT-02：角度单位 °、范围 [0, +∞) → 在 `MotionMoveTo`/`Jog` 后端校验 `angle >= 0`，前端输入框 `min={0}`
- FR-MOT-03：绝对定位 / 点动 / 软件急停 → 轴卡片定位区、点动区、头部急停按钮
- FR-MOT-04：运动速度与加减速时间为全局固定参数 → 通过 `SettingsPage` "运动控制全局参数"区块配置，存入 `settingsStore`
- FR-MOT-05：实时显示当前角度、目标角度、运动状态 → 轴卡片位置读数区 + 状态胶囊（运动中/到位）
- FR-MOT-06：回零策略 → 暂按"上电机械零点 = 当前位置"+ `DefinePosition(axis, 0)` 实现"归零"按钮（设置当前位置为 0），符合 TBD-02 的"上电后机械零点 = 当前位置"假设

### Requirement: 异常处理（运动控制器掉线）

SRS-v2 §3.10 FR-EXC-01 中运动控制器掉线场景由 `MotionManager` 状态轮询自动检测：

- 控制器 TCP 断连 → `Status` 调用返回错误 → `connected=false` + `lastError` 填充
- WS 推送 `motion.status` 事件 → 前端显示告警横幅
- 用户可手动点击"连接"按钮重连，或修改 Profile 后重连

## REMOVED Requirements

无删除。本 spec 为纯增量与重构，旧 `motion/driver.go` 中未实现的 `ReadOnce`/`WriteOnce` 占位代码被实际逻辑替换，不影响任何调用方。
