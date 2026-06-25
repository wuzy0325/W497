# 高级工业测试与控制中心系统 — 编码规范 v1

> 文档版本：v1.0
> 编制日期：2026-06-25
> 关联文档：[Architecture-v1.md](./Architecture-v1.md)、[Design-Principles-v1.md](./Design-Principles-v1.md)
> 状态：**待评审**

---

## 0. 适用范围

本规范适用于本项目所有 Go 后端代码、TypeScript/React 前端代码、SQL 与配置文件。
**强制条款**用 ✅ 标识；**推荐条款**用 💡 标识；**禁止条款**用 ❌ 标识。

---

## 1. 通用原则

| 原则 | 说明 |
|---|---|
| ✅ 单一职责 (SRP) | 一个函数/类/模块只做一件事 |
| ✅ 开闭原则 (OCP) | 对扩展开放，对修改关闭；通过接口+工厂实现 |
| ✅ 依赖倒置 (DIP) | 所有跨边界依赖必须依赖抽象（接口），不依赖实现 |
| ✅ 最少惊讶 | 命名、参数顺序、返回值约定要符合直觉 |
| ✅ 显式优于隐式 | 不滥用全局变量、单例、隐藏副作用 |
| ✅ 失败快速 | 输入参数立即校验，错误立即返回 |
| ✅ YAGNI | 不为"可能用到"写抽象 |
| ❌ 复制粘贴 | 同样的逻辑出现两次就必须抽函数 |

---

## 2. 命名规范

### 2.1 Go 命名

| 类别 | 风格 | 示例 |
|---|---|---|
| 包名 | 全小写，无下划线 | `package physics` |
| 接口名 | 大驼峰，前缀 I（项目约定） | `IDevice`、`ITaskRepository` |
| 结构体 | 大驼峰 | `TestTask`、`PIDController` |
| 方法/函数 | 大驼峰公开 / 小驼峰私有 | `ComputeDensity` / `computeRho` |
| 常量 | 大驼峰或全大写 | `MaxSampleRate`、`DEFAULT_PORT` |
| 错误变量 | `Err` 前缀 | `ErrDeviceOffline` |
| 测试函数 | `TestXxx_场景_期望` | `TestAirDensity_StandardCondition_Returns1p225` |

### 2.2 TypeScript 命名

| 类别 | 风格 | 示例 |
|---|---|---|
| 文件 | 小驼峰或 kebab-case | `deviceStore.ts`、`metric-card.tsx` |
| 组件 | 大驼峰 | `MetricCard`、`StatusLight` |
| Hook | `use` 前缀 | `useWebSocket`、`useDeviceStatus` |
| 类型/接口 | 大驼峰 | `interface DeviceStatus` |
| 常量 | 全大写下划线 | `WS_RECONNECT_INTERVAL` |
| 枚举值 | 全大写 | `enum Phase { IDLE, MOVING }` |

### 2.3 命名禁忌
- ❌ 使用拼音 / 中英混拼（如 `chufa`、`weiYi`）
- ❌ 使用单字母命名（除循环变量 i/j/k 及短闭包）
- ❌ 使用 `data`、`info`、`result` 等无信息量名字
- ❌ 用否定式命名布尔（`notReady` → 改成 `ready`）

---

## 3. 注释规范

### 3.1 注释语言
✅ **所有注释一律使用中文**（除标准库 godoc 风格说明）。
✅ 每个**包**必须有一段中文概述说明（写在 `doc.go` 或包内任一文件顶部）。

### 3.2 注释覆盖要求

| 对象 | 必须注释的内容 |
|---|---|
| 公开接口/结构体 | 用途、典型用法、并发安全说明 |
| 公开函数/方法 | 一句话用途 + 关键参数含义 + 错误返回情形 |
| 复杂算法 | 公式来源、参考文献、单位、量纲 |
| 魔法常量 | 来源（标准/经验/配置） |
| 并发原语 | mutex/channel 保护的字段 |
| TODO/FIXME | 必须带 `// TODO(姓名/2026-06-25): ...` |

### 3.3 注释示例
```go
// PIDController 增量式 PID 控制器。
// 适用于风速闭环控制：给定为目标速度（m/s），反馈为伯努利计算速度，
// 输出为变频器频率增量（Hz）。
// 并发不安全：每个控制对象专用一个 goroutine，禁止跨 goroutine 共享。
type PIDController struct {
    kp, ki, kd float64
    integral   float64
    lastErr    float64
}

// Compute 根据当前误差计算控制输出。
// dt 单位为秒，禁止传 0 或负数，否则会 panic（属编程错误）。
func (c *PIDController) Compute(setpoint, feedback float64, dt time.Duration) float64 {
    ...
}
```

### 3.4 禁止的注释
- ❌ 与代码不同步的注释（宁可没有也不要错的）
- ❌ 自动生成代码的"代码即文档"式注释
- ❌ 注释掉的代码（删除即可，由 git 保管历史）

---

## 4. 文件与模块组织

