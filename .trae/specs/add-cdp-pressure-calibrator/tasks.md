# Tasks

## 后端：CDP 协议与客户端（Task 1-3）

- [ ] Task 1: 新增 `adapters/outbound/device/cdp/protocol.go`：CDP ASCII 协议常量与工具
  - [ ] SubTask 1.1: 定义常量 `DefaultBaudRate = 4800`/`DefaultAddress = "001"`/`Terminator = 0x00`/`ReadTimeout = 2 * time.Second`/`DefaultDataBits = 8`/`DefaultStopBits = 2`
  - [ ] SubTask 1.2: 定义 `errorMap` 错误码 → 中文描述映射（15 个错误码：1015/1025/1007/1030/1006/1005/1001/1013/1014/1018/1023/1024/1031/1040/1041）
  - [ ] SubTask 1.3: 定义 `CDPError struct{ Code string; Msg string }` 与 `Error()` 方法
  - [ ] SubTask 1.4: 实现 `normalizeAddress(addr string) string`：去除前导零用于比较
  - [ ] SubTask 1.5: 实现 `buildCommand(address, rw, cmd string, params ...string) []byte`：拼接 `address:rw:cmd:params...` + `0x00`
  - [ ] SubTask 1.6: 实现 `parseResponse(resp string, expectedAddress, expectedCmd string) (data string, err error)`：拆分 `:` 校验地址/指令/错误码
  - [ ] SubTask 1.7: 单元测试 `protocol_test.go`：覆盖 `buildCommand` 拼接、`parseResponse` 成功/错误码/地址不匹配/指令不匹配/格式非法

- [ ] Task 2: 新增 `adapters/outbound/device/cdp/client.go`：CDP 串口客户端
  - [ ] SubTask 2.1: 定义最小串口契约 `serialPort interface { io.ReadWriter; ResetInputBuffer() error; Close() error }`
  - [ ] SubTask 2.2: 定义 `Client struct { port serialPort; address string; mu sync.Mutex }`
  - [ ] SubTask 2.3: 实现 `NewClient(portName, address string) (*Client, error)`：使用 `go.bug.st/serial.Open` + `serial.Mode{BaudRate: 4800, DataBits: 8, Parity: NoParity, StopBits: TwoStopBits}`
  - [ ] SubTask 2.4: 实现 `NewClientWithPort(port serialPort, address string) *Client`：注入式构造（测试用）
  - [ ] SubTask 2.5: 实现 `Close() error`：调用 `port.Close()`，nil 安全
  - [ ] SubTask 2.6: 实现 `sendCommand(rw, cmd string, params ...string) (string, error)`：
    - 加锁 `c.mu`（保护串口并发访问）
    - 调用 `buildCommand` 构造指令
    - 调用 `port.ResetInputBuffer()` 清空接收缓冲区
    - 调用 `port.Write(sendData)` 发送
    - 逐字节 `port.Read` 至 `0x00` 终止符或 `ReadTimeout` 超时
    - 调用 `parseResponse` 解析响应
  - [ ] SubTask 2.7: 实现 9 个对外方法：
    - `ReadMeasurement() (value float64, unit string, err error)`：`R:MRMD`，解析 ` value:UNIT`
    - `ReadSoftwareVersion() (string, error)`：`R:OVER`
    - `ReadSensorType() (string, error)`：`R:OSENS`，返回 "A"/"D"/"G"
    - `ReadAccuracy() (string, error)`：`R:OACCY`
    - `ReadCalibrationDate() (string, error)`：`R:OCDATE`
    - `ReadRange() (minVal, maxVal, sensType, accuracy string, err error)`：`R:ORAN`，按 `:` 拆 4 段
    - `ZeroClear() error`：`W:OZERO`
    - `CancelZero() error`：`W:MZERO`
    - `SetBaudRate(baud int) error`：`W:OBAUD`，校验 baud ∈ {4800,9600,19200,38400,115200}
  - [ ] SubTask 2.8: 单元测试 `client_test.go`：使用 fake `serialPort`（基于 `bytes.Buffer` + 手写 `ResetInputBuffer`）覆盖：
    - 成功响应：`001:F:MRMD: 0.000005:KPA` → `(0.000005, "KPA", nil)`
    - 错误码响应：`001:E:OZERO:1030` → `*CDPError{Code:"1030"}`
    - 超时：fake 不返回 `0x00`，2s 后超时
    - 地址不匹配：`002:F:MRMD:...`
    - 指令不匹配：`001:F:OVER:...` 期望 MRMD
    - 解析失败：响应少于 3 段

