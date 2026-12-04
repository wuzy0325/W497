# 添加 CDP 模块式压力校验仪驱动与 UI 增强 Spec

## Why

W497 风速标定系统当前 `apps/desktop-wails/adapters/outbound/device/pressure/driver.go`、`dut/driver.go`、`envsensor/driver.go` 均为占位实现（`Connect`/`ReadOnce`/`WriteOnce` 直接返回"协议未实现"），缺少任何真实串口设备驱动落地。系统在 SRS-v2 §1.1 中明确"评估被测设备（DUT）的测速准确性"，但缺少用于校准/核验系统差压传感器（皮托管动压）的**标准压力源**——本 spec 引入的 CDP 模块式压力校验仪即承担此角色。

参考代码位于 `C:\Users\wuzhy\Documents\D\SVN\Document\02-产品项目\W497\源码\cdp\client.go`，是一份成熟的 Go 实现：
- 通信参数：4800 8N2，指令以 `0x00` 结尾
- 指令格式：`A:R/W:CMD:参数...\x00`，响应格式：`A:F/E:CMD:数据...\x00`
- 覆盖 9 个指令：`MRMD`（测量值）、`OVER`（版本）、`OSENS`（传感器类型）、`OACCY`（精度）、`OZERO`（清零）、`MZERO`（取消清零）、`OBAUD`（波特率）、`OCDATE`（校准日期）、`ORAN`（量程）

本 spec 将其作为 W497 设备抽象层的第一个真实串口驱动落地，同时新增独立 UI 页面 `/calibrator` 与系统设置中的 CDP 配置区块，满足"风速标定系统可对外部标准压力源进行读数、清零、量程查询"的现场校准需求。

## What Changes

### 后端（Go）

- **新增** `adapters/outbound/device/cdp/protocol.go`：CDP ASCII 协议常量与工具
  - 默认波特率 4800、数据位 8、停止位 2、校验位 `NoParity`、模块地址 `"001"`、终止符 `0x00`、读超时 2s
  - 错误码 → 中文描述映射表（1015/1025/1007/1030/1006/1005/1001/1013/1014/1018/1023/1024/1031/1040/1041）
  - 命令构造与响应解析工具：`buildCommand`/`parseResponse`/`normalizeAddress`/`CDPError`
- **新增** `adapters/outbound/device/cdp/client.go`：CDP 串口客户端
  - 定义最小串口契约 `serialPort interface { io.ReadWriter; ResetInputBuffer() error; Close() error }`，便于单测注入 fake
  - `Client` 结构：`port serialPort` + `address string` + `mu sync.Mutex`
  - `NewClient(portName, address, opts...)`：使用 `go.bug.st/serial` 打开串口
  - `NewClientWithPort(port serialPort, address string)`：注入式构造（测试用）
  - `sendCommand(rw, cmd, params...)`：核心发送/接收，逐字节读至 `0x00`，超时 2s
  - 9 个对外方法：`ReadMeasurement`/`ReadSoftwareVersion`/`ReadSensorType`/`ReadAccuracy`/`ZeroClear`/`CancelZero`/`SetBaudRate`/`ReadCalibrationDate`/`ReadRange`
- **新增** `adapters/outbound/device/cdp/driver.go`：实现 `device.Driver` 接口
  - `Config` 结构：`Port`/`BaudRate`/`DataBits`/`StopBits`/`Parity`/`Address`
  - `ParseConfig(opts map[string]string)`：从 `DeviceConfig.Options` 解析；缺省值 4800/8/2/N/001
  - `Driver` 结构：`cfg Config` + `mu sync.Mutex` + `client *Client`
  - `Connect(ctx)`：调用 `NewClient`；幂等
  - `Disconnect()`：调用 `client.Close()`；幂等
  - `ReadOnce(ctx)`：调用 `ReadMeasurement` → `ports.Reading.Fields` 含 `pressure`（kPa→Pa）/`unit`（字符串编码为 0/1 表示 KPA/MPA）/`raw_value`
  - `WriteOnce(ctx, cmd)`：支持 `zero_clear`/`cancel_zero`/`set_baud_rate` 三种命令路由
