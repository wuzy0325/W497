# 高级工业测试与控制中心系统 — 架构设计文档 v1

> 文档版本：v1.0
> 编制日期：2026-06-25
> 编制依据：[SRS-v2.md](../requirements/SRS-v2.md)、[UI-Design-v1.md](./UI-Design-v1.md)
> 状态：**待评审**
> 关联文档：[Coding-Standards-v1.md](./Coding-Standards-v1.md)、[Design-Principles-v1.md](./Design-Principles-v1.md)

---

## 0. 修订说明

| 版本 | 日期 | 主要变更 |
|------|------|----------|
| v1.0 | 2026-06-25 | 基于 SRS-v2 与 UI 方案的首版架构设计 |

---

## 1. 架构总览

### 1.1 架构目标
- **前后端分离**：UI 与业务/硬件完全解耦，可独立开发、独立测试、未来可平滑迁移到 B/S。
- **面向对象**：以接口为契约，以工厂构造对象，以多态屏蔽差异，以状态机管理生命周期。
- **可扩展**：新增设备型号/协议、新增测试模式、新增报表格式均不需要修改既有代码（OCP）。
- **可维护**：分层清晰、单一职责、所有依赖方向向内，便于长期演进。
- **健壮**：错误统一处理、超时/重连/限流默认开启、关键路径有降级方案。
- **可测试**：领域层与用例层不依赖任何 I/O，单元测试无需真实硬件。

### 1.2 架构风格
采用 **六边形架构（Hexagonal / Ports & Adapters）+ DDD 轻量分层**。

```
                      ┌───────────────────────────────────┐
                      │        Adapters (驱动方)          │
                      │  HTTP/WS Handler、Wails Binding   │
                      └──────────────┬────────────────────┘
                                     │ 调用入站端口
                                     ▼
        ┌────────────────────────────────────────────────────┐
        │             Application (用例编排层)                │
        │   TestOrchestrator / PIDController / ReportService │
        └──────────────┬─────────────────────────┬───────────┘
                       │ 实现 (in)               │ 依赖 (out)
                       ▼                         ▼
        ┌──────────────────────┐   ┌──────────────────────────┐
        │   Domain (领域核心)  │   │   Ports (出站接口)        │
        │  Aggregate / VO /    │   │  IDevice / IRepository / │
        │  Domain Service /    │   │  IEventBus / IClock /    │
        │  Pure Calculation    │   │  ILogger                 │
        └──────────────────────┘   └─────────────┬────────────┘
                                                 │
                                                 ▼
                      ┌───────────────────────────────────┐
                      │        Adapters (被驱动方)        │
                      │  设备驱动 / SQLite / Excel / 文件 │
                      └───────────────────────────────────┘
```

### 1.3 依赖方向硬约束（零容忍）

| 层 | 禁止 |
|---|---|
| `domain/` | 禁止 import 任何 I/O 库、设备 SDK、HTTP、数据库、日志库 |
| `ports/` | 仅定义 interface，禁止任何实现 |
| `application/` | 禁止直接 import `adapters/`，必须通过 `ports/` 间接调用 |
| `adapters/http/` | 禁止包含领域逻辑，仅做参数转换 + 调用 application |
| `adapters/device/` | 禁止包含领域逻辑，仅做协议翻译 |
| 前端 `frontend/` | 禁止直接调用底层设备，必须通过 Wails Bind / WebSocket |

---

## 2. 顶层目录结构

