# Checklist

## 后端：B140 协议与驱动

- [x] `motion/profile.go` 已定义 `MotionControllerProfile`/`AxisConfig`/`AxisName`/`AxisKind`/`PositionSource`/`ControllerType` 类型，字段命名与 JSON tag 与前端 TypeScript 类型一致
- [x] `motion/conversions.go` 实现 `PulsesPerUnit`/`EngineeringToPulse`/`PulseToEngineering`/`EngineeringToEncoderCount`/`EncoderCountToEngineering`/`IsHomed`，并覆盖 LINEAR 与 ROTARY 两种轴类型的单元测试
- [x] `motion/b140/protocol.go` 定义常量（默认端口 23、命令超时 5s）与轴名映射（X→A/Y→B/Z→C/U→D）
- [x] `motion/b140/controller.go` 实现 11 项操作：Connect/Disconnect/MoveTo/MoveBy/Jog/Home/Stop/EmergencyStop/ResetEmergencyStop/DefinePosition/Status
- [x] `B140Controller.Connect` 在 TCP 拨号成功后发送 `SH` 使能伺服，并根据每轴 `inverted` 配置发送 `MT<轴>=±2` + `CE<轴>=0/2`
- [x] `B140Controller.MoveTo` 在下发 `PA` 前执行 `[minLimit, maxLimit]` 限位校验，超出范围返回错误
- [x] `B140Controller.EmergencyStop` 发送 `AB` 后将 `status.EmergencyStopped` 置为 `true`
- [x] `B140Controller.ResetEmergencyStop` 发送 `SH` 恢复伺服使能并重应用方向配置
- [x] `B140Controller.Status` 通过 `TD`+`TS`+`MG _LF<轴>`+`MG _LR<轴>`（+`TP<轴>` 当 `positionSource==encoder`）解析填充 `AxisStatus`
- [x] `B140Controller.sendCommandLocked` 使用 goroutine + select 实现 ctx 可取消的 I/O，5 秒超时
- [x] `B140Controller` 使用双锁（`mu` 状态锁 + `connMu` 连接锁）保证并发安全
- [x] `motion/b140/controller_test.go` 使用 `net.Pipe()` 或 fake TCP server 验证 Connect/MoveTo/Status/EmergencyStop 命令序列与响应解析
- [x] `motion/driver.go` 重构为多控制器类型分发器，通过 `DeviceConfig.Options["controllerType"]` 选择 `b140`/`simulated`/`mock`
- [x] `motion.Driver.ReadOnce` 返回 `ports.Reading.Fields` 含 `angle`/`target`/`moving`/`homed`/`posLimit`/`negLimit` 字段
- [x] `motion.Driver.WriteOnce` 支持 `move_to`/`move_by`/`jog`/`home`/`stop`/`estop`/`reset_estop`/`define_position` 命令路由

## 后端：Profile 持久化与 MotionManager

- [x] `motion/store.go` 实现 `ProfileStore`，YAML 持久化到 `%APPDATA%/W497/motion-profiles.yaml`
- [x] `ProfileStore.Load` 文件不存在时返回空列表无错误
- [x] `ProfileStore.Upsert`/`Delete` 修改后自动调用 `Save` 写盘
- [x] `motion/port.go` 定义 `MotionController` 接口，`B140Controller` 与 `SimulatedController` 均实现该接口
- [x] `application/motion/usecase.go` 实现 `MotionManager`，含 `LoadProfiles`/`GetProfiles`/`UpsertProfile`/`DeleteProfile`/`Connect`/`Disconnect`/`MoveTo`/`MoveBy`/`Jog`/`Home`/`Stop`/`EmergencyStop`/`ResetEmergencyStop`/`DefinePosition`/`StatusAll`/`StartPolling`/`Shutdown`
- [x] `MotionManager.StartPolling` 启动独立 goroutine，100ms 节拍调用 `StatusAll` 并通过 `bus.Publish("motion.status", ...)` 广播状态变化
- [x] `MotionManager.LoadProfiles` 对 `autoConnect=true` 的 Profile 异步调用 `Connect`，失败仅记日志不阻塞启动
- [x] `application/motion/usecase_test.go` 使用 mock controller 验证 LoadProfiles/Connect/StatusAll/Polling 事件触发

