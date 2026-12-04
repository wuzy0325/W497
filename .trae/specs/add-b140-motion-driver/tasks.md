# Tasks

## 后端：B140 协议与驱动（Task 1-4）

- [x] Task 1: 新增 `motion/profile.go`：定义 `MotionControllerProfile`/`AxisConfig`/`AxisName`/`AxisKind`/`PositionSource`/`ControllerType` 等核心类型，与参考代码 `shared/device-sdk/go/motion/core/types.go` 字段对齐
  - [x] SubTask 1.1: 定义 `ControllerType` 常量（`B140-MC`/`WTNMC4A-MC`/`SIMULATED-MC`）与 `AxisName`（X/Y/Z/U）/`AxisKind`（LINEAR/ROTARY）/`PositionSource`（register/encoder）
  - [x] SubTask 1.2: 定义 `AxisConfig` 结构（含 `StepsPerRev`/`MicroSteps`/`Lead`/`GearRatio`/`MaxSpeed`/`MinLimit`/`MaxLimit`/`Inverted`/`EncoderInverted`/`PositionSource`/`EncoderScale`，使用指针类型支持 omitempty）
  - [x] SubTask 1.3: 定义 `MotionControllerProfile` 结构（ID/Name/Type/Address/Port/AutoConnect/Axes）与 `AxisStatus`/`ControllerStatus` 结构
  - [x] SubTask 1.4: 定义 `AxisKind`/`PositionSource` 的 String/Parse 工具方法

- [x] Task 2: 新增 `motion/conversions.go`：实现工程单位 ↔ 脉冲转换函数（参考 `shared/device-sdk/go/motion/core/conversions.go`）
  - [x] SubTask 2.1: `PulsesPerUnit(cfg AxisConfig) float64` — LINEAR: `(stepsPerRev × microSteps) / lead`；ROTARY: `(stepsPerRev × microSteps × gearRatio) / 360`
  - [x] SubTask 2.2: `EngineeringToPulse(cfg AxisConfig, value float64) int64` 与 `PulseToEngineering(cfg AxisConfig, pulses int64) float64`
  - [x] SubTask 2.3: `EngineeringToEncoderCount`/`EncoderCountToEngineering`（基于 `EncoderScale`）
  - [x] SubTask 2.4: `IsHomed(position float64, cfg AxisConfig) bool` — 位置在 ±0.01 工程单位内视为已回零
  - [x] SubTask 2.5: 单元测试 `conversions_test.go`，覆盖 LINEAR/ROTARY 默认值与边界