### 4.1 目录结构
严格遵守 [Architecture-v1.md §2](./Architecture-v1.md#2-顶层目录结构) 的目录约定。

### 4.2 文件长度
| 类型 | 上限（行） | 备注 |
|---|---|---|
| Go 单文件 | 500 | 超出必须拆分 |
| TS/React 组件 | 300 | 超出按子组件/hooks 拆分 |
| 单函数 | 60 | 超出必须重构 |

### 4.3 import 顺序（Go）
```go
import (
    // 1) 标准库
    "context"
    "fmt"
    // 2) 第三方
    "github.com/gin-gonic/gin"
    "go.uber.org/zap"
    // 3) 本项目（按路径字典序）
    "w497/core/physics"
    "w497/ports"
)
```
✅ 使用 `goimports` 自动排序，禁止手动调整顺序。

### 4.4 import 顺序（TS）
```ts
// 1) 外部
import React from 'react'
import { Button } from 'antd'
// 2) 别名（@/）
import { useDeviceStore } from '@/stores/deviceStore'
// 3) 相对路径
import { MetricCard } from './MetricCard'
// 4) 样式
import './style.css'
```

---

## 5. 并发与并行

### 5.1 Go 并发铁律
- ✅ 所有 I/O 调用必须接收 `context.Context` 作为第一个参数。
- ✅ 长生命周期 goroutine 必须能通过 ctx 取消，禁止"野 goroutine"。
- ✅ goroutine 启动前必须明确退出条件，必要时 `defer wg.Done()`。
- ✅ 共享可变状态用 `sync.Mutex/RWMutex`；优先用 channel 传递所有权。
- ❌ 禁止在领域层（core/）使用 goroutine 与 mutex。
- ❌ 禁止在 for 循环中 `go func(i int)` 不传参，避免闭包变量陷阱。
- ❌ 禁止使用 `time.Sleep` 做同步，改用 `select { case <-ctx.Done()... }`。

### 5.2 设备线程模型（用户规则 7/9）
- ✅ **每个设备一个独立 goroutine**，读循环独占，写通过 channel 投递。
- ✅ 设备掉线 → 退出循环 → 由 DeviceManager 重启。
- ✅ 所有跨设备聚合在 EventBus 完成，禁止设备之间直接调用。

### 5.3 React 并发
- ✅ 异步副作用统一在 `useEffect` 中处理，必须返回 cleanup。
- ✅ 长任务用 `requestIdleCallback` 或 Web Worker。
- ❌ 禁止在 render 函数里发起 IO。

---

## 6. 错误处理

### 6.1 Go 错误处理
- ✅ 错误就是值，必须显式处理；返回错误必须 wrap 上下文：
  ```go
  if err != nil {
      return fmt.Errorf("打开变频器 %s 失败: %w", id, err)
  }
  ```
- ✅ 所有自定义错误必须在 `shared/errors/` 集中定义并提供错误码。
- ✅ 用 `errors.Is` / `errors.As` 进行类型判断，禁止字符串比较。
- ✅ panic 仅用于**编程错误**（不可达分支、断言违反），业务错误一律 error。
- ❌ 禁止 `if err != nil { return nil }` 吞错，必须至少记一条日志或包装上抛。

### 6.2 错误码规范
统一为 `模块_动作_原因` 形式：
```
DEVICE_OPEN_TIMEOUT
DEVICE_READ_OFFLINE
PID_OUTPUT_SATURATED
TEST_PRECONDITION_NOT_READY
DB_CONSTRAINT_VIOLATED
```

### 6.3 前端错误处理
- ✅ 所有 API 调用统一过 `services/api/` 拦截器，自动 toast + 上报。
- ✅ React 顶层包裹 `ErrorBoundary`，渲染白屏兜底页。
- ❌ 禁止 `try {} catch (e) {}` 空捕获。

---

## 7. 类型与可空性

### 7.1 Go
- ✅ 必填字段在结构体里不可为指针；可空字段用指针或 `sql.NullXxx`。
- ✅ 公开 API 返回结构体值或错误，不返回 nil 指针 + 错误同时存在的歧义。
- ✅ 强类型值对象优先：`type Velocity float64`、`type Hz float64`，避免数值串用。
- ❌ 禁止 `interface{}` 滥用，必要时用泛型（Go 1.21+）。

### 7.2 TypeScript（用户规则 6）
- ✅ `tsconfig.strict = true`，所有项目必须开启。
- ✅ 公开函数与组件 props 必须显式标注类型，禁止依赖推导。
- ✅ 使用 `unknown` 替代 `any`，需要时再窄化。
- ✅ 使用 `Readonly<T>` / `as const` 表达不可变。
- ❌ 禁止 `any`、`@ts-ignore`、`!` 非空断言（除非有清晰注释说明）。

---

## 8. 测试要求

### 8.1 覆盖率门槛
| 范围 | 行覆盖率 |
|---|---|
| `core/`（领域） | ≥95% |
| `application/` | ≥80% |
| `adapters/` | ≥60%（IO 部分用模拟器） |
| 前端核心组件 | ≥70% |

### 8.2 测试命名
```go
// Go: TestXxx_场景_期望
func TestAirDensity_StandardCondition_Returns1p225(t *testing.T)
func TestPID_OvershootInput_LimitsOutput(t *testing.T)
```
```ts
// TS: describe + it 中文场景
describe('MetricCard', () => {
  it('当 Δv 超过 2ε 时显示红色', () => { ... })
})
```

### 8.3 测试结构（AAA）
```
Arrange (准备数据)
Act     (执行被测)
Assert  (断言)
```

### 8.4 设备模拟器（必须）
- ✅ 每种设备类型必须有 `mock/` 实现 IDevice。
- ✅ 支持脚本化注入：超时、错误码、慢响应、断线。
- ✅ 物理仿真：变频器频率 → 风速曲线（含一阶滞后）。

---

## 9. 日志规范

### 9.1 级别使用
| 级别 | 使用场景 |
|---|---|
| Debug | 详细数据，仅开发环境 |
| Info | 启动、关闭、任务开始/结束 |
| Warn | 可恢复异常（稳态超时、PID 短时震荡） |
| Error | 单次操作失败（设备读取失败、DB 写入失败） |
| Fatal | 启动失败，进程退出 |

### 9.2 结构化字段（zap）
```go
logger.Info("启动测试任务",
    zap.String("task_id", t.ID),
    zap.Float64("v_target", t.VTarget),
    zap.Int("points", len(t.Points)),
)
```

### 9.3 禁止
- ❌ 用 `fmt.Println` 调试代码遗留进生产
- ❌ 日志中输出整段大数据结构（截断或摘要）
- ❌ 日志中输出敏感配置（即使本项目无密码，也保持纪律）

---

## 10. 配置规范

- ✅ 所有可调参数集中在 `config/` 包，禁止散落硬编码。
- ✅ 默认值在代码中定义，YAML/DB 覆盖。
- ✅ 配置变更通过 EventBus 通知订阅方，不重启即生效（除非显式标记 `restart_required`）。
- ❌ 禁止把环境相关配置写进代码（绝对路径、写死端口）。

---

## 11. Git 与提交

### 11.1 分支模型
- `master`：受保护，仅合并通过的 PR。
- `feat/<topic>`：功能分支。
- `fix/<bug>`：缺陷修复。
- `chore/<task>`：杂务。

### 11.2 Commit Message（Conventional Commits）
```
<type>(<scope>): <subject>

<body>
```
type ∈ `feat|fix|chore|docs|refactor|test|perf|style|build|ci`。

✅ subject 中文 ≤50 字；body 解释为什么这么做。

### 11.3 PR 检查清单
- [ ] 单元测试通过
- [ ] `go vet` `staticcheck` `golangci-lint` 无新增告警
- [ ] 前端 `pnpm typecheck` 与 `pnpm lint` 通过
- [ ] 涉及架构层级变更同步更新文档
- [ ] CHANGELOG 已更新（如对应版本发布）

---

## 12. 工具链（强制）

| 工具 | 用途 | 配置文件 |
|---|---|---|
| `gofmt` / `goimports` | 格式化 | 编辑器保存自动 |
| `golangci-lint` | 静态检查 | `.golangci.yml` |
| `staticcheck` | 深度检查 | golangci 内嵌 |
| `prettier` | 前端格式化 | `.prettierrc` |
| `eslint` | 前端静态检查 | `eslint.config.mjs` |
| `pre-commit` | 钩子 | `.pre-commit-config.yaml` |
| `vitest` | 前端单测 | `vitest.config.ts` |
| `playwright` | E2E | `playwright.config.ts` |

✅ 提交前必须本地通过：
```powershell
go vet ./...
golangci-lint run
go test ./...
pnpm typecheck && pnpm lint && pnpm test
```

---

## 13. 性能与可观测

- ✅ 关键路径（PID、采样写入）禁止使用反射、map[string]any。
- ✅ 高频字符串拼接用 `strings.Builder`。
- ✅ 内存分配大于 1KB 的对象建议复用（sync.Pool）。
- ✅ 后端暴露内置指标接口（运行时间、采样频率、丢帧数）。
- ✅ 前端关键交互（启动测试、急停）响应延迟 <200ms（FR-性能要求）。

---

## 14. 安全编码

- ✅ 所有外部输入（API、Wails、文件、串口数据）必须校验后才进入领域层。
- ✅ 数据库使用参数化查询，禁止字符串拼 SQL。
- ✅ 文件路径使用 `filepath.Clean` + 白名单根目录校验。
- ❌ 禁止把异常详情直接返回给前端（避免泄露内部路径）。

---

## 15. 评审清单

提交 PR 前请自查：
- [ ] 命名清晰，无拼音/单字母
- [ ] 注释覆盖公开 API，使用中文
- [ ] 错误已 wrap 上下文
- [ ] 所有 I/O 调用传 ctx
- [ ] goroutine 有退出条件
- [ ] 测试达到覆盖率门槛
- [ ] 日志级别合理，字段结构化
- [ ] 文件长度未超限
- [ ] 静态检查零告警

---

**文档结束**
本规范是项目准入条件，违反强制条款的 PR 不予合并。
