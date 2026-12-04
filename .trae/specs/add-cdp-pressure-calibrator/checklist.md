# Checklist

## 后端：CDP 协议与客户端

- [ ] `adapters/outbound/device/cdp/protocol.go` 定义常量 `DefaultBaudRate`/`DefaultAddress`/`Terminator`/`ReadTimeout`/`DefaultDataBits`/`DefaultStopBits`
- [ ] `errorMap` 包含 15 个错误码 → 中文描述映射（1015/1025/1007/1030/1006/1005/1001/1013/1014/1018/1023/1024/1031/1040/1041）
- [ ] `CDPError` 结构体实现 `error.Error()` 方法，输出 `device error code: <Code>, message: <Msg>` 格式
- [ ] `normalizeAddress` 正确处理 `"001" → "1"`、`"0" → "0"`、`" 010 " → "10"` 三类边界
- [ ] `buildCommand` 拼接结果为 `address:rw:cmd:param1:param2\x00`，最后字节为 `0x00`
- [ ] `parseResponse` 校验响应地址、指令、错误状态，返回数据段或 `*CDPError`
- [ ] `protocol_test.go` 覆盖 `buildCommand`/`parseResponse` 的成功/错误码/地址不匹配/指令不匹配/格式非法 5 类场景
- [ ] `adapters/outbound/device/cdp/client.go` 定义 `serialPort` 接口（`io.ReadWriter` + `ResetInputBuffer` + `Close`）
- [ ] `Client` 结构含 `port serialPort` + `address string` + `mu sync.Mutex`，所有公开方法并发安全
- [ ] `NewClient(portName, address)` 使用 `serial.Mode{BaudRate: 4800, DataBits: 8, Parity: NoParity, StopBits: TwoStopBits}` 打开串口
- [ ] `NewClientWithPort(port, address)` 支持注入式构造（测试用）
- [ ] `sendCommand` 加锁 `mu` → 调用 `ResetInputBuffer` 清空缓冲 → `Write` 发送 → 逐字节 `Read` 至 `0x00` 或 `ReadTimeout` 超时
- [ ] 9 个对外方法（`ReadMeasurement`/`ReadSoftwareVersion`/`ReadSensorType`/`ReadAccuracy`/`ReadCalibrationDate`/`ReadRange`/`ZeroClear`/`CancelZero`/`SetBaudRate`）正确构造命令并解析响应
- [ ] `ReadMeasurement` 解析 `" 0.000005:KPA"` 格式，正确返回 `(0.000005, "KPA", nil)`
- [ ] `ReadRange` 解析 4 段格式 `min:max:type:accuracy`，去空格
- [ ] `SetBaudRate` 校验 baud ∈ {4800, 9600, 19200, 38400, 115200}，非法值返回错误
- [ ] `client_test.go` 使用 fake `serialPort`（基于 `bytes.Buffer` + 手写 `ResetInputBuffer`）覆盖：
  - 成功响应：`001:F:MRMD: 0.000005:KPA` → `(0.000005, "KPA", nil)`
  - 错误码响应：`001:E:OZERO:1030` → `*CDPError{Code:"1030", Msg:"数据不在清零范围"}`
  - 超时：fake 不返回 `0x00`，2s 后返回 `"read timeout: 0x00 terminator not received"`
  - 地址不匹配：`002:F:MRMD:...` → `"address mismatch: expected 001, got 002"`
  - 指令不匹配：响应 CMD ≠ 请求 CMD → `"command mismatch"`
  - 解析失败：响应少于 3 段 → `"invalid response format"`

## 后端：CDP Driver 适配层

- [ ] `adapters/outbound/device/cdp/driver.go` 定义 `Config` 结构（Port/BaudRate/DataBits/StopBits/Parity/Address）
- [ ] `ParseConfig` 从 `DeviceConfig.Options` 解析；`port` 为空返回错误；缺省值 4800/8/2/N/001
- [ ] `Driver` 结构含 `cfg Config` + `mu sync.Mutex` + `client *Client`
- [ ] `Connect(ctx)` 调用 `NewClient(cfg.Port, cfg.Address)`；幂等（已连接直接返回 nil）
- [ ] `Disconnect()` 调用 `client.Close()` 后置 nil；nil 安全；幂等
- [ ] `ReadOnce(ctx)` 调用 `client.ReadMeasurement()` 并映射到 `ports.Reading.Fields`：
  - `pressure`：根据 `unit` 转换为 Pa（KPA × 1000 / MPA × 1000000）
  - `unit`：1=KPA / 2=MPA（数字编码，便于前端 switch）
  - `raw_value`：原始 float64 读数
