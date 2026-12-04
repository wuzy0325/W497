# W497 工业测试与控制中心

面向**风速/皮托管校准类**应用的工业测试与控制中心系统。

## 技术栈

| 层 | 选型 |
|---|---|
| 桌面壳 | **Wails v3** (alpha) |
| 后端语言 | **Go 1.21+** |
| 前端语言/框架 | **TypeScript + React 18 + Vite** |
| UI 组件库 | **Ant Design 5** |
| 状态管理 | **Zustand** |
| 数据库 | **SQLite** (`modernc.org/sqlite`，纯 Go 零 CGO) |
| 实时推送 | **WebSocket** (`gorilla/websocket`) |
| 日志 | **zap** |
| 测试 | Go `testify` / Vitest + React Testing Library |

## 目录结构

```
apps/desktop-wails/
├── main.go                  # Wails v3 入口
├── core/                    # 领域核心层
│   ├── units/               #   强类型值对象 (Velocity/Pressure/...)
│   ├── physics/             #   物理计算 (AirDensity / 伯努利)
│   ├── pid/                 #   位置式 PID 控制器
│   └── test/                #   测试任务领域模型 (Task/Point/Sample/Statistics)
├── ports/                   # 出站端口接口 (IDevice/IEventBus/IRepo/IReportExporter/...)
├── application/             # 用例编排层 (测试任务调度/PID闭环/Snapshot)
│   └── testtask/            #   测试任务用例 (Runner/UseCase/PIDLoop/Snapshot/DTO)
├── adapters/                # 适配器层
│   ├── inbound/             # 入站适配器（面向 UI）
│   │   ├── wails/           # Wails v3 桥接层（App 容器 + DeviceService / TestService / ReportService）
│   │   └── wsx/             # WebSocket Hub
│   └── outbound/            # 出站适配器（面向外部系统）
│       ├── device/          # 设备驱动 (BaseDevice + Mock + Factory + Manager)
│       │   └── mock/        # 设备模拟器
│       ├── persistence/     # SQLite 持久化（Task/PointResult/Sample/EventLog 四套仓储）
│       ├── report/          # 报表导出（基于 excelize/v2 的 Excel 三张 Sheet）
│       └── eventbus/        # 进程内事件总线
├── shared/                  # 横切基础设施 (AppError / Logger)
├── frontend/                # React 前端
│   └── src/
│       ├── app/             # 路由 / AppShell / ThemeProvider
│       ├── features/        # 按功能切分的 7 个页面（含历史记录 / PID 曲线 / 事件流过滤）
│       ├── shared/          # MetricCard / PlaceholderPage
│       ├── services/        # WebSocket 客户端 + Wails 业务服务封装（test / report）
│       ├── stores/          # Zustand: theme/metric/device/task store
│       └── test/            # 测试初始化
└── docs/                    # 项目根下的 docs/ 目录
    ├── requirements/SRS-v2.md
    ├── design/Architecture-v1.md / UI-Design-v1.md  / Coding-Standards-v1.md / Design-Principles-v1.md
    └── plans/2026-06-25-脚手架与设备抽象层.md
                  2026-06-25-业务用例与测试编排闭环.md
```

## 环境要求

- **Go** 1.21+ （推荐 1.23+）
- **Node.js** 18+ （推荐 20+）
- **pnpm** 或 npm
- **Wails v3** CLI（可选，容器构建时使用）

## 快速开始

### 1. 安装 Wails v3 CLI（可选）
```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
```

### 2. 构建前端
```powershell
cd apps/desktop-wails/frontend
npm install
npm run build
```

### 3. 运行（开发模式）
```powershell
cd apps/desktop-wails
wails3 dev
```

> **Windows 11 踩坑提示：webview 报 `HTTP ERROR 502`**
>
> Wails v3 dev 模式下，WebView2 加载 `wails.localhost` 时，`ExternalAssetHandler` 会用 **IPv4** `127.0.0.1:9245` 反向代理到 Vite dev server。若 Vite 默认绑定 `localhost`，Windows 11 会把 `localhost` 解析到 **IPv6** `[::1]`，二者协议族不一致 → 代理 dial 失败 → 浏览器渲染层显示 502。
>
> 现象日志：
> ```
> [ExternalAssetHandler] Proxy error error=dial tcp4 127.0.0.1:9245: connectex: No connection could be made...
> TCP  [::1]:9245  LISTENING   ← Vite 只监听 IPv6
> ```
>
> 解决方案（已在 [vite.config.ts](apps/desktop-wails/frontend/vite.config.ts) 中固化）：
> ```ts
> server: {
>   host: '127.0.0.1',   // 显式绑定 IPv4，与 Wails 代理对齐
>   strictPort: true
> }
> ```
>
> 排查命令：
> ```powershell
> netstat -ano | findstr ":9245"   # 期望看到 127.0.0.1:9245 而非 [::1]:9245
> ```

### 4. 构建可执行文件
```powershell
cd apps/desktop-wails
wails3 build
```

## 测试

### 后端测试
```powershell
cd apps/desktop-wails
go test ./...
```

### 前端测试
```powershell
cd apps/desktop-wails/frontend
npm run test
```

## 完整测试套（commit 门禁）
```powershell
cd apps/desktop-wails
go vet ./...
go test ./...
cd frontend
npm run typecheck
npm run test
npm run build
```

## 当前完成状态

| 里程碑 | 状态 |
|---|---|
| ✅ 需求规格 | SRS-v2.md |
| ✅ UI 设计方案 | UI-Design-v1.md |
| ✅ 架构设计 | Architecture-v1.md |
| ✅ 编码规范 | Coding-Standards-v1.md |
| ✅ 设计规范 | Design-Principles-v1.md |
| ✅ 领域核心 (units/physics/pid) | 39 个测试通过 |
| ✅ 端口层接口 | 5 个接口定义 |
| ✅ 共享基础设施 (AppError/Logger/EventBus) | 10 个测试通过 |
| ✅ 设备抽象层 (Base/Mock/Factory/Manager) | 7 个测试通过 |
| ✅ SQLite 持久化骨架 | 6 个测试通过 |
| ✅ 业务用例 (测试任务调度 / PID 闭环 / Snapshot) | 10 个测试通过 |
| ✅ Wails v3 应用壳 (App/Services/WS Hub) | 编译通过 |
| ✅ 前端脚手架 (React+AntD+路由+主题+WS客户端) | typecheck + build + 10 测试通过 |
| ✅ 报表导出 (excelize/v2 三张 Sheet + ReportService) | 任务概要 / 点位明细 / 原始采样 |
| ✅ 前端历史记录页 (列表 / 详情抽屉 / 导出按钮) | 25 个测试通过 |
| ✅ 前端 PID 实时曲线（MotionPage 双 Y 轴折线） | recharts 渲染 vTarget/vCalc/freq/err |
| ✅ 前端事件日志过滤（级别筛选 + 清空） | EventsPage |
| ✅ 前端设备管理刷新（DeviceService.List 主动拉取） | DevicesPage |
| ⬜ 设备真实驱动 (Serial/Modbus/TCP) | 暂缓 |
| ⬜ 系统配置页 (PID 默认参数 / 稳态判据持久化) | 下一计划 |
| ⬜ EventLog 历史查询 Wails 服务 | 下一计划 |