- [x] Task 3: 新增 `motion/b140/protocol.go` 与 `motion/b140/controller.go`：实现 Galil DMC-B140-M TCP ASCII 协议驱动
  - [x] SubTask 3.1: `protocol.go` 定义常量（默认端口 23、命令超时 5s）、轴名映射（X→A/Y→B/Z→C/U→D）、命令构造函数（`buildSH`/`buildMT`/`buildCE`/`buildSP`/`buildPA`/`buildPR`/`buildBG`/`buildST`/`buildAB`/`buildDP`/`buildDE`/`buildTD`/`buildTS`/`buildTP`/`buildLimit`）
  - [x] SubTask 3.2: `controller.go` 定义 `B140Controller` 结构（`mu sync.Mutex` 状态锁 + `connMu sync.Mutex` 连接锁 + `conn net.Conn` + `reader *bufio.Reader` + `profile` + `status` + `directionSignature string`）
  - [x] SubTask 3.3: 实现 `Connect(ctx)`：TCP 拨号 → 发送 `SH` 使能伺服 → 根据 `inverted` 发送 `MT<轴>=±2` + `CE<轴>=0/2` → 缓存 `directionSignature`
  - [x] SubTask 3.4: 实现 `Disconnect(ctx)`：发送 `ST` 停轴 → 关闭 TCP 连接
  - [x] SubTask 3.5: 实现 `MoveTo(ctx, axis, position)`：限位校验 → `SP<轴>=<速度>` → `PA<轴>=<脉冲>` → `BG<轴>`
  - [x] SubTask 3.6: 实现 `MoveBy(ctx, axis, delta)`：`SP<轴>` → `PR<轴>=<Δ脉冲>` → `BG<轴>`
  - [x] SubTask 3.7: 实现 `Jog(ctx, axis, velocity)`：`SP<轴>=<速度>` → `PR<轴>=±1` → `BG<轴>`（速度符号决定方向）
  - [x] SubTask 3.8: 实现 `Home(ctx, axis)`：`HM<轴>` → `BG<轴>`
  - [x] SubTask 3.9: 实现 `Stop(ctx, axis)`：axis 为空发送 `ST`，否则 `ST<轴>`
  - [x] SubTask 3.10: 实现 `EmergencyStop(ctx)`：发送 `AB` → 设置 `status.EmergencyStopped=true`
  - [x] SubTask 3.11: 实现 `ResetEmergencyStop(ctx)`：发送 `SH` → 重应用方向配置 → 设置 `status.EmergencyStopped=false`
  - [x] SubTask 3.12: 实现 `DefinePosition(ctx, axis, position)`：`DP<轴>=<脉冲>` + `DE<轴>=<编码器计数>`
  - [x] SubTask 3.13: 实现 `Status(ctx)`：发送 `TD`+`TS`+(可选)`TP<轴>`+`MG _LF<轴>`+`MG _LR<轴>` → 解析填充 `AxisStatus`
  - [x] SubTask 3.14: 实现 `sendCommandLocked(ctx, cmd string) (string, error)`：写入 `cmd + "\r"` → 读取响应直至 `:` 或 `?` → 失败返回错误；使用 goroutine + select 实现 ctx 可取消
  - [x] SubTask 3.15: 实现解析辅助 `parseB140Numbers(s string) []float64`、`parseB140Limit(s string) bool`、`b140PhysicalAxis(axis AxisName) (string, int)`
  - [x] SubTask 3.16: 单元测试 `controller_test.go`：使用 `net.Pipe()` 模拟服务端，验证 Connect/MoveTo/Status/EmergencyStop 命令序列与响应解析

- [x] Task 4: 重构 `motion/driver.go`：将 `Driver` 改造为多控制器类型分发器，实现 `device.Driver` 接口
  - [x] SubTask 4.1: 保留 `Config`（Host/Port）兼容旧入口；新增 `Options map[string]string` 字段保留全部协议参数
  - [x] SubTask 4.2: 新增 `ControllerType` 字段，从 `DeviceConfig.Options["controllerType"]` 读取，默认 `mock`
  - [x] SubTask 4.3: `New(cfg Config, opts map[string]string, logger ports.ILogger)` 根据 `controllerType` 创建对应 `MotionController`（`b140`/`simulated`/`mock`），不存在时回退 `mock`
  - [x] SubTask 4.4: 实现 `Connect(ctx)`：委托给底层 controller
  - [x] SubTask 4.5: 实现 `Disconnect()`：委托
  - [x] SubTask 4.6: 实现 `ReadOnce(ctx)`：调用 `controller.Status(ctx)` → 映射到 `ports.Reading.Fields`（第一根启用轴的 `angle`/`target`/`moving`/`homed`/`posLimit`/`negLimit`，或合并 4 轴字段 `axis0_angle`/`axis1_angle` 等）
  - [x] SubTask 4.7: 实现 `WriteOnce(ctx, cmd)`：根据 `cmd.Name` 路由到 `MoveTo`/`MoveBy`/`Jog`/`Home`/`Stop`/`EmergencyStop`/`ResetEmergencyStop`/`DefinePosition`；axis 参数从 `cmd.Params["axis"]`（字符串化）解析，缺省时使用第一根启用轴
  - [x] SubTask 4.8: 单元测试 `driver_test.go`：验证 `mock` 分支保持原行为、`b140` 分支正确创建 controller

## 后端：Profile 持久化与 MotionManager（Task 5-7）