- [ ] Task 3: 新增 `adapters/outbound/device/cdp/driver.go`：实现 `device.Driver` 接口
  - [ ] SubTask 3.1: 定义 `Config struct { Port string; BaudRate int; DataBits int; StopBits int; Parity string; Address string }`
  - [ ] SubTask 3.2: 实现 `ParseConfig(opts map[string]string) (Config, error)`：从 `opts["port"]/["baudRate"]/["address"]/["dataBits"]/["stopBits"]/["parity"]` 解析；缺省值 4800/8/2/N/001；`port` 为空返回错误
  - [ ] SubTask 3.3: 定义 `Driver struct { cfg Config; mu sync.Mutex; client *Client }` 与 `New(cfg Config) *Driver`
  - [ ] SubTask 3.4: 实现 `Connect(ctx context.Context) error`：调用 `NewClient(cfg.Port, cfg.Address)`；幂等（已连接直接返回 nil）；失败时不修改 `client`
  - [ ] SubTask 3.5: 实现 `Disconnect() error`：调用 `client.Close()` 后置 nil；nil 安全；幂等
  - [ ] SubTask 3.6: 实现 `ReadOnce(ctx context.Context) (ports.Reading, error)`：
    - 调用 `client.ReadMeasurement()`
    - 失败返回错误（`BaseDevice` 处理状态切换）
    - 成功映射到 `ports.Reading.Fields`：
      - `pressure`：value × 1000（kPa → Pa）若 unit == "KPA"；value × 1000000 若 unit == "MPA"
      - `unit`：1=KPA / 2=MPA（数字编码）
      - `raw_value`：原始 value
  - [ ] SubTask 3.7: 实现 `WriteOnce(ctx context.Context, cmd ports.Command) error`：根据 `cmd.Name` 路由：
    - `zero_clear` → `client.ZeroClear()`
    - `cancel_zero` → `client.CancelZero()`
    - `set_baud_rate` → `client.SetBaudRate(int(cmd.Params["baud"]))`
    - 其他 → 返回 `"cdp: 不支持的命令 %s"`
  - [ ] SubTask 3.8: 单元测试 `driver_test.go`：使用 `NewClientWithPort` 注入 fake 验证：
    - `Connect` 后 `ReadOnce` 返回正确 Fields
    - `WriteOnce` 路由 `zero_clear` 发送 `001:W:OZERO\x00`
    - `WriteOnce` 不支持的命令返回错误
    - `Disconnect` 后 `ReadOnce` 返回"未连接"错误

## 后端：设备类型注册与工厂装配（Task 4-6）

- [ ] Task 4: 修改 `ports/device.go` 增加 `DeviceTypeCDP` 常量
  - [ ] SubTask 4.1: 新增 `DeviceTypeCDP DeviceType = "cdp_calibrator"` 常量与注释"压力校验仪（CDP 模块式）"
  - [ ] SubTask 4.2: 更新 `Reading.Fields` 注释，增加 `cdp_calibrator: pressure/unit/raw_value` 示例