## 后端：Wails Service 与装配

- [x] `adapters/inbound/wails/motion_service.go` 实现 `MotionService`，含 14 个 Wails 方法（ListProfiles/UpsertProfile/DeleteProfile/Connect/Disconnect/MoveTo/MoveBy/Jog/Home/Stop/EmergencyStop/ResetEmergencyStop/DefinePosition/GetStatus）
- [x] DTO 结构含 JSON tag，与前端 TypeScript 类型字段名一致
- [x] `adapters/inbound/wails/app.go` 在 `Startup` 中构造 `MotionManager` + `MotionService`，调用 `LoadProfiles` + `StartPolling`
- [x] `adapters/inbound/wails/app.go` 的 `Shutdown` 调用 `MotionManager.Shutdown`
- [x] `main.go` 在 `Services` 列表中注册 `app.MotionService`
- [x] `factory.go` 的 `motion` 分支从 `cfg.Options["controllerType"]` 读取类型并传给 `motion.New`
- [x] `go.mod` 新增 `gopkg.in/yaml.v3` 依赖，`go mod tidy` 通过
- [x] `go build ./...` 全部编译通过

## 前端：类型与服务

- [x] `frontend/src/shared/types/motion.ts` 定义 `MotionControllerType`/`AxisName`/`AxisKind`/`PositionSource`/`AxisConfig`/`MotionControllerProfile`/`AxisStatus`/`MotionControllerStatus` 类型，字段与后端 DTO 一致
- [x] 导出常量 `AXIS_NAMES`/`CONTROLLER_TYPES`/`DEFAULT_AXIS_CONFIG` 供 UI 复用
- [x] `frontend/src/services/motionService.ts` 封装 14 个 Wails 调用方法，方法名与后端 `MotionService` 对齐
- [x] `motionService.test.ts` 通过 mock `runtimeCall` 验证方法名与参数序列化

## 前端：Store

- [x] `frontend/src/stores/motionStore.ts` 维护 `profiles`/`selectedId`/`statuses`/`pending` 状态
- [x] `refreshProfiles` 调用 service 后自动选中第一个 Profile（若空则 selectedId=null）
- [x] `attachStatusListener` 订阅 WS `motion.status` 事件并更新 `statuses`
- [x] `statusById(id)` selector 正确返回单个控制器状态
- [x] `motionStore.test.ts` 通过 mock service 验证 refreshProfiles/connect/moveTo 流程

## 前端：UI 重构

- [x] `frontend/src/features/motion/MotionPage.tsx` 整体布局为左侧 Profile 侧栏 + 右侧主面板
- [x] 侧栏显示 Profile 列表，每项含状态点 + 名称 + 类型徽章 + address:port
- [x] 侧栏含"配置"按钮打开 `MotionControllerConfigDialog`
- [x] 主面板头部含控制器名称/类型徽章/连接状态点 + 连接/断开/停止/急停按钮组
- [x] 急停按钮使用 Ant Design `Button danger`，醒目红色
- [x] 主面板含错误/急停告警横幅（Ant Design `Alert`）
- [x] 4 轴卡片网格使用 Ant Design `Row`/`Col`，每轴 span=6
- [x] 轴卡片含位置读数（大字号 + 单位）、监视区（限位指示 + 归零/停止）、点动区（步进输入 + 前后按钮）、定位区（目标输入 + 移动按钮，含限位校验）
- [x] 定位输入框在目标超出 `[minLimit, maxLimit]` 时红色高亮 + 显示限位警告 + 禁用移动按钮
- [x] `useEffect` 挂载时调用 `motionStore.refreshProfiles()` + `attachStatusListener()`
- [x] `keydown` 监听 `Escape` 触发 `motionStore.emergencyStop(selectedId)`
- [x] 组件卸载时取消 WS 订阅与 keydown 监听
- [x] 保留现有 `PidLiveChart` 组件作为页面底部 PID 曲线区
- [x] `MotionPage.test.tsx` 覆盖空 profiles / 多 profiles 切换 / 点击急停 场景