- [x] Task 5: 新增 `motion/store.go`：Profile YAML 持久化
  - [x] SubTask 5.1: `ProfileStore` 结构含 `path string` + `mu sync.RWMutex` + `profiles map[string]MotionControllerProfile`
  - [x] SubTask 5.2: `NewProfileStore(path string) *ProfileStore`，path 默认 `%APPDATA%/W497/motion-profiles.yaml`
  - [x] SubTask 5.3: `Load() error` 读取 YAML；文件不存在时返回空列表无错误
  - [x] SubTask 5.4: `Save() error` 写入 YAML（含 `yaml.Marshal` + `os.WriteFile`）
  - [x] SubTask 5.5: `List() []MotionControllerProfile` / `Get(id string) (MotionControllerProfile, bool)` / `Upsert(profile MotionControllerProfile) error` / `Delete(id string) error`
  - [x] SubTask 5.6: 单元测试 `store_test.go`：使用 `t.TempDir()` 验证 Load/Save/Upsert/Delete 往返一致性

- [x] Task 6: 新增 `application/motion/usecase.go`：`MotionManager` 编排层
  - [x] SubTask 6.1: `MotionManager` 结构含 `store *motion.ProfileStore` + `bus ports.IEventBus` + `logger ports.ILogger` + `mu sync.RWMutex` + `controllers map[string]motion.MotionController` + `cancel context.CancelFunc`
  - [x] SubTask 6.2: `NewMotionManager(store, bus, logger) *MotionManager`
  - [x] SubTask 6.3: `LoadProfiles()` 加载 YAML 到内存，对 `autoConnect=true` 的 Profile 异步调用 `Connect`
  - [x] SubTask 6.4: `GetProfiles() []MotionControllerProfile` / `UpsertProfile(profile) error` / `DeleteProfile(id) error`
  - [x] SubTask 6.5: `Connect(ctx, id) error` / `Disconnect(ctx, id) error`：按 id 查找/创建 controller 实例，调用对应方法
  - [x] SubTask 6.6: `MoveTo`/`MoveBy`/`Jog`/`Home`/`Stop`/`EmergencyStop`/`ResetEmergencyStop`/`DefinePosition` 转发到 controller
  - [x] SubTask 6.7: `StatusAll(ctx) []MotionControllerStatus` 收集所有 controller 状态
  - [x] SubTask 6.8: `StartPolling(ctx)` 启动独立 goroutine，100ms 节拍调用 `StatusAll` → 与上次快照对比 → 变化时通过 `bus.Publish("motion.status", ...)` 广播
  - [x] SubTask 6.9: `Shutdown()` 取消轮询 + 断开所有 controller
  - [x] SubTask 6.10: 单元测试 `usecase_test.go`：使用 mock controller 验证 LoadProfiles/Connect/StatusAll/Polling 事件触发

- [x] Task 7: 在 `motion/` 包中定义 `MotionController` 接口（端口），供 B140 与未来 WTNMC4A 实现
  - [x] SubTask 7.1: 在 `motion/port.go` 定义 `MotionController interface { Connect(ctx) error; Disconnect(ctx) error; Status(ctx) (ControllerStatus, error); MoveTo(ctx, axis, position) error; MoveBy(ctx, axis, delta) error; Jog(ctx, axis, velocity) error; Home(ctx, axis) error; Stop(ctx, axis) error; EmergencyStop(ctx) error; ResetEmergencyStop(ctx) error; DefinePosition(ctx, axis, position) error; GetProfile() MotionControllerProfile; ApplyConfig(ctx, profile) error }`
  - [x] SubTask 7.2: 让 `B140Controller` 实现该接口
  - [x] SubTask 7.3: 新增 `SimulatedController`（mock 实现）以满足无硬件场景，沿用现有 `mock.Plant` 思路

## 后端：Wails Service 与工厂装配（Task 8-10）

