# AI Agent 执行标准

本标准用于约束 AI Agent（TRAE / Claude Code / OpenCode CLI 等）在本项目的执行行为，确保目录稳定、分层清晰、可验证交付。

> 本规则移植自 AI-Workspace 工作区 `docs/runbooks/ai-agent-execution-standard.zh-CN.md`，已按本项目（W497 单 app 单模块、SVN trunk 主干开发、Wails v3 + React + Go 六边形架构）结构适配。
>
> 本文仅承载 AI 执行 SOP（流程模板）。硬约束、六边形边界、命令清单等权威定义见：
> - [docs/design/Architecture-v1.md](../design/Architecture-v1.md)（架构设计与依赖方向硬约束）
> - [docs/design/Coding-Standards-v1.md](../design/Coding-Standards-v1.md)（编码规范与提交检查清单）
> - [docs/design/Design-Principles-v1.md](../design/Design-Principles-v1.md)（设计规范与反模式黑名单）
>
> 本文不重复上述文档，仅在涉及流程节点时引用其章节号。

## 1. 适用范围

- 适用于 `W497/Source` 下所有代码、脚本、文档与配置。
- 适用于任何会读写本仓库文件的自动化代理与人工协作开发者。

## 2. 强制底线（不可跳过）

强制底线由 [Architecture-v1.md §1.3「依赖方向硬约束（零容忍）」](../design/Architecture-v1.md#13-依赖方向硬约束零容忍) 与 [Coding-Standards-v1.md §15「评审清单」](../design/Coding-Standards-v1.md#15-评审清单) 定义，本文不重复。AI 执行流程中必须遵守的关键底线：

1. **开始任务前先读取 [Architecture-v1.md](../design/Architecture-v1.md) 与 [Coding-Standards-v1.md](../design/Coding-Standards-v1.md)。**
2. 未经明确要求，不得新增/删除/重命名/移动顶层目录（`apps/`、`docs/`、`scripts/`、`.githooks/`）。
3. **修改任何被 Wails binding 暴露给前端的方法签名后，必须立即在 `apps/desktop-wails` 目录运行 `wails3 generate bindings -silent` 重新生成 `frontend/bindings/`。** typecheck/build/test 全绿不等于 binding 已同步——三套检查都触不到 Go↔JS 运行时桥。详见本文 §6「Wails binding 同步强制零容忍」。
4. **不得把 typecheck/build/test 全绿当成"运行时安全"的证明。** 涉及 Wails binding、IPC、序列化、协议帧等运行时桥层时，必须在真实环境（桌面应用或真机）触发一次实际调用验证，并在汇报中明确写出验证步骤。
5. 完成非 trivial 任务前，必须执行 `scripts/validate-import-direction.ps1` + `scripts/check-wails-bindings.ps1 -Quiet`，并在汇报中贴出实际命令输出。

## 3. 分层与职责（引用 Architecture-v1.md）

分层与职责由 [Architecture-v1.md §3「后端架构详细设计」](../design/Architecture-v1.md#3-后端架构详细设计) 定义，本文不重复。简而言之：

- **前端**只做显示与交互（React + Ant Design + Zustand）
- **Wails backend** 是薄桥接层（`adapters/inbound/wails/`）
- **Go 后端**采用六边形架构（`core/ → application/ → ports/ ← adapters/`）
- **设备抽象层**每设备一个独立 goroutine，读循环独占，写通过 channel 投递（依据用户规则 7/9）

## 4. 执行流程（SOP）

### 4.1 开始前

- 读取并确认规则来源：[Architecture-v1.md](../design/Architecture-v1.md)、[Coding-Standards-v1.md](../design/Coding-Standards-v1.md)、[Design-Principles-v1.md](../design/Design-Principles-v1.md)。
- 识别任务边界：是否涉及目录结构、设备协议、硬件依赖边界。
- 选择最小改动路径：优先改文件，后改目录；优先改实现，后改接口。
- 用 TodoWrite 列清单，明确执行步骤与验证方式。

### 4.2 实施中

- 每次修改都能追溯到任务目标，避免"顺手重构"（违反 Coding-Standards-v1.md §0 通用原则 YAGNI）。
- 新增设备型号/协议时，按 [Architecture-v1.md §9「可扩展性预案」](../design/Architecture-v1.md#9-可扩展性预案) 实现 `IDevice` 接口 + 在工厂注册，无须改业务。
- 新增复用代码时，优先放 `apps/desktop-wails/shared/`（项目内共享）。
- 若发现必须改结构，先输出变更清单与影响范围（见 §5），再实施。
- 生产代码必须加清晰中文注释——不是"做了什么"，而是"为什么这么做"（依据用户硬偏好 1）。

### 4.3 完成前

- 执行结构校验：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\validate-import-direction.ps1
powershell -ExecutionPolicy Bypass -File .\scripts\check-wails-bindings.ps1 -Quiet
```

- 执行受影响测试（按层）：

```powershell
cd apps/desktop-wails
go vet ./...
go test ./...
cd frontend
npm run typecheck
npm run test
npm run build
```

- 汇报必须包含实际命令与结果，不得用"应该通过"类表述。

## 5. 结构变更申请模板

当任务必须变更目录结构时，先给出以下内容并与用户确认后再实施：

```text
变更清单：
1) 新增目录：...
2) 重命名目录：...
3) 删除目录：...