- [ ] Task 5: 修改 `adapters/outbound/device/mock/driver.go` 增加 `DeviceTypeCDP` 分支
  - [ ] SubTask 5.1: 在 `ReadOnce` 的 `switch d.typ` 中增加 `case ports.DeviceTypeCDP`：
    - 返回 `Fields["pressure"] = 101325`（101.325 kPa）
    - `Fields["unit"] = 1`（KPA 编码）
    - `Fields["raw_value"] = 101.325 + 0.01 * (rand.Float64() - 0.5)`（带小噪声）
  - [ ] SubTask 5.2: 在 `WriteOnce` 的 `switch cmd.Name` 中增加 CDP 命令分支（mock 模式下 no-op 返回 nil）：`zero_clear`/`cancel_zero`/`set_baud_rate`
  - [ ] SubTask 5.3: 更新包注释，补充 CDP 设备类型说明

- [ ] Task 6: 修改 `adapters/outbound/device/factory.go` 增加 `cdp` 分支
  - [ ] SubTask 6.1: 在 import 中增加 `"w497/desktop-wails/adapters/outbound/device/cdp"`
  - [ ] SubTask 6.2: 在 `Create` 的 `switch cfg.Driver` 中增加 `case "cdp":`
    - 调用 `cdp.ParseConfig(cfg.Options)` 解析配置
    - 调用 `cdp.New(cfg)` 构造驱动
    - 包装为 `NewBase(cfg, ..., f.logger)` 返回
  - [ ] SubTask 6.3: 更新工厂注释，补充 CDP 驱动说明

## 后端：Wails Service 与应用装配（Task 7-9）

- [ ] Task 7: 新增 `adapters/inbound/wails/cdp_service.go`：CDPService 暴露 API
  - [ ] SubTask 7.1: 定义 DTO 结构（含 JSON tag，camelCase）：
    - `CDPMeasurementDTO { Value float64; Unit string; ValuePa float64 }`
    - `CDPRangeDTO { MinValue float64; MaxValue float64; Unit string; SensorType string; Accuracy string }`
    - `CDPDeviceInfoDTO { SoftwareVersion string; SensorType string; Accuracy string; CalibrationDate string; BaudRate int }`
  - [ ] SubTask 7.2: 定义 `CDPService struct { mgr *device.Manager; logger ports.ILogger }` 与 `NewCDPService(mgr, logger) *CDPService`
  - [ ] SubTask 7.3: 实现 `CDPReadMeasurement(id string) (CDPMeasurementDTO, error)`：
    - 通过 `mgr.Get(id)` 找到设备；未找到返回错误
    - 校验 `dev.Type() == ports.DeviceTypeCDP`，否则返回错误
    - 调用 `dev.Read(ctx)` 获取 Reading
    - 从 `Fields["pressure"]/["unit"]/["raw_value"]` 构造 DTO
  - [ ] SubTask 7.4: 实现 `CDPZeroClear(id string) error`：调用 `dev.Write(ctx, Command{Name: "zero_clear"})`
  - [ ] SubTask 7.5: 实现 `CDPCancelZero(id string) error`：调用 `dev.Write(ctx, Command{Name: "cancel_zero"})`
  - [ ] SubTask 7.6: 实现 `CDPSetBaudRate(id string, baud int) error`：调用 `dev.Write(ctx, Command{Name: "set_baud_rate", Params: {"baud": float64(baud)}})`
  - [ ] SubTask 7.7: 实现 `CDPReadRange(id string) (CDPRangeDTO, error)`：通过类型断言拿到 `*cdp.Driver`，调用其底层 `client.ReadRange()`；或扩展 `Driver` 暴露 `ReadRange()` 方法
  - [ ] SubTask 7.8: 实现 `CDPReadSoftwareVersion(id string) (string, error)`：同上路径调用 `client.ReadSoftwareVersion()`
  - [ ] SubTask 7.9: 实现 `CDPReadSensorType(id string) (string, error)`：同上路径调用 `client.ReadSensorType()`
  - [ ] SubTask 7.10: 实现 `CDPGetDeviceInfo(id string) (CDPDeviceInfoDTO, error)`：并发调用 `ReadSoftwareVersion`/`ReadSensorType`/`ReadAccuracy`/`ReadCalibrationDate`，合并为 DTO
  - [ ] SubTask 7.11: 单元测试 `cdp_service_test.go`：mock `device.Manager` 验证 DTO 转换与错误路径

