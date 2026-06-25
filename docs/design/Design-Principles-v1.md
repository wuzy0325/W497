# 高级工业测试与控制中心系统 — 设计规范 v1

> 文档版本：v1.0
> 编制日期：2026-06-25
> 关联文档：[Architecture-v1.md](./Architecture-v1.md)、[Coding-Standards-v1.md](./Coding-Standards-v1.md)、[UI-Design-v1.md](./UI-Design-v1.md)
> 状态：**待评审**

---

## 0. 文档定位

本规范定义**软件设计层面的方法论与模式**，回答"如何把架构落实到对象/接口/交互"。
它高于编码规范（约束写法）、低于架构文档（约束分层），位于"思想 → 模式 → 代码"的中段。

---

## 1. 核心设计哲学

### 1.1 价值观
| 序号 | 哲学 | 含义 |
|---|---|---|
| 1 | **面向接口编程** | 模块之间通过接口通信，不通过具体实现 |
| 2 | **不可变优先** | 值对象不可变，状态变化由聚合根集中管理 |
| 3 | **显式优于隐式** | 依赖通过构造函数注入，禁止隐藏全局 |
| 4 | **组合优于继承** | Go 与 React 都通过组合扩展能力 |
| 5 | **小核心 + 大插件** | 领域核心稳定，行为通过插件/接口扩展 |
| 6 | **快速失败** | 输入边界校验，错误立即返回 |
| 7 | **可观测优先** | 所有状态变迁都可观测、可追溯 |
| 8 | **稳态思维** | 系统在异常/重启后能自动收敛到稳态 |

### 1.2 SOLID 在本项目的落地

| 原则 | 本项目应用 |
|---|---|
| **S 单一职责** | 一个 UseCase 一个动作；一个组件一个职责 |
| **O 开闭原则** | 新增设备型号实现 IDevice 即可，不改既有代码 |
| **L 里氏替换** | 任何 IDevice 实现可互换；MockDevice 与真实驱动行为一致 |
| **I 接口隔离** | `IDeviceRead` / `IDeviceWrite` 拆分，只读组件不需要写权限 |
| **D 依赖倒置** | 高层（usecase）依赖端口（ports），不依赖具体驱动 |

---

## 2. 分层与边界

### 2.1 强制依赖方向
```
adapters ────► ports ◄──── usecase ────► core
   (外向内)      (接口)     (用例编排)    (领域核心)
```

✅ **允许**：外层依赖内层，内层定义接口由外层实现。
❌ **禁止**：内层依赖外层；core 不得 import ports 之外的任何包。

### 2.2 跨层规则速查

| 来源 | 目标 | 是否允许 |
|---|---|---|
| `adapters/http` | `usecase` | ✅ |
| `usecase` | `ports` | ✅ |
| `usecase` | `core` | ✅ |
| `core` | `ports` | ❌（core 必须纯净） |
| `core` | `adapters` | ❌ |
| `adapters/device` | `core` | ✅（仅引用值对象、领域常量） |
| `adapters/A` | `adapters/B` | ❌（不同 adapter 之间隔离） |

---

## 3. 关键设计模式选用

### 3.1 创建型

| 模式 | 应用场景 |
|---|---|
| **简单工厂 / 工厂方法** | `DeviceFactory.Create(cfg)` 根据 type 创建对应设备实例 |
| **构造器模式** | `TestTaskBuilder` 流式构建复杂任务对象 |
| **单例（受控）** | `Logger`、`Config` 全局唯一，通过 DI 容器持有 |
| **对象池** | 高频 Reading 对象使用 `sync.Pool` 减少 GC |

### 3.2 结构型

| 模式 | 应用场景 |
|---|---|
| **适配器** | `adapters/device/dut/serial.go` 把串口协议适配为 IDevice |
| **门面** | `usecase` 对前端隐藏 core+ports 内部细节 |
| **装饰器** | `LoggingDevice`、`MetricsDevice` 包装 IDevice 增加横切逻辑 |
| **代理** | DeviceManager 代理设备访问，统一加超时、限流、断路 |