```
W497/
├── apps/desktop-wails/
│   ├── frontend/                # 前端独立项目
│   │   └── src/                 # 详见前端章节
│   ├── backend/                 # Wails 桥接层（仅做参数转换）
│   │   ├── app.go              # Wails App 入口
│   │   ├── bindings/           # Wails Bind 方法集合
│   │   └── websocket/          # WS Hub
│   │
│   ├── core/                    # 领域层（domain）
│   │   ├── physics/             # ρ、v_calc、伯努利等纯函数
│   │   ├── pid/                 # PID 算法
│   │   ├── test/                # 测试任务聚合根、点位实体、值对象
│   │   └── orchestrator/        # 测试编排状态机
│   │
│   ├── ports/                   # 出站端口接口（interface only）
│   │   ├── device.go           # IDevice / IDeviceFactory
│   │   ├── repository.go       # ITaskRepo / IConfigRepo
│   │   ├── eventbus.go         # IEventBus
│   │   ├── clock.go            # IClock
│   │   └── report.go           # IReportExporter
│   │
│   ├── usecase/                 # 应用层（用例编排）
│   │   ├── test_usecase.go     # 测试任务 CRUD + 启动/暂停/停止
│   │   ├── pid_usecase.go
│   │   ├── device_usecase.go
│   │   └── report_usecase.go
│   │
│   ├── adapters/                # 被驱动方适配器
│   │   ├── device/              # 各设备实现 IDevice
│   │   │   ├── factory.go      # 设备工厂
│   │   │   ├── env_sensor.go
│   │   │   ├── pressure_sensor.go
│   │   │   ├── inverter.go
│   │   │   ├── motion.go
│   │   │   ├── dut/             # DUT 多协议子目录
│   │   │   │   ├── serial.go
│   │   │   │   ├── modbus.go
│   │   │   │   └── tcp.go
│   │   │   └── mock/            # 设备模拟器
│   │   ├── persistence/         # SQLite 实现 IRepository
│   │   ├── report/              # excelize 实现 IReportExporter
│   │   └── eventbus/            # 进程内事件总线实现
│   │
│   └── shared/                  # 项目内共享工具
│       ├── errors/              # 统一错误类型
│       ├── logger/              # zap 封装
│       └── config/              # 配置加载
│
└── docs/                        # 文档
    ├── requirements/
    └── design/
```

---

## 3. 后端架构详细设计

### 3.1 领域层（core/）

#### 3.1.1 设计原则
- **纯函数优先**：物理计算、PID 等 100% 纯函数，输入输出明确，无副作用。
- **聚合根管理一致性**：`TestTask` 聚合包含 `Point[]` 实体与 `TestStatus` 状态。
- **值对象（VO）**：`Velocity`、`Pressure`、`Temperature`、`Angle` 等用强类型封装，避免数值串用。

#### 3.1.2 关键类型
```go
// core/physics/airdensity.go
// 计算湿空气密度（CIPM 简化版），纯函数
func AirDensity(p Pressure, t Temperature, rh Humidity) Density

// core/physics/bernoulli.go
// 由差压计算流速，纯函数
func VelocityFromDeltaP(dp Pressure, rho Density) Velocity

// core/pid/controller.go
// PID 控制器，状态封装在结构体内，方法即接口
type PIDController struct { ... }
func (c *PIDController) Compute(setpoint, feedback float64, dt time.Duration) float64
func (c *PIDController) Tune(kp, ki, kd float64)
func (c *PIDController) Reset()

// core/test/task.go
// 测试任务聚合根
type TestTask struct { ... }
func (t *TestTask) Start() error
func (t *TestTask) AdvanceToNextPoint() error
func (t *TestTask) MarkPointResult(idx int, r PointResult) error

// core/orchestrator/fsm.go
// 测试编排状态机：Idle → Moving → WaitStable → Sampling → Idle
```

### 3.2 端口层（ports/）

只定义接口，零实现。所有跨边界调用都走端口。