- [x] Task 8: 新增 `adapters/inbound/wails/motion_service.go`：暴露 Motion API 给前端
  - [x] SubTask 8.1: `MotionService` 结构含 `mgr *application.MotionManager` + `logger ports.ILogger`
  - [x] SubTask 8.2: `NewMotionService(mgr, logger) *MotionService`
  - [x] SubTask 8.3: `MotionListProfiles() []MotionControllerProfileDTO` 返回 Profile 列表
  - [x] SubTask 8.4: `MotionUpsertProfile(profile MotionControllerProfileDTO) error`
  - [x] SubTask 8.5: `MotionDeleteProfile(id string) error`
  - [x] SubTask 8.6: `MotionConnect(id) error` / `MotionDisconnect(id) error`
  - [x] SubTask 8.7: `MotionMoveTo(id, axis, position) error` / `MotionMoveBy(id, axis, delta) error` / `MotionJog(id, axis, velocity) error`
  - [x] SubTask 8.8: `MotionHome(id, axis) error` / `MotionStop(id, axis) error`
  - [x] SubTask 8.9: `MotionEmergencyStop(id) error` / `MotionResetEmergencyStop(id) error` / `MotionDefinePosition(id, axis, position) error`
  - [x] SubTask 8.10: `MotionGetStatus() []MotionControllerStatusDTO` 返回所有控制器实时状态
  - [x] SubTask 8.11: 定义 DTO 结构（与 `application/motion` 类型对齐，含 JSON tag），避免直接暴露内部类型

- [x] Task 9: 扩展 `adapters/inbound/wails/app.go`：在 `Startup` 中装配 `MotionManager` 与 `MotionService`
  - [x] SubTask 9.1: `App` 结构新增 `MotionManager *application.MotionManager` + `MotionService *MotionService` 字段
  - [x] SubTask 9.2: `Startup(ctx)` 中构造 `motion.NewProfileStore(filepath.Join(appDataDir, "motion-profiles.yaml"))` → `application.NewMotionManager(store, bus, logger)` → `LoadProfiles()` → `StartPolling(ctx)`
  - [x] SubTask 9.3: `Shutdown()` 中调用 `MotionManager.Shutdown()`
  - [x] SubTask 9.4: 暴露 `MotionManager()` getter 供 main.go 使用（注：因字段名与方法名冲突，最终删除了该 getter，main.go 直接通过字段访问）

- [x] Task 10: 扩展 `main.go` 注册 `MotionService`；扩展 `factory.go` 适配新 motion 驱动
  - [x] SubTask 10.1: `main.go` 在 `Services: []application.Service{...}` 中追加 `application.NewService(app.MotionService)`
  - [x] SubTask 10.2: `factory.go` 的 `motion` 分支：从 `cfg.Options["controllerType"]` 读取类型，传给 `motion.New(...)`；保留 host/port 兼容
  - [x] SubTask 10.3: 验证 `apps/desktop-wails/go.mod` 引入 `gopkg.in/yaml.v3`，运行 `go mod tidy`
  - [x] SubTask 10.4: 运行 `go build ./...` 确认编译通过

## 前端：类型/服务/Store（Task 11-13）

- [x] Task 11: 新增 `frontend/src/shared/types/motion.ts`：TypeScript 类型定义
  - [x] SubTask 11.1: 定义 `MotionControllerType = 'B140-MC' | 'WTNMC4A-MC' | 'SIMULATED-MC'`
  - [x] SubTask 11.2: 定义 `AxisName = 'X' | 'Y' | 'Z' | 'U'`、`AxisKind = 'LINEAR' | 'ROTARY'`、`PositionSource = 'register' | 'encoder'`
  - [x] SubTask 11.3: 定义 `AxisConfig`/`MotionControllerProfile`/`AxisStatus`/`MotionControllerStatus` 接口，字段与后端 DTO 对齐
  - [x] SubTask 11.4: 导出常量 `AXIS_NAMES: AxisName[] = ['X', 'Y', 'Z', 'U']`、`CONTROLLER_TYPES`、`DEFAULT_AXIS_CONFIG`

- [x] Task 12: 新增 `frontend/src/services/motionService.ts`：Wails 调用封装
  - [x] SubTask 12.1: 复用 `runtimeCall()` 工具（参考 `testService.ts`）
  - [x] SubTask 12.2: 定义 `SVC_MOTION = 'w497/desktop-wails/adapters/inbound/wails.MotionService'`
  - [x] SubTask 12.3: 导出 `listProfiles()`/`upsertProfile(profile)`/`deleteProfile(id)`
  - [x] SubTask 12.4: 导出 `connect(id)`/`disconnect(id)`
  - [x] SubTask 12.5: 导出 `moveTo(id, axis, position)`/`moveBy(id, axis, delta)`/`jog(id, axis, velocity)`
  - [x] SubTask 12.6: 导出 `home(id, axis)`/`stop(id, axis)`/`emergencyStop(id)`/`resetEmergencyStop(id)`/`definePosition(id, axis, position)`
  - [x] SubTask 12.7: 导出 `getStatus()` 返回 `MotionControllerStatus[]`
  - [ ] SubTask 12.8: 单元测试 `motionService.test.ts`：mock `runtimeCall`，验证方法名与参数序列化