- [ ] `WriteOnce(ctx, cmd)` 根据 `cmd.Name` 路由到 `zero_clear`/`cancel_zero`/`set_baud_rate`；不支持的命令返回错误
- [ ] `driver_test.go` 使用 `NewClientWithPort` 注入 fake 验证：
  - `Connect` 后 `ReadOnce` 返回正确 `Fields`
  - `WriteOnce("zero_clear")` 触发 `001:W:OZERO\x00` 发送
  - `WriteOnce("unknown")` 返回 `"cdp: 不支持的命令"`
  - `Disconnect` 后 `ReadOnce` 返回 `"cdp: 未连接"` 错误

## 后端：设备类型与工厂装配

- [ ] `ports/device.go` 新增 `DeviceTypeCDP DeviceType = "cdp_calibrator"` 常量
- [ ] `ports/device.go` 更新 `Reading.Fields` 注释，补充 `cdp_calibrator: pressure/unit/raw_value` 示例
- [ ] `adapters/outbound/device/mock/driver.go` 在 `ReadOnce` 的 `switch d.typ` 中增加 `case ports.DeviceTypeCDP`：
  - 返回 `Fields["pressure"] = 101325`（101.325 kPa）
  - `Fields["unit"] = 1`（KPA 编码）
  - `Fields["raw_value"] = 101.325 + ±0.01 噪声`
- [ ] `mock/driver.go` 在 `WriteOnce` 中增加 `zero_clear`/`cancel_zero`/`set_baud_rate` 命令分支（mock no-op 返回 nil）
- [ ] `adapters/outbound/device/factory.go` import 增加 `"w497/desktop-wails/adapters/outbound/device/cdp"`
- [ ] `factory.go` 在 `Create` 的 `switch cfg.Driver` 中增加 `case "cdp":` 分支，调用 `cdp.ParseConfig` + `cdp.New`
- [ ] `factory.go` 注释补充 CDP 驱动说明

## 后端：Wails Service 与应用装配

- [ ] `adapters/inbound/wails/cdp_service.go` 定义 DTO 结构（含 JSON tag，camelCase）：
  - `CDPMeasurementDTO { Value float64; Unit string; ValuePa float64 }`
  - `CDPRangeDTO { MinValue float64; MaxValue float64; Unit string; SensorType string; Accuracy string }`
  - `CDPDeviceInfoDTO { SoftwareVersion string; SensorType string; Accuracy string; CalibrationDate string; BaudRate int }`
- [ ] `CDPService` 结构含 `mgr *device.Manager` + `logger ports.ILogger`
- [ ] `NewCDPService(mgr, logger)` 构造函数
- [ ] `CDPReadMeasurement(id)` 通过 `mgr.Get(id)` 找到设备 + 校验类型 + 调用 `Read` + 构造 DTO
- [ ] `CDPZeroClear(id)` / `CDPCancelZero(id)` / `CDPSetBaudRate(id, baud)` 调用 `dev.Write`
- [ ] `CDPReadRange(id)` / `CDPReadSoftwareVersion(id)` / `CDPReadSensorType(id)` 通过类型断言或扩展 Driver 暴露方法调用底层 `client`
- [ ] `CDPGetDeviceInfo(id)` 并发调用 4 个读取方法合并为 DTO
- [ ] 设备未找到或类型不匹配返回错误 `"cdp: 设备未找到 <id>"` 或 `"设备 <id> 非 CDP 校验仪"`
- [ ] `cdp_service_test.go` mock `device.Manager` 验证 DTO 转换与错误路径
- [ ] `adapters/inbound/wails/app.go` 的 `App` 结构新增 `CDPService *CDPService` 字段
- [ ] `app.go` 的 `Startup` 在 `DeviceService` 初始化后构造 `a.CDPService = NewCDPService(a.devices, a.logger)`
- [ ] `app.go` 的 `registerDefaultMockDevices` 增加 `{ID: "cdp-1", Type: ports.DeviceTypeCDP, Driver: "mock", SampleRate: 1}`
- [ ] `app.go` 的 `registerRealDevices` 增加 CDP 真实配置示例（COM8/4800/001）
- [ ] `app.go` 新增 `registerCDPFromSettings(ctx)` 方法，从前端配置读取 CDP 参数
- [ ] `app.go` 的 `Startup` 根据 `cdpAutoConnect` 选择注册真实或 mock CDP 设备；失败仅记日志不阻塞启动
- [ ] `main.go` 的 `Services` 列表追加 `application.NewService(app.CDPService)`
- [ ] `go.mod` 新增 `go.bug.st/serial v1.14.0`
- [ ] `go mod tidy` 通过，indirect 依赖同步
- [ ] `go build ./...` 全部编译通过