```go
// ports/device.go
type IDevice interface {
    ID() string
    Type() DeviceType
    Open(ctx context.Context) error
    Close() error
    Read(ctx context.Context) (Reading, error)   // 读最新一帧
    Write(ctx context.Context, cmd Command) error
    Status() DeviceStatus                          // Online/Offline/Error
    Subscribe() <-chan Reading                     // 推送通道
}

type IDeviceFactory interface {
    Create(cfg DeviceConfig) (IDevice, error)
}

// ports/repository.go
type ITaskRepository interface {
    Save(ctx context.Context, t *core.TestTask) error
    FindByID(ctx context.Context, id string) (*core.TestTask, error)
    List(ctx context.Context, filter TaskFilter) ([]*core.TestTask, error)
    Delete(ctx context.Context, id string) error
}

// ports/eventbus.go
type IEventBus interface {
    Publish(topic string, payload any)
    Subscribe(topic string) <-chan any
}
```

### 3.3 应用层（usecase/）

- 每个用例对应一个 UseCase 结构，依赖通过构造函数注入（DI）。
- 不持有任何业务状态，状态在领域聚合或缓存仓储中。
- 负责事务边界、参数校验、调用领域服务、发布领域事件。

```go
type TestUseCase struct {
    repo     ports.ITaskRepository
    devices  map[string]ports.IDevice
    bus      ports.IEventBus
    logger   ports.ILogger
    clock    ports.IClock
}

func NewTestUseCase(deps Deps) *TestUseCase { ... }
func (u *TestUseCase) StartTask(ctx context.Context, cmd StartTaskCmd) error { ... }
```

### 3.4 适配器层（adapters/）

#### 3.4.1 设备抽象层（重点）
依据用户规则 8、9：设备多样性 + 每设备独立线程。

```
DeviceManager
    ├── env_sensor   goroutine (Reader Loop @ 2Hz)
    ├── pressure     goroutine (Reader Loop @ 10–20Hz)
    ├── inverter     goroutine (Reader+Writer)
    ├── motion       goroutine (Reader+Writer)
    └── dut          goroutine (Reader Loop)
        └─ protocol  Adapter (Serial / Modbus / TCP)
```

每个设备：
- 由 `DeviceFactory` 根据 `DeviceConfig.Type` 创建对应实现。
- 内部 FSM：`Disconnected → Connecting → Online → Error → Reconnecting`。
- 重连策略：指数退避（200ms → 2s → 10s，封顶 30s），最多重试 N 次。
- 读循环遇到错误：记录、置状态 Error、发布 `device.offline` 事件、触发重连。
- 所有 I/O 操作必须传 `context.Context` 用于取消与超时。

#### 3.4.2 持久化（SQLite）
- 使用 `modernc.org/sqlite`（纯 Go，零 CGO）。
- 启动时执行迁移脚本（embed FS）。
- Repository 实现 ports 接口，DTO 与领域对象互转。
- 写操作默认事务包装。

#### 3.4.3 报表（excelize）
- `IReportExporter` 接口，多实现可扩展（Excel/PDF/HTML）。
- 模板与数据分离，模板信息可由 `/settings` 配置（LOGO/抬头）。

### 3.5 跨切面

| 关注点 | 实现 |
|---|---|
| 日志 | `zap` 封装为 `ports.ILogger`，按模块加 tag |
| 错误 | 统一 `*shared.AppError`（含 code/message/cause/level） |
| 配置 | YAML + 数据库 config 表，启动加载，热更新通过 EventBus 通知 |
| 上下文 | 全链路传 `context.Context`，超时统一 5s（可配置） |
| 指标 | 内置 metrics（采样频率、丢帧数、PID 误差均值），暴露给 UI |
| 并发安全 | 仅在 application/adapter 层使用 mutex；domain 层用不可变值对象 |

---

## 4. 前后端通信架构

### 4.1 双通道职责划分

| 通道 | 方向 | 用途 | 频率 |
|---|---|---|---|
| **Wails Bind** | 前→后 (RPC) | 命令式操作：启动/停止/查询/CRUD | 用户触发 |
| **WebSocket** | 后→前 (Push) | 流式实时数据、设备状态、事件通知 | 5–10 Hz |
| **Wails Events** (兜底) | 双向 | 仅用于 Wails 原生窗口事件（最小化/关闭等） | - |

### 4.2 Wails Bind 接口设计