- **新增** `adapters/outbound/device/cdp/client_test.go` 与 `driver_test.go`：单元测试
  - 使用 fake `serialPort`（`bytes.Buffer` + 手写 `ResetInputBuffer`）模拟设备响应
  - 覆盖成功响应、错误码响应、超时、地址不匹配、指令不匹配、解析失败 6 类场景
- **修改** `ports/device.go`：新增 `DeviceTypeCDP DeviceType = "cdp_calibrator"` 常量与注释
- **修改** `adapters/outbound/device/mock/driver.go`：增加 `DeviceTypeCDP` 分支，返回固定压力值（101.325 kPa）+ 小噪声
- **修改** `adapters/outbound/device/factory.go`：`switch cfg.Driver` 增加 `case "cdp"` 分支，调用 `cdp.ParseConfig` + `cdp.New`
- **修改** `adapters/outbound/device/base.go`：无功能改动；注释补充 CDP 设备类型说明
- **新增** `adapters/inbound/wails/cdp_service.go`：Wails Service 暴露 CDP API
  - `CDPService` 结构：`mgr *device.Manager` + `logger ports.ILogger`
  - `NewCDPService(mgr, logger) *CDPService`
  - 方法：`CDPReadMeasurement(id)`/`CDPZeroClear(id)`/`CDPCancelZero(id)`/`CDPReadRange(id)`/`CDPReadSoftwareVersion(id)`/`CDPReadSensorType(id)`/`CDPGetDeviceInfo(id)`
  - DTO：`CDPMeasurementDTO`/`CDPRangeDTO`/`CDPDeviceInfoDTO`（JSON tag camelCase）
- **修改** `adapters/inbound/wails/app.go`：
  - `App` 结构新增 `CDPService *CDPService` 字段
  - `Startup` 中根据 `settingsStore`（后端从配置文件读取的 CDP 配置）注册 CDP 设备到 `device.Manager`
  - `registerDefaultMockDevices` 增加 `{ID: "cdp-1", Type: DeviceTypeCDP, Driver: "mock", SampleRate: 1}`
  - `registerRealDevices` 增加 CDP 真实配置示例（COM8/4800/001）
- **修改** `main.go`：`Services` 列表追加 `application.NewService(app.CDPService)`
- **修改** `go.mod`：新增 `go.bug.st/serial v1.14.0`（Windows 平台 CGO-free 串口库）

### 前端（React + TypeScript + Ant Design）

- **新增** `frontend/src/shared/types/cdp.ts`：CDP 类型定义
  - `CDPMeasurement`/`CDPRange`/`CDPDeviceInfo`/`CDPUnit` 接口，与后端 DTO 对齐
  - 常量 `CDP_DEFAULT_PORT`/`CDP_DEFAULT_BAUD_RATE`/`CDP_DEFAULT_ADDRESS`/`CDP_BAUD_RATES`
- **新增** `frontend/src/services/cdpService.ts`：Wails 调用封装
  - 复用 `runtimeCall()` 模式（与 motionService 一致）
  - 导出 `readMeasurement(id)`/`zeroClear(id)`/`cancelZero(id)`/`readRange(id)`/`readSoftwareVersion(id)`/`readSensorType(id)`/`getDeviceInfo(id)`
- **新增** `frontend/src/stores/cdpStore.ts`：Zustand store
  - 状态：`measurement: CDPMeasurement | null`/`range: CDPRange | null`/`deviceInfo: CDPDeviceInfo | null`/`loading: boolean`/`lastError: string`
  - 动作：`refresh(id)`（并发拉取 measurement + range + deviceInfo）/`zeroClear(id)`/`cancelZero(id)`/`clearError()`
  - 不订阅 WS 事件（CDP 是按需读设备，不参与 100ms 节拍轮询）
