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
│   └── test/                #   测试任务/点位/采样领域模型
├── ports/                   # 出站端口接口 (IDevice/IEventBus/IRepo/IReportExporter/...)
├── application/             # 用例编排层
│   └── testtask/            #   自动测试任务编排、快照、PIDLoop、Runner
├── adapters/                # 适配器层
│   ├── inbound/             # 入站适配器（面向 UI）
│   │   ├── wails/           # Wails v3 桥接层（App 容器 + Services）
│   │   └── wsx/             # WebSocket Hub
│   └── outbound/            # 出站适配器（面向外部系统）
│       ├── device/          # 设备驱动 (BaseDevice + Mock + Factory + Manager)
│       │   └── mock/        # 设备模拟器
│       ├── persistence/     # SQLite 持久化
│       ├── eventbus/        # 进程内事件总线
│       └── report/          # Excel 报表导出
├── shared/                  # 横切基础设施 (AppError / Logger)
├── frontend/                # React 前端
│   └── src/
│       ├── app/             # 路由 / AppShell / ThemeProvider
│       ├── features/        # 按功能切分的 7 个页面
│       ├── shared/          # MetricCard / PlaceholderPage
│       ├── services/        # WebSocket 客户端 / 测试任务 API
│       ├── stores/          # Zustand: theme/metric/device/task store
│       └── test/            # 测试初始化
└── docs/                    # 项目根下的 docs/ 目录
    ├── requirements/SRS-v2.md
    ├── design/Architecture-v1.md / UI-Design-v1.md  / Coding-Standards-v1.md / Design-Principles-v1.md
    └── plans/2026-06-25-脚手架与设备抽象层.md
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
| ✅ 设备抽象层 (Base/Mock/Factory/Manager) | Mock 设备共享物理状态 |
| ✅ SQLite 持久化闭环 | task/point_result/sample_raw/event_log 仓储 |
| ✅ Wails v3 应用壳 (App/Services/WS Hub) | TestService 已接入测试编排 |
| ✅ 前端脚手架 (React+AntD+路由+主题+WS客户端) | Dashboard 已接入 Mock 测试启动/停止 |
| ✅ 业务用例 (测试编排 / PID 闭环) | application/testtask Runner + PIDLoop |
| ✅ 报表导出 | 基础 Excel 三 Sheet 导出 |
| ⬜ 设备真实驱动 (Serial/Modbus/TCP) | 下一计划 |
| ⬜ 前端完整 UI (PID调试/布点/运动控制/历史记录) | 下一计划 |