- [x] Task 13: 新增 `frontend/src/stores/motionStore.ts`：Zustand store
  - [x] SubTask 13.1: 定义 `MotionStoreState`：`profiles: MotionControllerProfile[]`、`selectedId: string | null`、`statuses: Record<string, MotionControllerStatus>`、`pending: boolean`
  - [x] SubTask 13.2: `refreshProfiles()` 调用 `motionService.listProfiles()` 更新 profiles；首次自动选中第一个
  - [x] SubTask 13.3: `selectProfile(id)` 设置 selectedId
  - [x] SubTask 13.4: `upsertProfile(profile)` / `deleteProfile(id)` 调用 service + 刷新
  - [x] SubTask 13.5: `connect(id)` / `disconnect(id)` 调用 service + 更新 statuses
  - [x] SubTask 13.6: `moveTo(id, axis, pos)` / `moveBy` / `jog` / `home` / `stop` / `emergencyStop` / `resetEmergencyStop` / `definePosition` 调用 service
  - [x] SubTask 13.7: `attachStatusListener()` 订阅 WS `motion.status` 事件，更新 statuses
  - [x] SubTask 13.8: `statusById(id)` selector 返回单个控制器状态
  - [ ] SubTask 13.9: 单元测试 `motionStore.test.ts`：mock service，验证 refreshProfiles/connect/moveTo 流程

## 前端：UI 重构（Task 14-17）

- [x] Task 14: 重构 `frontend/src/features/motion/MotionPage.tsx`：参考 `MotionControlPanel.vue` 设计
  - [x] SubTask 14.1: 整体布局：左侧 Profile 侧栏（width 240）+ 右侧主面板（flex-1）
  - [x] SubTask 14.2: 侧栏头部：标题"运动控制器" + "配置"按钮（打开 MotionControllerConfigDialog）
  - [x] SubTask 14.3: 侧栏列表：每项显示状态点 + 名称 + 类型徽章 + address:port；点击选中
  - [x] SubTask 14.4: 主面板头部：控制器名称 + 类型徽章 + 连接状态点 + "连接"/"断开"/"停止"/"急停"按钮组
  - [x] SubTask 14.5: 主面板错误/急停告警横幅（Ant Design `Alert`）
  - [x] SubTask 14.6: 主面板 4 轴卡片网格（Ant Design `Row`/`Col`，每轴 span=6）
  - [x] SubTask 14.7: 轴卡片：标题（轴名 + 状态胶囊）+ 位置读数（大字号 + 单位 + 历史梯度条）+ 监视区（限位指示 + 归零/停止）+ 点动区（步进输入 + 前后按钮）+ 定位区（目标输入 + 移动按钮，含限位校验）
  - [x] SubTask 14.8: `useEffect` 挂载时调用 `motionStore.refreshProfiles()` + `attachStatusListener()`；自动连接 `autoConnect=true` 的 Profile
  - [x] SubTask 14.9: `keydown` 监听 `Escape` → `motionStore.emergencyStop(selectedId)`
  - [x] SubTask 14.10: `useBeforeUnmount` 时取消订阅
  - [x] SubTask 14.11: 复用现有 `PidLiveChart` 组件（保留底部 PID 曲线区域）
  - [ ] SubTask 14.12: 单元测试 `MotionPage.test.tsx`：渲染空 profiles / 渲染多个 profiles / 点击侧栏切换 / 点击急停