- **新增** `frontend/src/features/cdp/CalibratorPage.tsx`：CDP 校验仪页面
  - 整体布局：顶部信息卡片（设备 ID/连接状态/传感器类型/版本号/量程范围） + 中部测量值大数字显示 + 底部操作按钮区
  - 测量值卡片：大字号显示当前压力值（24px+）+ 单位 + 历史曲线（保留最近 60 秒采样，使用 recharts）
  - 操作区：`清零`/`取消清零`/`刷新`/`切换波特率`（下拉，含 4800/9600/19200/38400/115200）
  - 错误告警横幅（Ant Design `Alert`）
  - 挂载时调用 `cdpStore.refresh('cdp-1')`；自动 1s 轮询 `readMeasurement`
- **修改** `frontend/src/app/router.tsx`：新增 `/calibrator` 路由
- **修改** `frontend/src/app/AppShell.tsx`：`navItems` 增加项 `{ key: '/calibrator', icon: <DashboardOutlined />, label: '压力校验仪' }`
- **修改** `frontend/src/features/settings/SettingsPage.tsx`：新增"压力校验仪（CDP）配置"卡片
  - 字段：串口号（输入）/模块地址（001~127）/波特率（Select）/自动连接（Switch）
  - 持久化到 `settingsStore`
- **修改** `frontend/src/stores/settingsStore.ts`：新增 `cdpPort`/`cdpAddress`/`cdpBaudRate`/`cdpAutoConnect` 字段，默认值 `COM8`/`001`/`4800`/`false`；`partialize` 同步；`version` 升至 3
- **修改** `frontend/src/features/devices/DevicesPage.tsx`：`typeLabel` 映射增加 `cdp_calibrator: '压力校验仪'`
- **修改** `frontend/src/features/dashboard/DashboardPage.tsx`：无功能改动；可选增加"压力校验仪"快捷卡片跳转到 `/calibrator`

### 数据契约（前后端对齐）

- `CDPMeasurementDTO` JSON 字段：`value: number`（float64，原始读数）/`unit: string`（如 "KPA"）/`valuePa: number`（统一转换为 Pa 的值）
- `CDPRangeDTO` JSON 字段：`minValue: number`/`maxValue: number`/`unit: string`/`sensorType: string`（"A"/"D"/"G"）/`accuracy: string`
- `CDPDeviceInfoDTO` JSON 字段：`softwareVersion: string`/`sensorType: string`/`accuracy: string`/`calibrationDate: string`/`baudRate: number`
- WS 事件：无（CDP 不参与实时状态轮询，由前端按需轮询 1s 拉取 measurement）

## Impact

- **Affected specs**：SRS-v2 §3.4（DUT 接入，本 spec 不改动 DUT 但引入同级"标准器"概念）/§3.10 FR-EXC-01（异常处理，CDP 掉线不影响主测试流程，仅 UI 告警）/§3.11 FR-SYS-02（设备在线汇总，CDP 纳入设备管理表）/§5 设备类型表（新增 `cdp_calibrator`）
- **Affected code**:
  - 后端：`apps/desktop-wails/adapters/outbound/device/cdp/`（新增子包）、`apps/desktop-wails/adapters/outbound/device/mock/driver.go`（新增 CDP 分支）、`apps/desktop-wails/adapters/outbound/device/factory.go`（新增 cdp 分支）、`apps/desktop-wails/ports/device.go`（新增 DeviceTypeCDP 常量）、`apps/desktop-wails/adapters/inbound/wails/cdp_service.go`（新增）、`apps/desktop-wails/adapters/inbound/wails/app.go`（装配 + 注册）、`apps/desktop-wails/main.go`（注册服务）、`apps/desktop-wails/go.mod`（新增 `go.bug.st/serial`）
  - 前端：`apps/desktop-wails/frontend/src/shared/types/cdp.ts`（新增）、`apps/desktop-wails/frontend/src/services/cdpService.ts`（新增）、`apps/desktop-wails/frontend/src/stores/cdpStore.ts`（新增）、`apps/desktop-wails/frontend/src/features/cdp/CalibratorPage.tsx`（新增）、`apps/desktop-wails/frontend/src/app/router.tsx`（新增路由）、`apps/desktop-wails/frontend/src/app/AppShell.tsx`（新增导航项）、`apps/desktop-wails/frontend/src/features/settings/SettingsPage.tsx`（新增配置卡片）、`apps/desktop-wails/frontend/src/stores/settingsStore.ts`（新增字段）、`apps/desktop-wails/frontend/src/features/devices/DevicesPage.tsx`（typeLabel 扩展）