- [ ] Task 8: 修改 `adapters/inbound/wails/app.go` 装配 CDPService 与设备注册
  - [ ] SubTask 8.1: `App` 结构新增 `CDPService *CDPService` 字段
  - [ ] SubTask 8.2: `Startup` 中在 `DeviceService` 初始化后构造 `a.CDPService = NewCDPService(a.devices, a.logger)`
  - [ ] SubTask 8.3: `registerDefaultMockDevices` 增加 `{ID: "cdp-1", Type: ports.DeviceTypeCDP, Driver: "mock", SampleRate: 1}`
  - [ ] SubTask 8.4: `registerRealDevices` 增加 `{ID: "cdp-1", Type: ports.DeviceTypeCDP, Driver: "cdp", SampleRate: 1, Options: {port: "COM8", baudRate: "4800", address: "001"}}`
  - [ ] SubTask 8.5: 新增 `registerCDPFromSettings(ctx)` 方法：从前端配置文件读取 `cdpPort/cdpAddress/cdpBaudRate/cdpAutoConnect`（暂用环境变量或配置文件占位，待 Task 17 前端写入后打通）
  - [ ] SubTask 8.6: `Startup` 中根据 `cdpAutoConnect` 选择注册真实或 mock CDP 设备；失败仅记日志不阻塞启动

- [ ] Task 9: 修改 `main.go` 注册 `CDPService` 与 `go.mod` 增加 `go.bug.st/serial`
  - [ ] SubTask 9.1: `main.go` 的 `Services` 列表追加 `application.NewService(app.CDPService)`
  - [ ] SubTask 9.2: `go.mod` 增加 `go.bug.st/serial v1.14.0`（require 块）
  - [ ] SubTask 9.3: 运行 `go mod tidy` 同步 indirect 依赖
  - [ ] SubTask 9.4: 运行 `go build ./...` 确认编译通过

## 前端：类型/服务/Store（Task 10-12）

- [ ] Task 10: 新增 `frontend/src/shared/types/cdp.ts`：CDP 类型定义
  - [ ] SubTask 10.1: 定义 `CDPUnit = 'KPA' | 'MPA' | 'PA'`
  - [ ] SubTask 10.2: 定义 `CDPSensorType = 'A' | 'D' | 'G'`（A=绝压, D=差压, G=表压）
  - [ ] SubTask 10.3: 定义 `CDPMeasurement { value: number; unit: CDPUnit; valuePa: number }`
  - [ ] SubTask 10.4: 定义 `CDPRange { minValue: number; maxValue: number; unit: CDPUnit; sensorType: CDPSensorType; accuracy: string }`
  - [ ] SubTask 10.5: 定义 `CDPDeviceInfo { softwareVersion: string; sensorType: CDPSensorType; accuracy: string; calibrationDate: string; baudRate: number }`
  - [ ] SubTask 10.6: 导出常量 `CDP_DEFAULT_PORT = 'COM8'`、`CDP_DEFAULT_ADDRESS = '001'`、`CDP_DEFAULT_BAUD_RATE = 4800`、`CDP_BAUD_RATES = [4800, 9600, 19200, 38400, 115200]`、`CDP_DEFAULT_DEVICE_ID = 'cdp-1'`

- [ ] Task 11: 新增 `frontend/src/services/cdpService.ts`：Wails 调用封装
  - [ ] SubTask 11.1: 复用 `runtimeCall()` 模式（与 motionService 一致）
  - [ ] SubTask 11.2: 定义 `SVC_CDP = 'w497/desktop-wails/adapters/inbound/wails.CDPService'`
  - [ ] SubTask 11.3: 导出 `readMeasurement(id: string): Promise<CDPMeasurement>`
  - [ ] SubTask 11.4: 导出 `zeroClear(id: string): Promise<void>` / `cancelZero(id: string): Promise<void>`
  - [ ] SubTask 11.5: 导出 `setBaudRate(id: string, baud: number): Promise<void>`
  - [ ] SubTask 11.6: 导出 `readRange(id: string): Promise<CDPRange>` / `readSoftwareVersion(id: string): Promise<string>` / `readSensorType(id: string): Promise<string>`
  - [ ] SubTask 11.7: 导出 `getDeviceInfo(id: string): Promise<CDPDeviceInfo>`
  - [ ] SubTask 11.8: 单元测试 `cdpService.test.ts`：mock `runtimeCall` 验证 7 个方法的方法名与参数序列化