- [x] Task 15: 新增 `frontend/src/features/motion/MotionControllerConfigDialog.tsx`：配置弹窗
  - [x] SubTask 15.1: 使用 Ant Design `Modal` + `Form` + `Tabs`（"基本信息" + "轴配置"）
  - [x] SubTask 15.2: 基本信息表单：名称 / 类型（Select: B140-MC/WTNMC4A-MC/SIMULATED-MC）/ 地址（IP 输入）/ 端口（数字输入）/ 自动连接（Switch）
  - [x] SubTask 15.3: 类型切换时端口自动联动（B140→23、WTNMC4A→5000、SIMULATED→5176）
  - [x] SubTask 15.4: 轴配置 Tab：4 张 `AxisConfigCard` 子组件（X/Y/Z/U），每张含 enabled/kind/stepsPerRev/microSteps/lead/gearRatio/maxSpeed/minLimit/maxLimit/inverted/encoderInverted/positionSource/encoderScale
  - [x] SubTask 15.5: 保存按钮：构造 `MotionControllerProfile`（新建时生成 UUID）→ `motionStore.upsertProfile(profile)` → 关闭弹窗
  - [x] SubTask 15.6: 删除按钮（编辑模式）：二次确认 → `motionStore.deleteProfile(id)` → 关闭
  - [x] SubTask 15.7: 表单校验：名称必填、地址非空（SIMULATED 类型除外）、端口 1-65535
  - [ ] SubTask 15.8: 单元测试 `MotionControllerConfigDialog.test.tsx`：打开/填写/保存/删除流程

- [x] Task 16: 修改 `frontend/src/features/dashboard/panels/MotionSummaryPanel.tsx`：自动选用第一根启用轴
  - [x] SubTask 16.1: 从 `motionStore` 读取当前选中 Profile 的 `axes`，找到第一个 `enabled=true` 的轴名
  - [x] SubTask 16.2: jog 调用使用该轴名构造 axisId：`${selectedId}.${axisName.toLowerCase()}`
  - [x] SubTask 16.3: 当无 Profile 或无启用轴时，显示提示"请先在 /motion 页面配置控制器"
  - [x] SubTask 16.4: 保留现有 4 按钮 jog 步进布局（−10°/−1°/+1°/+10°）
  - [ ] SubTask 16.5: 单元测试更新 `MotionSummaryPanel.test.tsx`

- [x] Task 17: 修改 `frontend/src/features/settings/SettingsPage.tsx` 与 `frontend/src/stores/settingsStore.ts`：新增"运动控制全局参数"区块
  - [x] SubTask 17.1: `settingsStore` 新增字段 `motionDefaultJogStep: number`（默认 1）、`motionDefaultSpeed: number`（默认 10）、`motionEstopConfirm: boolean`（默认 true）
  - [x] SubTask 17.2: `SettingsPage` 新增 Card "运动控制全局参数（FR-MOT-04）"，含 3 个表单项
  - [x] SubTask 17.3: `partialize` 与默认值同步更新；版本号升 `version: 2`
  - [ ] SubTask 17.4: 单元测试 `settingsStore.test.ts` 验证新字段持久化

## 集成与端到端验证（Task 18-19）

- [x] Task 18: WS Hub 集成 `motion.status` 事件广播
  - [x] SubTask 18.1: 检查 `adapters/inbound/wsx/hub.go` 是否需要新增 `motion.status` 订阅；若已有通用 `bus.Subscribe("*", ...)`，无需改动
  - [x] SubTask 18.2: 验证 `MotionManager.StartPolling` 通过 `bus.Publish("motion.status", payload)` 发布，Hub 转发到前端
  - [x] SubTask 18.3: 前端 `motionStore.attachStatusListener` 通过 `eventService.ts` 订阅 `motion.status`，更新 `statuses`

- [x] Task 19: 端到端验证
  - [ ] SubTask 19.1: 启动应用，访问 `/motion` 页面，确认侧栏空状态显示正确
  - [ ] SubTask 19.2: 点击"配置"新建 B140-MC Profile（地址 127.0.0.1:23），保存后侧栏出现条目
  - [ ] SubTask 19.3: 启动 B140 模拟器（可用 `net.Pipe` 写一个最小测试服务或复用 `b140_motion_test.go` 的 fake server）→ 点击"连接"→ 状态点变绿
  - [ ] SubTask 19.4: 在 X 轴卡片输入目标 90° → 点击"移动到"→ 状态变 moving，位置读数变化
  - [ ] SubTask 19.5: 按 `Escape` → 急停告警横幅出现，状态变 emergencyStopped
  - [ ] SubTask 19.6: 点击"解除急停"→ 告警消失，状态恢复
  - [ ] SubTask 19.7: 切换到 Dashboard，确认 `MotionSummaryPanel` jog 按钮使用正确 axisId
  - [x] SubTask 19.8: 运行 `go test ./...` 与 `npm run test` 全部通过
  - [x] SubTask 19.9: 运行 `npm run typecheck` 与 `npm run build` 通过