## 前端：类型与服务

- [ ] `frontend/src/shared/types/cdp.ts` 定义 `CDPUnit`/`CDPSensorType`/`CDPMeasurement`/`CDPRange`/`CDPDeviceInfo` 接口
- [ ] 导出常量 `CDP_DEFAULT_PORT`/`CDP_DEFAULT_ADDRESS`/`CDP_DEFAULT_BAUD_RATE`/`CDP_BAUD_RATES`/`CDP_DEFAULT_DEVICE_ID`
- [ ] `frontend/src/services/cdpService.ts` 复用 `runtimeCall()` 模式
- [ ] 定义 `SVC_CDP = 'w497/desktop-wails/adapters/inbound/wails.CDPService'`
- [ ] 导出 7 个方法：`readMeasurement`/`zeroClear`/`cancelZero`/`setBaudRate`/`readRange`/`readSoftwareVersion`/`readSensorType`/`getDeviceInfo`
- [ ] 方法名与后端 `CDPService` 严格对齐（`CDPReadMeasurement` 等）
- [ ] `cdpService.test.ts` mock `runtimeCall` 验证方法名与参数序列化

## 前端：Store

- [ ] `frontend/src/stores/cdpStore.ts` 定义 `CDPStoreState`：
  - `measurement: CDPMeasurement | null`
  - `range: CDPRange | null`
  - `deviceInfo: CDPDeviceInfo | null`
  - `history: Array<{ time: number; valuePa: number }>`（最近 60 个采样点）
  - `loading: boolean`
  - `lastError: string`
- [ ] `refresh(id)` 使用 `Promise.allSettled` 并发拉取 measurement + range + deviceInfo
- [ ] `pollMeasurement(id)` 调用 `readMeasurement` 并将结果追加到 `history`，超出 60 个弹出最早一条
- [ ] `zeroClear(id)` / `cancelZero(id)` 调用 service 后调用 `pollMeasurement(id)` 刷新读数
- [ ] `setBaudRate(id, baud)` 调用 service
- [ ] `clearError()` 清空 `lastError`
- [ ] `reset()` 重置全部状态
- [ ] `cdpStore.test.ts` mock service 验证 refresh/pollMeasurement/zeroClear 流程

## 前端：UI 页面

- [ ] `frontend/src/features/cdp/CalibratorPage.tsx` 整体布局为 Row + Col 三行结构
- [ ] 设备信息卡片显示设备 ID/连接状态 Tag/软件版本/传感器类型（中文映射）/量程范围/精度
- [ ] 测量值卡片大字号显示（48px）当前压力值 + 单位，下方显示 Pa 等价值
- [ ] 操作按钮卡片含 `清零`/`取消清零`/`刷新`/`波特率切换` 按钮，loading 状态正确
- [ ] 历史曲线卡片使用 recharts `LineChart` 绘制最近 60 秒压力趋势
- [ ] 错误告警横幅 `Alert type=error`，3 秒后自动调用 `clearError()`
- [ ] `useEffect` 挂载时调用 `cdpStore.refresh(CDP_DEFAULT_DEVICE_ID)`，启动 1s 定时器；卸载时清理
- [ ] `清零`/`取消清零` 按钮二次确认（`Modal.confirm`）
- [ ] `CalibratorPage.test.tsx` 覆盖渲染空状态 / 渲染有 measurement / 点击清零 / 错误告警显示 4 类场景

## 前端：路由与导航