按业务功能分组，每个 Binding 对应一个 UseCase：

```go
// backend/bindings/test_binding.go
type TestBinding struct {
    uc *usecase.TestUseCase
}

// StartTask 启动测试任务（前端调用：window.go.bindings.TestBinding.StartTask(...)）
func (b *TestBinding) StartTask(cmd StartTaskDTO) (*TaskDTO, error)
func (b *TestBinding) PauseTask(id string) error
func (b *TestBinding) ResumeTask(id string) error
func (b *TestBinding) StopTask(id string) error
func (b *TestBinding) EmergencyStop() error
```

### 4.3 WebSocket 消息格式

统一信封：

```json
{
  "type": "metric.update | device.status | task.progress | event.log",
  "ts": "2026-06-25T08:30:00.000Z",
  "data": { ... },
  "seq": 12345
}
```

主要 topic：
| topic | data 内容 |
|---|---|
| `metric.update` | `{ p, t, rh, dp, vCalc, vDut, angle, density }` |
| `device.status` | `{ deviceId, status, lastSeen, errorCount }` |
| `task.progress` | `{ taskId, currentIdx, total, phase, etaSeconds }` |
| `pid.debug` | `{ error, output, p, i, d }` |
| `event.log` | `{ level, source, message, detail }` |

### 4.4 前端架构

```
frontend/src/
├── app/                # 应用外壳、路由、主题、Wails 初始化
├── shared/             # 通用组件（MetricCard、StatusLight）
├── features/           # 按业务切分
│   ├── dashboard/
│   ├── devices/
│   ├── points/
│   ├── motion/
│   ├── history/
│   ├── events/
│   └── settings/
├── stores/             # Zustand（按域切分）
│   ├── deviceStore.ts
│   ├── testStore.ts
│   └── themeStore.ts
├── services/
│   ├── wails.ts        # 封装 Wails Bind 调用
│   ├── ws.ts           # WebSocket 客户端（重连/心跳）
│   └── api/            # 各业务 API 封装
└── types/              # 与 Go DTO 一一对应的 TypeScript 类型
```

#### 关键约束
- **stores 单一职责**：每个 store 只管自己的域，跨域通过事件订阅。
- **组件零业务逻辑**：组件只渲染 + 调 services；业务逻辑放 hooks/usecase。
- **类型同源**：Go DTO 通过 `wails generate` 自动生成 TS 类型，禁止手写漂移。

---

## 5. 关键状态机

### 5.1 测试编排状态机
```
                  start()
   ┌─── Idle ───────────────────┐
   │                            ▼
   │                          Moving
   │                            │ arrived
   │                            ▼
   │                       WaitStable
   │           stable │           │ timeout
   │           ▼      │           ▼
   │      Sampling   ─┘   MarkSkip→ NextPoint
   │           │
   │           ▼ done
   │      NextPoint ─── hasNext? ─── yes ─→ Moving
   │           │                  no
   │           ▼
   └──── Completed
```

状态切换由 `Orchestrator` 单一 goroutine 驱动，避免并发问题。
异常事件（设备掉线/急停）通过 `cancelCtx` 强制中断当前状态。

### 5.2 设备生命周期状态机
```
Disconnected → Connecting → Online ⇄ Error → Reconnecting → (Online|Disconnected)
```

---

## 6. 并发模型

| 组件 | goroutine 数 | 通信方式 |
|---|---|---|
| 每个设备读循环 | 1 | channel 推送 Reading 给 EventBus |
| 设备写队列 | 1 per device | channel 接收 Command |
| PID 控制器 | 1 | 订阅 metric.update，写 inverter command |
| 测试编排器 | 1 | 订阅 metric.update，通过 ports 调设备 |
| WebSocket Hub | 1 + N(clients) | EventBus 订阅 → 广播 |
| HTTP/Wails Server | M (per request) | 调 UseCase |