### 3.3 行为型

| 模式 | 应用场景 |
|---|---|
| **状态机** | 测试编排器 / 设备生命周期 / 任务状态 |
| **策略** | DUT 协议选择（Serial/Modbus/TCP）、合格判定策略（绝对/相对） |
| **观察者** | `EventBus.Subscribe`，订阅设备状态、metric.update |
| **责任链** | 错误处理链：log → wrap → notify → upstream |
| **模板方法** | Orchestrator 流程骨架不变，子步骤可重写 |
| **命令** | `Command` 对象封装设备写操作，便于排队、撤销、重放 |

### 3.4 反模式禁用

| 反模式 | 原因 |
|---|---|
| ❌ 上帝对象（God Object） | 单类超 300 行强制重构 |
| ❌ 贫血模型 | 领域对象必须包含行为，不能仅作数据袋 |
| ❌ 服务定位器 | 全部用构造函数注入 |
| ❌ 静态可变全局 | 禁用，配置通过端口获取 |
| ❌ 强制隐式类型转换 | Go 不允许；TS 禁用 `as any` |

---

## 4. 面向对象设计要点

### 4.1 接口设计
- ✅ **接口小而专**：≤5 个方法；超过即应拆分（ISP）。
- ✅ **方法语义明确**：`Open/Close/Read/Write/Status/Subscribe`，避免 `Do()` 这类无意义方法。
- ✅ **返回错误**：所有可能失败的方法必须返回 error。
- ✅ **接收 context**：所有 I/O 方法第一参数为 `ctx context.Context`。
- ❌ 禁止"什么都装"的胖接口（如 `IService { ... 30个方法 }`）。

### 4.2 类（结构体）设计
- ✅ **不可变字段优先**：能用值对象就不用 setter。
- ✅ **构造函数 + 校验**：`NewXxx(...)` 在构造时校验参数。
- ✅ **暴露最小集合**：默认私有字段，必要时提供 getter。
- ❌ 禁止零值是非法状态（必须能构造可用的零值，否则强制构造器）。

### 4.3 聚合根设计
```
TestTask（聚合根）
  ├── Points []Point        // 实体
  ├── Status TaskStatus     // 值对象
  ├── Config TaskConfig     // 值对象
  └── Methods:
      - Start()
      - AdvanceToNextPoint()
      - MarkPointResult(idx, result)
      - 校验业务规则 + 发布领域事件
```

- 外部不能直接修改 Points，必须通过聚合根方法。
- 聚合根负责保持内部一致性。

### 4.4 值对象（VO）
强类型封装基础值，避免数字串用：
```go
type Velocity float64    // m/s
type Pressure float64    // Pa
type Angle    float64    // °
type Hz       float64    // Hz
```

构造时校验：
```go
func NewVelocity(v float64) (Velocity, error) {
    if v < 0 { return 0, ErrInvalidVelocity }
    return Velocity(v), nil
}
```

---

## 5. 接口契约规范

### 5.1 IDevice 契约
任何 IDevice 实现必须满足：
| 契约 | 行为 |
|---|---|
| `Open` 幂等 | 多次调用结果一致 |
| `Close` 必须释放所有资源 | 包括 goroutine 退出 |
| `Read` 超时 | 由 ctx 控制，超时返回 `ErrTimeout` |
| `Subscribe` | 返回 channel 在 Close 时必须关闭 |
| `Status` | 反映最近一次通信结果 |
| 并发安全 | Read/Write/Status 可并发；Open/Close 串行 |

### 5.2 DTO 契约（前后端边界）
- ✅ DTO 字段名使用小驼峰（与 TS 习惯一致）。
- ✅ 时间统一 ISO8601（带时区）。
- ✅ 数值带单位说明（在字段名后缀或文档）：`vTargetMps`、`angleDeg`。
- ✅ 与 TS 类型同源（自动生成）。
- ❌ DTO 不能携带领域行为方法。