影响范围：
- 代码路径：...
- 脚本/CI：.golangci.yml / scripts/validate-import-direction.ps1 / .githooks/pre-commit
- 文档：docs/design/Architecture-v1.md §2 / README.md

同步动作：
- 更新 .golangci.yml depguard 规则：是/否
- 更新 scripts/validate-import-direction.ps1 组合根白名单：是/否
- 更新 docs/design/Architecture-v1.md §2 顶层目录结构：是/否
```

## 6. Wails binding 同步强制零容忍

Wails v3 binding 是 Go↔JS 运行时桥，typecheck/build/test 三套检查都触不到。改 backend services 方法签名后不重新生成 binding，会导致前端在桌面应用运行时撞到 `expects N arguments, got M` 等运行时错误。

### 6.1 触发条件

以下任一变更必须立即重新生成 binding：

- 在 `apps/desktop-wails/adapters/inbound/wails/*.go` 中：
  - 新增/删除/重命名 exported 方法（大写开头）
  - 修改方法签名（参数个数/类型/顺序、返回值个数/类型）
  - 修改被方法引用的 DTO 结构体字段（增删改字段名/类型）
- 在 `apps/desktop-wails/application/**/*.go` 中：
  - 修改被 Wails binding service 引用的 UseCase 方法签名
  - 修改被引用的 DTO 结构体字段

### 6.2 重新生成命令

```powershell
cd apps/desktop-wails
wails3 generate bindings -silent
```

生成的文件在 `apps/desktop-wails/frontend/bindings/w497/desktop-wails/adapters/inbound/wails/*.ts`。

### 6.3 一致性校验

提交前必须通过：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\check-wails-bindings.ps1 -Quiet
```

该脚本检查：
1. backend exported 方法名 vs binding export function 名是否一致（缺失/多余都报错）
2. backend 生产代码与 binding 最新文件的时间戳差（>60 分钟警告，提示可能未重新生成）

### 6.4 桌面应用实际调用验证

typecheck/build/test 全绿不等于 binding 已同步。改了 binding 暴露的方法后，必须：

1. 启动桌面应用：`cd apps/desktop-wails && wails3 dev`
2. 在 UI 中手动触发对应功能（点击按钮、调用接口）
3. 确认浏览器控制台与 Go 后端日志无 `expects N arguments, got M` / `method not found` 等运行时错误
4. 在汇报中明确写出验证步骤与结果

## 7. 完成汇报模板

```text
本次改动：
- ...

验证命令：
- powershell -ExecutionPolicy Bypass -File .\scripts\validate-import-direction.ps1
- powershell -ExecutionPolicy Bypass -File .\scripts\check-wails-bindings.ps1 -Quiet
- cd apps/desktop-wails && go vet ./... && go test ./...
- cd apps/desktop-wails/frontend && npm run typecheck && npm run test && npm run build

验证结果：
- <命令输出关键行，不得用"应该通过"代替>

Wails binding 同步（若本次改了被 binding 暴露的方法/结构体）：
- 已运行：wails3 generate bindings -silent（在 apps/desktop-wails 目录）
- 重新生成文件：frontend/bindings/w497/desktop-wails/adapters/inbound/wails/*.ts（列出受影响文件）
- 桌面应用实际调用验证：<手动触发对应功能，确认无 "expects N arguments, got M" 等运行时错误>

未完成项/风险：
- ...
```

## 8. 常见反模式（禁止）

1. 未经确认直接改顶层目录（`apps/` / `docs/` / `scripts/` / `.githooks/`）。
2. 在 `core/` 直接 import 硬件 SDK、数据库驱动、HTTP 库、日志库（违反 Architecture-v1.md §1.3）。
3. 在 `application/` 直接 import `adapters/`（违反 Architecture-v1.md §1.3；应在 `adapters/inbound/wails/` 装配）。
4. 复制同一逻辑到多处而不抽取共享层（违反 Coding-Standards-v1.md §0 复制粘贴禁项）。
5. 声称"已完成"但没有任何命令验证结果。
6. 改 Wails binding 暴露的方法签名后不重新生成 `frontend/bindings/`，仅靠 typecheck/build/test 全绿就交付，导致用户在桌面应用运行时撞到 `expects N arguments, got M` 错误。
7. 把"typecheck/build/test 全绿"当成运行时桥层（Wails binding、IPC、序列化、协议帧）已安全的证明，不在真实环境触发一次实际调用验证。
8. 设备共用一个 goroutine 顺序读取（违反用户规则 9：每设备一个独立 goroutine）。
9. 用 `time.Sleep` 做同步（违反 Coding-Standards-v1.md §5.1 Go 并发铁律）。
10. 用 panic 控制业务流程（违反 Design-Principles-v1.md §3.4 反模式禁用）。

## 9. 任务类型与规则加载速查

| 任务类型 | 必读规则 |
|---|---|
| 修 bug / 加功能 | [Coding-Standards-v1.md](../design/Coding-Standards-v1.md) + [Design-Principles-v1.md](../design/Design-Principles-v1.md) |
| 改设备驱动 / 加设备型号 | [Architecture-v1.md §3.4.1](../design/Architecture-v1.md#341-设备抽象层重点) + [Design-Principles-v1.md §5.1](../design/Design-Principles-v1.md#51-idevice-契约) |
| 改 Wails binding / 前后端接口 | 本文 §6 + [Architecture-v1.md §4](../design/Architecture-v1.md#4-前后端通信架构) |
| 改并发 / goroutine / channel | [Coding-Standards-v1.md §5](../design/Coding-Standards-v1.md#5-并发与并行) + [Architecture-v1.md §6](../design/Architecture-v1.md#6-并发模型) |
| 改错误处理 | [Coding-Standards-v1.md §6](../design/Coding-Standards-v1.md#6-错误处理) + [Architecture-v1.md §7](../design/Architecture-v1.md#7-错误处理与健壮性) |
| 改状态机 | [Design-Principles-v1.md §7](../design/Design-Principles-v1.md#7-状态机设计规范) + [Architecture-v1.md §5](../design/Architecture-v1.md#5-关键状态机) |
| 打包 / 发布 | [release-versioning.zh-CN.md](./release-versioning.zh-CN.md) |
| 改目录结构 | 本文 §5 + [Architecture-v1.md §2](../design/Architecture-v1.md#2-顶层目录结构) |