- [ ] Task 12: 新增 `frontend/src/stores/cdpStore.ts`：Zustand store
  - [ ] SubTask 12.1: 定义 `CDPStoreState`：
    - `measurement: CDPMeasurement | null`
    - `range: CDPRange | null`
    - `deviceInfo: CDPDeviceInfo | null`
    - `history: Array<{ time: number; valuePa: number }>`（最近 60 个采样点）
    - `loading: boolean`
    - `lastError: string`
  - [ ] SubTask 12.2: 实现 `refresh(id: string): Promise<void>`：并发调用 `readMeasurement` + `readRange` + `getDeviceInfo`，使用 `Promise.allSettled` 容错
  - [ ] SubTask 12.3: 实现 `pollMeasurement(id: string): Promise<void>`：仅调用 `readMeasurement`，将结果追加到 `history`（超出 60 个时弹出最早一条）
  - [ ] SubTask 12.4: 实现 `zeroClear(id: string): Promise<void>` / `cancelZero(id: string): Promise<void>`：调用 service，成功后调用 `pollMeasurement(id)` 刷新读数
  - [ ] SubTask 12.5: 实现 `setBaudRate(id: string, baud: number): Promise<void>`
  - [ ] SubTask 12.6: 实现 `clearError(): void`：清空 `lastError`
  - [ ] SubTask 12.7: 实现 `reset(): void`：重置全部状态
  - [ ] SubTask 12.8: 单元测试 `cdpStore.test.ts`：mock service，验证 refresh/pollMeasurement/zeroClear 流程

## 前端：UI 页面与配置（Task 13-16）

- [ ] Task 13: 新增 `frontend/src/features/cdp/CalibratorPage.tsx`：CDP 校验仪页面
  - [ ] SubTask 13.1: 整体布局：`Row` + `Col` 三行结构：
    - Row 1: 设备信息卡片（Col span=24）
    - Row 2: 测量值大数字卡片（Col span=16）+ 操作按钮卡片（Col span=8）
    - Row 3: 历史曲线卡片（Col span=24）
  - [ ] SubTask 13.2: 设备信息卡片：显示设备 ID（cdp-1）/连接状态 Tag/软件版本/传感器类型（A/D/G → 绝压/差压/表压中文）/量程范围/精度
  - [ ] SubTask 13.3: 测量值卡片：大字号显示（48px）当前压力值 + 单位（KPA/MPA/PA）；下方显示 Pa 单位的等价值（小字号）
  - [ ] SubTask 13.4: 操作按钮卡片：`清零`/`取消清零`/`刷新`/`波特率切换`（Select 下拉，含 5 个选项）；按钮显示 loading 状态
  - [ ] SubTask 13.5: 历史曲线卡片：使用 recharts `LineChart` 绘制最近 60 秒压力趋势；X 轴时间 HH:MM:SS，Y 轴 Pa
  - [ ] SubTask 13.6: 错误告警横幅：`cdpStore.lastError` 非空时显示 Ant Design `Alert`（type=error），3 秒后自动调用 `clearError()`
  - [ ] SubTask 13.7: `useEffect` 挂载时调用 `cdpStore.refresh(CDP_DEFAULT_DEVICE_ID)`，启动 1s 定时器调用 `pollMeasurement`；卸载时清理
  - [ ] SubTask 13.8: `清零`/`取消清零` 按钮二次确认（Ant Design `Modal.confirm`）
  - [ ] SubTask 13.9: 单元测试 `CalibratorPage.test.tsx`：渲染空状态 / 渲染有 measurement / 点击清零 / 错误告警显示

