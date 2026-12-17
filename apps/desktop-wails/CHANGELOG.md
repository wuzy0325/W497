# Changelog

## [0.2.4] - 2026-12-17

### Changed
- 运动控制页头部的「连接 / 断开」两个按钮合并为单个切换按钮：未连接显示「连接」，已连接显示「断开」。
- 未连接状态下禁用「停止」「急停」按钮，Escape 急停快捷键与停止/急停处理器在未连接或无选中时不再响应，避免触发 `B140_NOT_CONNECTED` 报错。

### Verification
- `go vet ./...`
- `go test ./... -count=1`
- `npm run typecheck`
- `npm run test`
- `npm run build`
- `wails3 task package`

### Known Issues
- 0.2.0 保存过的旧配置中轴名可能为空，覆盖安装后需在配置弹窗中重新保存一次，或先退出应用后手动补齐 `name: X/Y/Z/U`。

## [0.2.3] - 2026-12-17

### Fixed
- 修复运动控制器运行中 TCP 掉线时未标记 `Connected=false` 的问题：`B140Controller.statusError` 现会更新连接状态、清空方向签名与运动标志、关闭底层连接并保留 `LastError`。
- `MotionManager.StatusAll` 的错误快照合并不再依赖返回状态 ID 非空，即使控制器返回零值状态也会同步 `Connected=false`。
- 压力扫描阀启动配置保存前增加设备 ID、IP、端口、采样周期、压力单位校验。
- 系统设置保存提示补充「重启应用后生效」。

### Changed
- 拆分 `p1604/client.go` 传输辅助函数到 `client_transport.go`，拆分 `Scanner.Discover` 与压力扫描阀连接配置 Hook 的过长函数。
- 抽取 JSON 配置通用读写、前端磁盘同步分组描述与运行时 `replaceDevice` 公共逻辑，消除重复代码；删除未使用的 `P1604FilePath` 与 `P1604Service.logger` 字段。
- 包装压力扫描阀零点校准、单位切换、模拟快照读取与设备注册错误；空 catch 补日志；压力扫描阀布局样式移入 CSS/antd 布局；更新 `UI-Design-v1.md` 压力扫描阀页面/`p1604Store`/第 7 个设置分类说明。

### Verification
- `go vet ./...`
- `go test ./... -count=1`
- `npm run typecheck`
- `npm run test`（14 个测试文件、115 个测试通过）
- `npm run build`
- `wails3 task package`

### Known Issues
- 0.2.0 保存过的旧配置中轴名可能为空，覆盖安装后需在配置弹窗中重新保存一次，或先退出应用后手动补齐 `name: X/Y/Z/U`。

## [0.2.2] - 2026-12-17

### Fixed
- 修复运动控制器断开后界面仍显示「已连接」并持续出现 `B140_NOT_CONNECTED 控制器未连接` 错误的问题：
  - `MotionManager.StatusAll` 在控制器 `Status` 返回错误时保留上次轴数据快照，但连接/急停状态改为以控制器返回快照为准，不再沿用旧的 `Connected=true`。
  - `B140Controller.Status` 在未连接时返回 `Connected=false` 的正常快照且不返回错误；`Disconnect` 成功时清空旧的 `LastError`。
- 新增 B140 断开状态快照与 MotionManager 错误分支连接状态同步的回归测试。

### Verification
- `go vet ./...`
- `go test ./...`
- `powershell -ExecutionPolicy Bypass -File scripts/validate-import-direction.ps1`
- `powershell -ExecutionPolicy Bypass -File scripts/check-wails-bindings.ps1 -Quiet`
- `npm run typecheck`
- `npm run build`
- `npm run test`（14 个测试文件、115 个测试通过）
- `wails3 task package`

### Known Issues
- 0.2.0 保存过的旧配置中轴名可能为空，覆盖安装后需在配置弹窗中重新保存一次，或先退出应用后手动补齐 `name: X/Y/Z/U`。

## [0.2.1] - 2026-12-17

### Fixed
- 修复运动控制器配置弹窗保存时丢失轴名 `axes[].name` 的问题：此前保存后配置中的轴名变为空，轴卡片不显示 X/Y/Z/U，连接时报 `b140: 未知的运动轴 ""（预期 X/Y/Z/U）`。
- 为配置弹窗新建和编辑保存流程新增轴名保持 `X/Y/Z/U` 的回归测试。

### Verification
- `go vet ./...`
- `go test ./...`
- `powershell -ExecutionPolicy Bypass -File scripts/validate-import-direction.ps1`
- `powershell -ExecutionPolicy Bypass -File scripts/check-wails-bindings.ps1 -Quiet`
- `npm run typecheck`
- `npm run build`
- `npm run test`（14 个测试文件、115 个测试通过）
- `wails3 task package`

### Known Issues
- 0.2.0 保存过的旧配置中轴名可能为空，覆盖安装后需在配置弹窗中重新保存一次，或先退出应用后手动补齐 `name: X/Y/Z/U`。

## [0.2.0] - 2026-12-17

### Added
- 新增 DAQ-P-1604 压力扫描阀设备支持：TCP 数据流采集 18 通道（CH1~CH16 压力 + CH17 大气压力 + CH18 大气温度）。
- 新增压力扫描阀独立页面 `/pressure-scanner`：连接设置、UDP 广播发现（psi9000）、18 通道实时显示、压力单位切换与零点校准（h 命令）。
- 新增压力扫描阀配置持久化（`p1604-settings.json`）、运行时真实/mock 连接切换与 mock 驱动 18 通道模拟读数。
- 新增 `P1604Service` Wails 服务及前端绑定：快照读取、零点校准、单位切换、局域网设备发现。

### Fixed
- 压力扫描阀连接支持握手/命令/关闭阶段 watchdog 硬兜底，避免 Windows 下 SetDeadline 失效导致挂死。
- 修复帧长度异常处理、UDP 发现网卡枚举可能阻塞、非法压力单位被静默接受、mock 单位切换不换算数值、设备信息卡片数据来源标签错误等问题。
- 拆分系统设置页与压力扫描阀连接配置组件，抽取共享表单字段与设备配置构造逻辑。

### Internal
- 新增 `p1604` 驱动包及协议/帧解析/驱动生命周期/服务 mock 单元测试。
- 新增 `p1604Store` 与压力扫描阀组件前端测试。
- 新增版本文件、发布说明与 `.gitignore` 归档忽略规则。

### Verification
- `go vet ./...`
- `go test ./...`
- `npm run typecheck`
- `npm run test`（14 个测试文件、115 个测试通过）
- `npm run build`
- `wails3 task package`

### Known Issues
- 尚未连接真实 DAQ-P-1604 硬件进行现场联调验证。
- 未实现按通道启用/热更新，以及 `h<pppp>` 掩码置零与 `w08` 持久化（与 WISPA Go 参考实现对齐）。