- [ ] `frontend/src/app/router.tsx` import `CalibratorPage`
- [ ] `router.tsx` 在 children 中增加 `{ path: 'calibrator', element: <CalibratorPage /> }`
- [ ] `frontend/src/app/AppShell.tsx` import `CompassOutlined` 图标
- [ ] `AppShell.tsx` 的 `navItems` 在"运动控制"后增加 `{ key: '/calibrator', icon: <CompassOutlined />, label: '压力校验仪' }`

## 前端：设备管理与设置页

- [ ] `frontend/src/features/devices/DevicesPage.tsx` 的 `typeLabel` 映射增加 `cdp_calibrator: '压力校验仪'`
- [ ] `frontend/src/stores/settingsStore.ts` 新增 4 个字段：`cdpPort`/`cdpAddress`/`cdpBaudRate`/`cdpAutoConnect`
- [ ] `DEFAULTS` 增加默认值 `COM8`/`001`/`4800`/`false`
- [ ] `partialize` 同步新增 4 个字段
- [ ] `version` 升至 3
- [ ] `frontend/src/features/settings/SettingsPage.tsx` 的 `SettingsFormValues` 接口增加 4 个字段
- [ ] `initialValues` 增加 4 个字段
- [ ] 新增 Card "压力校验仪（CDP）配置"：
  - 串口号：`Input` 文本输入（placeholder "COM8"）
  - 模块地址：`InputNumber` 1~127，formatter 补零为 3 位
  - 波特率：`Select` 5 个选项（4800/9600/19200/38400/115200）
  - 自动连接：`Switch`
- [ ] `settingsStore.test.ts` 验证新增 4 个字段持久化与 version 3 迁移

## 集成与端到端验证

- [ ] `App.Startup` 读取 `%APPDATA%/W497/settings.json` 中 CDP 配置；不存在使用默认值
- [ ] 根据 `cdpAutoConnect` 选择注册真实或 mock CDP 设备
- [ ] 真实设备注册失败仅记日志，回退注册 mock CDP 保持设备汇总完整
- [ ] `device.Manager` 中 CDP 设备 ID 为 `cdp-1`
- [ ] 启动应用访问 `/calibrator` 页面，空状态显示正确（mock 模式下 measurement=101325 Pa）
- [ ] 点击"刷新"按钮，measurement/range/deviceInfo 三个字段都拉取成功
- [ ] 点击"清零"按钮 → 二次确认 → 调用成功（mock 模式 no-op）
- [ ] 1s 定时器启动，历史曲线开始绘制
- [ ] 切换到 `/devices`，`cdp-1` 设备行显示"压力校验仪"类型
- [ ] 切换到 `/settings`，修改 CDP 配置后保存，重启应用配置生效
- [ ] 真实 CDP 设备接入测试：CDP 校验仪接至 COM8，measurement 实时变化
- [ ] 错误路径：拔掉串口线 → 设备状态变 error → 告警横幅显示 → 重连后恢复
- [ ] `go test ./...` 全部通过
- [ ] `npm run test` 全部通过
- [ ] `npm run typecheck` 通过
- [ ] `npm run build` 通过

## 用户规则符合性

- [x] 系统为 Windows 11（无需跨平台条件编译，`go.bug.st/serial` 跨平台原生支持）
- [x] 所有代码注释使用中文（与现有 motion/b140 包风格一致）
- [x] 架构设计考虑可扩展性：`cdp.Driver` + `device.Driver` 接口 + 工厂模式，未来新增同类串口设备只需新增子包
- [x] 应用了设计模式：工厂（`device.Factory` 分发）、适配器（`cdp.Driver` 适配 `device.Driver` 接口）、策略（mock vs real 驱动选择）
- [x] 使用类型注解：Go 强类型 + TypeScript interface；前后端 DTO 字段对齐
- [x] 考虑多线程并发：`cdp.Client` 使用 `sync.Mutex` 保护串口访问；`BaseDevice` 独立读循环 goroutine；`CDPService` 通过 `device.Manager` RWMutex 保护
- [x] 设备抽象层提供统一接口：`device.Driver` 接口 + `cdp.Driver`/`mock.Driver` 适配器
- [x] 每个设备实例独立 goroutine：`BaseDevice.readLoop` + `device.Manager.watch` 每设备一个监听 goroutine