### 5.3 EventBus 契约
- topic 命名 `<domain>.<event>`：`device.online`、`task.completed`。
- payload 必须是可序列化的不可变值对象。
- 订阅方禁止在回调里执行重 I/O，必须转发到自身 goroutine。

---

## 6. 健壮性设计

### 6.1 防御性设计原则

| 关注点 | 设计要求 |
|---|---|
| 边界校验 | 所有外部输入在进入领域前校验 |
| 超时控制 | 所有 I/O 必传 ctx + 超时 |
| 资源释放 | 所有 `Open` 必须有 `defer Close()` 或显式回收 |
| 并发安全 | 共享状态显式 mutex 或仅 channel 通信 |
| 失败隔离 | 单设备故障不影响其他设备 |
| 错误传播 | 错误必须 wrap 上下文，不丢失原因链 |
| 降级路径 | 关键功能（急停）必须有"硬件不可用"降级 |

### 6.2 重试与退避
- 网络/串口读取：指数退避（200ms → 30s 上限），最多 N 次后告警。
- 数据库瞬时失败：固定 3 次重试 + 100ms 间隔。
- 用户操作（启动测试）：不自动重试，由用户决定。

### 6.3 断路与限流
- 设备连续 N 次失败 → 进入 `Error` 状态，禁止外部继续写，等待重连。
- WebSocket 推送限频 10Hz，丢弃过期帧。
- PID 输出经限幅+变化率限幅，防止失稳冲击。

### 6.4 一致性保障
- 任务原始采样落库使用事务，要么全成功要么全回滚。
- 关键事件（急停、合格判定）`fsync` 落盘。
- 重启后 OrChestrator 能从 DB 恢复未完成任务状态（v2 不要求自动续跑，但要清理脏数据）。

---

## 7. 状态机设计规范

### 7.1 状态机三要素
- **状态集合**：枚举且互斥
- **事件集合**：触发转移的输入
- **转移函数**：`(State, Event) → (State, Action)`，必须完备（每种组合都有定义）

### 7.2 实现规范
- ✅ 状态机用结构体封装，对外只暴露 `Send(event)` 与 `State()`。
- ✅ 在每次转移前后记录日志：`from=Idle to=Moving event=Start`。
- ✅ 转移逻辑 100% 单测覆盖。
- ❌ 禁止用大 switch 散布业务逻辑，必须封装在 State 实现内部。

### 7.3 状态机示意（测试编排）
| 当前状态 | 事件 | 下个状态 | 动作 |
|---|---|---|---|
| Idle | Start | Moving | 移动到第一个点 |
| Moving | Arrived | WaitStable | 启动稳态判别 |
| WaitStable | Stable | Sampling | 启动采样窗口 |
| WaitStable | Timeout | NextPoint | 标记跳过 |
| Sampling | Done | NextPoint | 写入结果 |
| NextPoint | HasNext | Moving | 移动下一点 |
| NextPoint | NoMore | Completed | 生成报告 |
| (任意) | EmergencyStop | Idle | 停机、复位 |
| (任意) | DeviceOffline | Paused | 暂停、等待 |

---

## 8. 前端设计规范

### 8.1 组件分层
| 层级 | 职责 | 命名 |
|---|---|---|
| Page | 路由级容器，组合 feature 组件 | `DashboardPage` |
| Feature | 业务区块，集成数据与交互 | `EnvMonitor`、`PIDPanel` |
| Shared | 纯展示组件，零业务依赖 | `MetricCard`、`StatusLight` |
| Hooks | 复用逻辑 | `useWebSocket`、`useDevice` |

✅ 业务逻辑放 hooks，不放组件 render 函数。
✅ Shared 组件不许直接 import store。

### 8.2 状态管理（Zustand）
- 每个 store 单一域，禁止跨域字段。
- 计算字段用 selector + 缓存（避免重渲染）。
- 异步操作放在 store 内的 action 方法。
- 不可变更新（spread 或 immer）。