- **BREAKING**：无。CDP 是全新设备类型，不影响现有 `pressure`/`dut`/`env_sensor`/`motion` 设备的契约。`pressure` 驱动保持占位实现不动；CDP 作为独立的"标准压力源"设备类型存在。
- **依赖**：新增 `go.bug.st/serial v1.14.0`（CGO-free 跨平台串口库）；前端无新依赖（复用 antd / zustand / recharts）。
- **风险**：CDP 是项目第一个真实串口驱动，引入 `go.bug.st/serial` 后，未来 `pressure`/`dut`/`env_sensor` 的真实实现可复用同一串口库；本次 spec 不强制改造它们，保留 TODO 占位。

## ADDED Requirements

### Requirement: CDP 压力校验仪驱动

系统 SHALL 提供 CDP 模块式压力校验仪串口驱动实现，覆盖连接、断开、读取测量值、清零、取消清零、读取量程、读取软件版本、读取传感器类型、读取精度、读取校准日期、设置波特率共 11 项操作。

#### Scenario: CDP 客户端建立连接

- **WHEN** `device.Manager.Register` 收到 `DeviceConfig{Type: DeviceTypeCDP, Driver: "cdp", Options: {port: "COM8", baudRate: "4800", address: "001"}}`
- **THEN** `cdp.Driver.Connect` 调用 `cdp.NewClient("COM8", "001")` 打开串口
- **AND** 串口模式为 4800 8N2（`serial.Mode{BaudRate: 4800, DataBits: 8, Parity: NoParity, StopBits: TwoStopBits}`）
- **AND** 连接成功后 `BaseDevice` 启动读循环，按 `SampleRate` 节拍调用 `ReadOnce` 拉取压力测量值

#### Scenario: CDP 读取测量值

- **WHEN** `cdp.Driver.ReadOnce(ctx)` 调用 `client.ReadMeasurement()`
- **THEN** 客户端发送 `001:R:MRMD\x00` 至串口
- **AND** 逐字节读取直至 `0x00` 终止符
- **AND** 解析响应 `001:F:MRMD: 0.000005:KPA` → 返回 `(0.000005, "KPA", nil)`
- **AND** `Driver.ReadOnce` 将结果映射到 `ports.Reading.Fields`：`pressure`（kPa→Pa 转换，乘以 1000）/`unit`（编码 1=KPA/2=MPA）/`raw_value`（原始读数）
- **AND** 失败时返回错误，`BaseDevice` 将状态置为 `StatusError`，由 `device.Manager.watch` 触发重连

#### Scenario: CDP 清零与取消清零

- **WHEN** 前端调用 `CDPService.CDPZeroClear("cdp-1")`
- **THEN** 后端通过 `device.Manager.Get("cdp-1")` 找到设备
- **AND** 调用 `dev.Write(ctx, Command{Name: "zero_clear"})`
- **AND** `cdp.Driver.WriteOnce` 路由到 `client.ZeroClear()` → 发送 `001:W:OZERO\x00`
- **WHEN** 前端调用 `CDPService.CDPCancelZero("cdp-1")`
- **THEN** 同路径下发 `001:W:MZERO\x00` 取消清零偏移

#### Scenario: CDP 错误响应处理

- **WHEN** 设备返回 `001:E:OZERO:1030\x00`（数据不在清零范围）
- **THEN** `client.sendCommand` 解析 `respParts[1] == "E"` 分支
- **AND** 从 `errorMap` 查找 `1030` → `"数据不在清零范围"`
- **AND** 返回 `*CDPError{Code: "1030", Msg: "数据不在清零范围"}`
- **AND** 调用方收到错误并显示在前端告警横幅