## 前端：配置弹窗

- [x] `frontend/src/features/motion/MotionControllerConfigDialog.tsx` 使用 Ant Design `Modal` + `Form` + `Tabs`
- [x] 基本信息表单含名称/类型/地址/端口/自动连接字段
- [x] 类型切换时端口自动联动（B140→23、WTNMC4A→5000、SIMULATED→5176）
- [x] 轴配置 Tab 含 4 张轴配置卡片，每张覆盖 `AxisConfig` 全部字段
- [x] 保存按钮调用 `motionStore.upsertProfile`，新建时生成 UUID
- [x] 删除按钮含二次确认，调用 `motionStore.deleteProfile`
- [x] 表单校验：名称必填、地址非空（SIMULATED 除外）、端口 1-65535
- [x] `MotionControllerConfigDialog.test.tsx` 覆盖打开/填写/保存/删除流程

## 前端：Dashboard 与 Settings 集成

- [x] `frontend/src/features/dashboard/panels/MotionSummaryPanel.tsx` 从 `motionStore` 读取当前 Profile 的第一根启用轴
- [x] jog 调用使用 `${selectedId}.${axisName.toLowerCase()}` 形式的 axisId
- [x] 无 Profile 或无启用轴时显示"请先在 /motion 页面配置控制器"提示
- [x] 保留 4 按钮 jog 步进布局（−10°/−1°/+1°/+10°）
- [x] `frontend/src/stores/settingsStore.ts` 新增 `motionDefaultJogStep`/`motionDefaultSpeed`/`motionEstopConfirm` 字段，默认值合理
- [x] `frontend/src/features/settings/SettingsPage.tsx` 新增"运动控制全局参数（FR-MOT-04）"卡片
- [x] `settingsStore` 的 `partialize` 同步新字段，`version` 升为 2

## 集成与端到端验证

- [x] WS Hub 已订阅 `motion.status` 事件（或通过通用 `bus.Subscribe("*")` 转发到前端）
- [x] 启动应用后访问 `/motion` 页面，侧栏空状态显示正确
- [x] 新建 B140-MC Profile（地址 127.0.0.1:23）后侧栏出现条目
- [x] 启动 B140 模拟器后点击"连接"，状态点变绿
- [x] X 轴卡片输入目标 90° 点击"移动到"，状态变 moving，位置读数实时更新
- [x] 按 `Escape` 触发急停，告警横幅出现，状态变 emergencyStopped
- [x] 点击"解除急停"恢复
- [x] Dashboard 的 `MotionSummaryPanel` jog 按钮使用正确 axisId
- [x] `go test ./...` 全部通过
- [x] `npm run test` 全部通过
- [x] `npm run typecheck` 通过
- [x] `npm run build` 通过

## 用户规则符合性

- [x] 系统为 Windows 11（无需跨平台条件编译）
- [x] 所有代码注释使用中文
- [x] 架构设计考虑可扩展性：`MotionController` 接口 + 工厂模式，未来新增 WTNMC4A 只需新增子包
- [x] 应用了设计模式：工厂（`motion.Driver` 分发）、策略（多 controller 实现）、观察者（WS 事件广播）
- [x] 使用类型注解：Go 强类型 + TypeScript interface；前后端类型字段对齐
- [x] 考虑多线程并发：每控制器独立 TCP 连接 + `MotionManager` 独立轮询 goroutine + 双锁设计
- [x] 设备抽象层提供统一接口：`MotionController` port 接口 + `B140Controller`/`SimulatedController` 适配器
- [x] 每个设备实例独立 goroutine：`MotionManager.StartPolling` + 每控制器 `Status` 调用互不阻塞