- [ ] Task 14: 修改 `frontend/src/app/router.tsx` 与 `AppShell.tsx` 新增 `/calibrator` 路由与导航项
  - [ ] SubTask 14.1: `router.tsx` 增加 `import { CalibratorPage } from '@/features/cdp/CalibratorPage'`
  - [ ] SubTask 14.2: `router.tsx` 在 children 中增加 `{ path: 'calibrator', element: <CalibratorPage /> }`
  - [ ] SubTask 14.3: `AppShell.tsx` 增加 `import { DashboardOutlined } from '@ant-design/icons'`（复用现有图标，或选 `CompassOutlined` 区分）
  - [ ] SubTask 14.4: `AppShell.tsx` 的 `navItems` 数组在"运动控制"后增加 `{ key: '/calibrator', icon: <CompassOutlined />, label: '压力校验仪' }`

- [ ] Task 15: 修改 `frontend/src/features/devices/DevicesPage.tsx` 的 `typeLabel` 映射
  - [ ] SubTask 15.1: 在 `typeLabel` 对象增加 `cdp_calibrator: '压力校验仪'`

- [ ] Task 16: 修改 `frontend/src/features/settings/SettingsPage.tsx` 与 `settingsStore.ts` 新增 CDP 配置
  - [ ] SubTask 16.1: `settingsStore.ts` 新增字段：
    - `cdpPort: string`（默认 `'COM8'`）
    - `cdpAddress: string`（默认 `'001'`）
    - `cdpBaudRate: number`（默认 `4800`）
    - `cdpAutoConnect: boolean`（默认 `false`）
  - [ ] SubTask 16.2: `settingsStore.ts` 的 `DEFAULTS` 增加上述 4 个字段默认值
  - [ ] SubTask 16.3: `settingsStore.ts` 的 `partialize` 同步新增 4 个字段
  - [ ] SubTask 16.4: `settingsStore.ts` 的 `version` 升至 3
  - [ ] SubTask 16.5: `SettingsPage.tsx` 的 `SettingsFormValues` 接口增加上述 4 个字段
  - [ ] SubTask 16.6: `SettingsPage.tsx` 的 `initialValues` 增加上述 4 个字段
  - [ ] SubTask 16.7: `SettingsPage.tsx` 新增 Card "压力校验仪（CDP）配置"：
    - 串口号：`Input` 文本输入（placeholder "COM8"）
    - 模块地址：`InputNumber` 1~127，formatter 补零为 3 位
    - 波特率：`Select` 5 个选项
    - 自动连接：`Switch`
  - [ ] SubTask 16.8: 单元测试 `settingsStore.test.ts` 验证新增 4 个字段持久化与 version 3 迁移

## 集成与端到端验证（Task 17-18）

- [ ] Task 17: 后端读取前端 CDP 配置注册设备
  - [ ] SubTask 17.1: 在 `App.Startup` 中读取 `%APPDATA%/W497/settings.json`（前端 settingsStore 持久化路径，或新增独立配置文件）；若不存在则使用默认值
  - [ ] SubTask 17.2: 根据读取的 `cdpAutoConnect` 选择注册真实或 mock CDP 设备
  - [ ] SubTask 17.3: 真实设备注册失败仅记日志，回退注册 mock CDP 保持设备汇总完整
  - [ ] SubTask 17.4: 验证 `device.Manager` 中 CDP 设备 ID 为 `cdp-1`，前端可访问