#### Scenario: CDP 读取量程信息

- **WHEN** 前端调用 `CDPService.CDPReadRange("cdp-1")`
- **THEN** 后端发送 `001:R:ORAN\x00`
- **AND** 解析响应 `001:F:ORAN:  -2.5000KPA:   2.5000KPA:D: 4` → `CDPRangeDTO{MinValue: -2.5, MaxValue: 2.5, Unit: "KPA", SensorType: "D", Accuracy: "4"}`

### Requirement: CDP 设备类型与工厂装配

系统 SHALL 在 `ports.DeviceType` 中新增 `cdp_calibrator` 类型，并通过 `device.Factory` 根据 `DeviceConfig.Driver == "cdp"` 创建 `cdp.Driver` 实例。

#### Scenario: 工厂创建 CDP 设备

- **WHEN** `device.Factory.Create(cfg)` 收到 `cfg.Driver == "cdp"`
- **THEN** 调用 `cdp.ParseConfig(cfg.Options)` 解析 Port/BaudRate/Address
- **AND** 调用 `cdp.New(cfg)` 构造 `*cdp.Driver`
- **AND** 包装为 `BaseDevice` 返回 `ports.IDevice`
- **WHEN** `cfg.Options["port"]` 为空
- **THEN** `ParseConfig` 返回错误 `"cdp: 缺少 port 参数"`

#### Scenario: Mock CDP 设备

- **WHEN** `device.Factory.Create(cfg)` 收到 `cfg.Driver == "mock"` 且 `cfg.Type == DeviceTypeCDP`
- **THEN** `mock.Driver.ReadOnce` 进入 `DeviceTypeCDP` 分支
- **AND** 返回固定压力值 101.325 kPa（101325 Pa）+ ±0.01 kPa 噪声
- **AND** `Fields["pressure"] = 101325`、`Fields["unit"] = 1`（KPA 编码）

### Requirement: CDP Wails Service

系统 SHALL 通过 `CDPService` 暴露 CDP 校验仪的全部只读与操作 API 给前端，方法名以 `CDP` 前缀命名。

#### Scenario: 前端读取测量值

- **WHEN** 前端调用 `cdpService.readMeasurement("cdp-1")`
- **THEN** Wails 转发到 `CDPService.CDPReadMeasurement("cdp-1")`
- **AND** 后端调用 `device.Manager.Get("cdp-1").Read(ctx)` 获取 `ports.Reading.Fields`
- **AND** 返回 `CDPMeasurementDTO{Value: 0.000005, Unit: "KPA", ValuePa: 0.005}`

#### Scenario: 设备未找到

- **WHEN** 前端调用任意 `CDPService.CDPxxx("nonexistent")` 方法
- **THEN** 后端返回错误 `"cdp: 设备未找到 nonexistent"`
- **AND** 前端 `cdpStore.lastError` 更新，UI 显示告警横幅

### Requirement: CDP 校验仪 UI 页面

系统 SHALL 在 `/calibrator` 路由提供 CDP 校验仪操作页面，包含设备信息卡片、测量值大数字显示、历史曲线、清零/取消清零操作按钮、波特率切换、错误告警横幅。

#### Scenario: 用户进入校验仪页面

- **WHEN** 用户在侧栏点击"压力校验仪"
- **THEN** 路由跳转到 `/calibrator`
- **AND** 页面挂载时调用 `cdpStore.refresh("cdp-1")` 并发拉取 measurement/range/deviceInfo
- **AND** 启动 1s 节拍定时器调用 `readMeasurement` 刷新测量值
- **AND** 卸载时取消定时器

#### Scenario: 用户执行清零

- **WHEN** 用户点击"清零"按钮
- **THEN** 调用 `cdpStore.zeroClear("cdp-1")` → `CDPService.CDPZeroClear`
- **AND** 按钮显示 loading 状态直至响应返回
- **WHEN** 设备返回错误 1030（数据不在清零范围）
- **THEN** `cdpStore.lastError` 更新为 "数据不在清零范围"
- **AND** 顶部告警横幅显示错误，3 秒后自动消失