### 8.3 渲染性能
- 大表格用虚拟滚动（react-virtuoso）。
- 实时曲线高频更新走 ECharts 增量数据接口，不全量重绘。
- 关键组件用 `React.memo` + 自定义比较。

### 8.4 主题与样式
- 颜色统一使用 token，不直接写十六进制。
- 间距用 4/8/12/16/24 倍数。
- 禁止内联样式做布局（仅用于动态值如温度色阶）。

---

## 9. 接口演进与版本

### 9.1 内部接口
- ✅ 接口变更需在 PR 描述中列出影响范围。
- ✅ 旧方法标 `// Deprecated: 改用 XXX`，保留 1 个发版周期再删除。

### 9.2 前后端 DTO
- 增加字段：向前兼容，无须升级版本。
- 删除/重命名字段：必须升 minor 版本 + 双发字段过渡。
- 字段语义变更：必须升 major 版本。

### 9.3 数据库 Schema
- 通过 embed migration 文件管理。
- 永远向前迁移，不写回退脚本（v2 阶段）；除非数据丢失风险。

---

## 10. 可观测性设计

| 维度 | 设计要求 |
|---|---|
| 日志 | 结构化字段、按模块 tag、按级别 |
| 指标 | 关键路径埋点（采样频率、丢帧、PID 误差均值、设备重连次数） |
| 追踪 | 关键流程（启动任务、采样完成）保留 traceId |
| 事件 | 业务事件落 event_log 表，前端可查询 |
| 健康 | 顶栏聚合状态灯、设备页详细诊断 |

---

## 11. 反模式黑名单

| # | 反模式 | 应替代为 |
|---|---|---|
| 1 | 让 core 直接 import 数据库驱动 | 通过 ports 抽象 |
| 2 | 在组件 render 中写 fetch | 用 hooks + service |
| 3 | 把 PID 状态放在 React store | 留在后端，前端仅展示 |
| 4 | 全局 mutable singleton | DI 容器持有，构造时注入 |
| 5 | 用魔法字符串区分行为 | 改成枚举常量 |
| 6 | 用 if-else 链做策略选择 | 注册到 map[Type]Strategy |
| 7 | 把所有错误都包成 `errors.New("失败")` | 用 wrap 保留链 |
| 8 | 设备共用一个 goroutine 顺序读取 | 每设备一个 goroutine（用户规则 9） |
| 9 | 用 panic 控制业务流程 | 仅用于编程错误，业务错用 error |
| 10 | 把 UI 字符串硬编码到组件 | i18n 资源文件 |

---

## 12. 评审 Checklist

设计/PR 评审时核对：

**架构对齐**
- [ ] 依赖方向是否符合 §2.1
- [ ] 是否引入新设备/协议/适配器？接口是否充分抽象
- [ ] 新增模块是否归属正确分层

**面向对象**
- [ ] 接口职责单一、方法 ≤5
- [ ] 是否避免贫血模型
- [ ] 值对象/聚合根/实体边界清晰

**健壮性**
- [ ] 是否所有 I/O 传 ctx
- [ ] 是否有超时/重试/退避
- [ ] 异常路径是否设计降级

**可测试**
- [ ] 是否依赖注入，易于 Mock
- [ ] 是否补充对应单测/集成测

**可观测**
- [ ] 关键状态变迁是否记日志
- [ ] 是否暴露足够指标

---

## 13. 待评审点

1. 是否引入正式 DI 容器（如 `uber-go/fx`、`google/wire`）？目前推荐手写构造器注入。
2. 状态机是否使用第三方库（如 `looplab/fsm`）？目前推荐自研轻量实现。
3. 是否为前端引入 ts-pattern 做模式匹配，降低 if-else？
4. 是否在领域层引入领域事件（Domain Events）模式？v2 推荐保持轻量。

---

**文档结束**
本文档与 [Architecture-v1.md](./Architecture-v1.md)、[Coding-Standards-v1.md](./Coding-Standards-v1.md) 共同构成本项目"设计宪法"。