并发安全规则见 [Coding-Standards-v1.md §5](./Coding-Standards-v1.md#5-并发与并行)。

---

## 7. 错误处理与健壮性

### 7.1 错误分级
| 级别 | 含义 | 示例 | 处理 |
|---|---|---|---|
| Fatal | 不可恢复 | 数据库初始化失败 | 启动中止 |
| Critical | 影响主流程 | 急停触发 | 暂停所有控制 |
| Error | 单个操作失败 | 设备读取超时 | 重试 + 告警 |
| Warn | 偏差但可继续 | 稳态超时跳过 | 标记 + 记录 |
| Info | 普通信息 | 任务完成 | 仅记录 |

### 7.2 健壮性保障
- **超时**：所有 I/O 强制传 ctx，默认 5s。
- **限流**：WebSocket 推送 ≤10Hz；PID 输出限幅 + 变化率限幅。
- **重连**：所有设备掉线自动指数退避重连。
- **幂等**：StartTask、StopTask、EmergencyStop 设计为幂等。
- **降级**：设备掉线 → 自动暂停 → 平稳减速 → 等待恢复或用户中止。
- **回退**：任何写操作失败需提供 rollback（事务/补偿动作）。

---

## 8. 安全性与配置

- **配置文件**：YAML（如 `config/app.yaml`）+ DB `config` 表，环境变量覆盖优先。
- **敏感配置**：默认不写日志；DB 路径、端口等可在 `/settings` UI 修改。
- **本地资源访问**：Wails 限制为本机进程，无跨域；WebSocket 仅监听 127.0.0.1。
- **数据完整性**：原始采样落库前不丢失，关键事件 fsync。

---

## 9. 可扩展性预案

| 扩展点 | 实现方式 |
|---|---|
| 新增设备型号 | 实现 `IDevice` + 在工厂注册即可，无须改业务 |
| 新增协议（如 EtherCAT） | 在 `adapters/device/dut/` 新增文件 |
| 多变频器 / 多轴 | DeviceManager 已支持多实例 + DTO 携带 deviceId |
| 新增测试模式 | 新增 Orchestrator 实现 + 注册到 UseCase |
| 新增报告格式 | 实现 `IReportExporter` 接口 |
| 切换为 B/S | adapters/http 替换 wails bindings，无须改 domain/usecase |

---

## 10. 测试策略

| 层 | 测试类型 | 工具 | 要求 |
|---|---|---|---|
| `core/` | 单元测试 | testify | 100% 行覆盖，纯函数 |
| `usecase/` | 单元测试 + mock | testify + gomock | 关键分支全覆盖 |
| `adapters/device/mock/` | 模拟器 | 自研 | 提供物理仿真：变频→风速、扰动注入 |
| `adapters/persistence/` | 集成测试 | sqlite 内存模式 | DDL + CRUD |
| 前端组件 | 单元测试 | Vitest + RTL | 关键组件 ≥80% |
| E2E | 端到端 | Playwright | 自动测试主流程 + 异常注入 |

---

## 11. 部署与版本

- **打包**：`wails build` 产出单 exe，按 `docs/runbooks/release-versioning.zh-CN.md` 维护版本。
- **数据目录**：默认 `%APPDATA%/W497/`，数据库 `data.db`、日志 `logs/`、配置 `config/`。
- **日志保留**：滚动日志，按天分文件，保留 30 天。

---

## 12. 待评审点

1. 是否需要在 ports 层再抽象一层 `IWatchdog`（看门狗），用于检测 goroutine 卡死？
2. EventBus 是用进程内 channel-based 还是接入轻量消息库（如 nats embedded）？当前推荐前者。
3. 是否需要在领域层引入 `Outbox 模式` 保证事件与数据一致？v2 数据规模可暂不需要。
4. 前端是否需要 SSE 作为 WebSocket 的降级方案？

---

**文档结束**
请评审本文档，确认无误后进入【前端脚手架搭建】或【设备抽象层先行编码】阶段。