#### Scenario: 历史测量曲线

- **WHEN** 1s 定时器每秒拉取一次 `readMeasurement`
- **THEN** 测量值追加到本地历史数组（保留最近 60 个采样点）
- **AND** recharts `LineChart` 实时绘制压力趋势曲线
- **AND** X 轴为时间，Y 轴为压力值（Pa）

### Requirement: CDP 配置持久化

系统 SHALL 在系统设置页面提供 CDP 校验仪的串口配置入口，配置项持久化到 `settingsStore` 的 localStorage 中，应用启动时读取并注册到 `device.Manager`。

#### Scenario: 用户配置串口

- **WHEN** 用户在 `/settings` 页面"压力校验仪（CDP）配置"卡片输入串口号 `COM8`、模块地址 `001`、波特率 `4800`、自动连接 `true`
- **WHEN** 点击"保存设置"
- **THEN** `settingsStore.update({cdpPort: "COM8", cdpAddress: "001", cdpBaudRate: 4800, cdpAutoConnect: true})` 写入 localStorage
- **AND** 提示"系统设置已保存"
- **AND** 提示"重启应用后生效"（设备注册仅在启动时执行）

#### Scenario: 应用启动时注册 CDP 设备

- **WHEN** `App.Startup` 读取 `settingsStore.cdpAutoConnect == true`
- **THEN** 构造 `ports.DeviceConfig{ID: "cdp-1", Type: DeviceTypeCDP, Driver: "cdp", Options: {port: cdpPort, baudRate: cdpBaudRate, address: cdpAddress}}`
- **AND** 调用 `device.Manager.Register(ctx, cfg)` 注册设备
- **AND** 失败仅记日志不阻塞应用启动
- **WHEN** `cdpAutoConnect == false`
- **THEN** 注册 mock CDP 设备（`Driver: "mock"`）保持 Dashboard 设备汇总完整

### Requirement: 设备管理页 CDP 类型展示

系统 SHALL 在 `/devices` 页面的设备列表中正确展示 `cdp_calibrator` 类型设备的中文名称。

#### Scenario: 设备列表展示 CDP

- **WHEN** `DevicesPage` 的 `typeLabel` 映射中包含 `cdp_calibrator: '压力校验仪'`
- **AND** 设备 `cdp-1` 已注册到 `device.Manager`
- **THEN** 表格"类型"列显示"压力校验仪"
- **AND** 表格"状态"列根据 `device.Status` 显示对应颜色 Tag

## MODIFIED Requirements

### Requirement: 设备在线汇总（FR-SYS-02）

SRS-v2 §3.11 FR-SYS-02 要求展示设备在线汇总。新增 CDP 设备类型后：

- 设备汇总状态灯（AppShell 顶部）将 CDP 纳入聚合：CDP 掉线 → 红灯
- `/devices` 页面表格新增 CDP 设备行，类型列显示"压力校验仪"
- 默认 mock 设备配置（`registerDefaultMockDevices`）增加 `cdp-1`，保持 Dashboard 设备汇总数量一致

### Requirement: 系统设置页面（FR-AUTO-05~08 扩展）

`SettingsPage` 新增"压力校验仪（CDP）配置"卡片，与"运动控制全局参数"卡片并列。该卡片字段：

- 串口号（文本输入，默认 `COM8`）
- 模块地址（数字输入 1~127，默认 1，显示时补零为 001）
- 波特率（Select：4800/9600/19200/38400/115200，默认 4800）
- 自动连接（Switch，默认 false）

`settingsStore` 版本升至 3，新增 4 个字段，`partialize` 同步更新；旧版本数据由 zustand persist 自动合并。

## REMOVED Requirements

无删除。本 spec 为纯增量，不改动现有任何驱动行为：`pressure`/`dut`/`env_sensor` 驱动保持占位实现，CDP 作为独立设备类型并行存在。