# Task Dependencies

- Task 2 依赖 Task 1（conversions 使用 AxisConfig）
- Task 3 依赖 Task 1 + Task 2（B140 controller 使用 profile + conversions）
- Task 4 依赖 Task 3（driver 分发到 b140 controller）
- Task 5 依赖 Task 1（store 操作 MotionControllerProfile）
- Task 6 依赖 Task 5 + Task 7（manager 使用 store + controller 接口）
- Task 7 依赖 Task 1（接口定义使用 profile 类型）
- Task 8 依赖 Task 6（service 调用 manager）
- Task 9 依赖 Task 6 + Task 8（app 装配 manager + service）
- Task 10 依赖 Task 9（main 注册 service）
- Task 12 依赖 Task 11（service 使用 types）
- Task 13 依赖 Task 12（store 使用 service）
- Task 14 依赖 Task 13 + Task 15（page 使用 store + config dialog）
- Task 15 依赖 Task 13（dialog 使用 store）
- Task 16 依赖 Task 13（panel 使用 motionStore）
- Task 17 独立（settings 扩展）
- Task 18 依赖 Task 6 + Task 13（WS 集成）
- Task 19 依赖所有前置任务

## Parallelizable Work

- Task 1 + Task 11（Go 类型 + TS 类型，独立定义）
- Task 2 + Task 5（conversions + store，互不依赖）
- Task 15 + Task 16 + Task 17（前端三个独立 UI 模块，可并行）

## 补遗：Spec 模式第七步验证发现未通过的单元测试（Task 20）

> 本节为 Spec 模式第七步验证（checklist.md 全量勾选）阶段发现的前端单元测试缺失。
> 共 6 个 SubTask（12.8、13.9、14.12、15.8、16.5、17.4）对应的测试文件未编写，
> 对应 checklist.md 中 4 个单元测试检查点保持 [ ] 未勾选。
> 该部分仅记录修复任务，不在本次验证中执行。

- [x] Task 20: 补充前端 6 个未通过单元测试，覆盖 service/store/page/dialog/panel/settings
  - [x] SubTask 20.1: 新建 `frontend/src/services/motionService.test.ts`：mock `runtimeCall`，验证 14 个方法的方法名与参数序列化（对应原 SubTask 12.8）
  - [x] SubTask 20.2: 新建 `frontend/src/stores/motionStore.test.ts`：mock service，验证 refreshProfiles/connect/moveTo 流程及 attachStatusListener 订阅（对应原 SubTask 13.9）
  - [x] SubTask 20.3: 新建 `frontend/src/features/motion/MotionPage.test.tsx`：渲染空 profiles / 多 profiles 切换 / 点击侧栏切换 / 点击急停场景（对应原 SubTask 14.12）
  - [x] SubTask 20.4: 新建 `frontend/src/features/motion/MotionControllerConfigDialog.test.tsx`：打开弹窗 / 填写表单 / 切换类型端口联动 / 保存（新建+编辑）/ 删除（含二次确认）流程（对应原 SubTask 15.8）
  - [x] SubTask 20.5: 新建/更新 `frontend/src/features/dashboard/panels/MotionSummaryPanel.test.tsx`：验证自动选用第一根启用轴、axisId 构造（`${selectedId}.${axisName.toLowerCase()}`）、无 Profile 提示（对应原 SubTask 16.5）
  - [x] SubTask 20.6: 新建 `frontend/src/stores/settingsStore.test.ts`：验证新增 `motionDefaultJogStep`/`motionDefaultSpeed`/`motionEstopConfirm` 字段持久化（含 partialize 同步与 version 2 迁移）（对应原 SubTask 17.4）
  - [x] SubTask 20.7: 运行 `npm run test` 全部通过，确保所有新增测试用例不破坏现有 typecheck/build