- [ ] Task 18: 端到端验证
  - [ ] SubTask 18.1: 启动应用，访问 `/calibrator` 页面，确认空状态显示正确（mock 模式下 measurement=101325 Pa）
  - [ ] SubTask 18.2: 点击"刷新"按钮，确认 measurement/range/deviceInfo 三个字段都拉取成功
  - [ ] SubTask 18.3: 点击"清零"按钮 → 二次确认 → 调用成功（mock 模式 no-op）
  - [ ] SubTask 18.4: 1s 定时器启动，历史曲线开始绘制
  - [ ] SubTask 18.5: 切换到 `/devices`，确认 `cdp-1` 设备行显示"压力校验仪"类型
  - [ ] SubTask 18.6: 切换到 `/settings`，修改 CDP 配置（COM8/001/4800/false），保存后重启应用，确认配置生效
  - [ ] SubTask 18.7: 真实 CDP 设备接入测试：将 CDP 校验仪接至 COM8，启动应用，确认 measurement 实时变化
  - [ ] SubTask 18.8: 错误路径：拔掉串口线 → 设备状态变 error → 告警横幅显示 → 重连后恢复
  - [ ] SubTask 18.9: 运行 `go test ./...` 全部通过
  - [ ] SubTask 18.10: 运行 `npm run test` / `npm run typecheck` / `npm run build` 全部通过

# Task Dependencies

- Task 2 依赖 Task 1（client 使用 protocol 工具）
- Task 3 依赖 Task 2（driver 使用 client）
- Task 5 依赖 Task 4（mock 使用 DeviceTypeCDP 常量）
- Task 6 依赖 Task 3 + Task 4（factory 创建 cdp.Driver，依赖 DeviceTypeCDP）
- Task 7 依赖 Task 3 + Task 6（service 通过 manager 操作 cdp 设备）
- Task 8 依赖 Task 7（app 装配 service）
- Task 9 依赖 Task 8（main 注册 service）
- Task 11 依赖 Task 10（service 使用 types）
- Task 12 依赖 Task 11（store 使用 service）
- Task 13 依赖 Task 12（page 使用 store）
- Task 14 依赖 Task 13（router 引用 page）
- Task 15 独立（typeLabel 扩展）
- Task 16 独立（settings 扩展，与后端 Task 17 配合）
- Task 17 依赖 Task 9 + Task 16（后端读取前端配置）
- Task 18 依赖所有前置任务

## Parallelizable Work

- Task 1 + Task 10（Go 协议工具 + TS 类型，独立定义）
- Task 4 + Task 5 + Task 15（DeviceType 常量 + mock 分支 + typeLabel，三处独立扩展）
- Task 13 + Task 16（前端 UI 页面 + 设置页扩展，可并行）
- Task 11 + Task 12 + Task 13（前端 service/store/page 串行，但可与后端 Task 7-9 并行）

## 关键设计取舍

1. **CDP 作为独立设备类型 `cdp_calibrator`**，而非改造现有 `pressure` 驱动：
   - `pressure` 是系统差压传感器（皮托管动压，参与实时 PID 闭环），不能中断
   - CDP 是标准压力源（仅用于校准/核验，按需读取）
   - 两者用途不同，混用会破坏 SRS-v2 §3.3 FR-SENS 系列的语义

2. **`go.bug.st/serial` 作为串口库**：
   - CGO-free，跨平台（Windows/Linux/macOS）
   - 项目当前 `pressure`/`dut`/`env_sensor` 都是 TODO 占位，未来真实实现可复用同一串口库
   - 不强制本次 spec 改造它们

3. **CDP 配置存放在 `settingsStore`**（localStorage），而非独立 Profile YAML：
   - 系统通常只有一台 CDP 校验仪，无需多 Profile 管理
   - 复用 settingsStore 持久化机制，避免新增 YAML 文件
   - 应用启动时读取 localStorage 配置注册设备（通过 `%APPDATA%/W497/settings.json` 或前端 wails 调用拉取）

4. **CDP 不参与 100ms WS 状态轮询**：
   - CDP 是按需读取设备，1s 节拍已足够
   - 减少不必要的串口 I/O，避免干扰其他设备
   - 用户在 `/calibrator` 页面时才轮询，离开页面停止

5. **`serialPort` 接口抽象**：将 `go.bug.st/serial.Port` 抽象为 `io.ReadWriter + ResetInputBuffer + Close` 最小契约，便于单测注入 fake 实现（参考 `motion/b140/controller_test.go` 的 `net.Pipe` 思路）。
