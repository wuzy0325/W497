# 高级工业测试与控制中心系统 — UI 设计方案 v1

> 文档版本：v1.4
> 编制日期：2026-06-25
> 最近修订：2026-12-17
> 编制依据：[SRS-v2.md](../requirements/SRS-v2.md)
> 状态：**与当前实现对齐（v1.4）**

---

## 0. 修订说明

| 版本 | 日期 | 主要变更 |
|------|------|----------|
| v1.0 | 2026-06-25 | 基于 SRS-v2 经 4 轮交互式澄清形成的首版 UI 设计方案 |
| v1.1 | 2026-07-18 | 按当前实现回归：Wails v3、Cold Data Monitoring 视觉系统、24 栅格 3 行布局、DevicesPage 简化为单一列表、InverterPanel 改为模式切换 + 输出%、Motion 拆为 Profile 侧栏 + 4 轴卡片、Settings 改为 5 分类、字体改为 IBM Plex Sans/Mono、recharts 替代 ECharts |
| v1.2 | 2026-07-18 | 新增 §4.8 温湿度计独立页面 `/env-sensor`（HMP60/HMP110 Modbus RTU）；补全 dewpoint 字段 WS 接收；SettingsPage 增加"温湿度计"分类；§2.3 侧栏项 8→9 项 |
| v1.3 | 2026-07-18 | CDP / 温湿度计连接设置卡片新增"立即连接/断开"按钮；新增后端 `ConnectionService`（运行时切换真实/mock 驱动，无需重启应用）；前端新增 `services/connectionService.ts`；CDP 与温湿度计运行时连接能力对称 |
| v1.4 | 2026-12-17 | 新增 §4.9 压力扫描阀独立页面 `/pressure-scanner`（DAQ-P-1604，18 通道、UDP 发现、真实/mock 运行时切换）；新增 `p1604Store`；系统设置页新增第 7 分类"压力扫描阀" |

---

## 1. 设计目标与原则

### 1.1 设计目标
- **一眼掌握**：单页仪表盘呈现关键状态，减少切屏与认知负担。
- **工业稳健**：双主题（深色/浅色）适配车间与实验室不同照度环境。
- **高密度信息**：面向 1920×1080+ 工业屏，单页呈现全部核心指标。
- **安全优先**：急停、设备掉线等关键交互必须显著、独立、不可误操作。
- **可扩展**：UI 组件解耦，设备 Tab、点位模板等均可平滑扩展。

### 1.2 设计原则
1. **单一信息源**：所有实时数据通过同一 WebSocket 通道下发，前端 Zustand store 集中订阅。
2. **可视为先**：核心数据用大字号 + 颜色编码即时呈现，次要数据折叠收起。
3. **状态显性**：每个设备/任务/控制阶段都有显式的状态指示。
4. **就近操作**：控制按钮与其作用对象在视觉上紧邻，避免视线远跳。
5. **风险隔离**：急停按钮全局悬浮、独立通道，不依赖业务页面状态。

---

## 2. 整体框架与导航

### 2.1 应用外壳（AppShell）
基于 **Wails v3 + React 18 + Ant Design 5.x** 的固定外壳，最低适配分辨率 1920×1080。

```
┌──────────── 顶栏 TopBar (高度 52px) ─────────────────────────────┐
│ [W] W497 风速标定控制中心 │ 设备汇总灯 │ 当前任务 │ 系统时间 │ 主题│
│     MAIN CONSOLE         │           │          │          │ 切换│
├──────────┬──────────────────────────────────────────────────────┤
│          │                                                      │
│ 侧边栏   │            主内容区 (Outlet)                          │
│ 200px    │            padding: 16px                              │
│ 折叠 56px│                                                      │
│ 图标导航 │                                                      │
│          │                                                      │
└──────────┴──────────────────────────────────────────────────────┘
+ 右下角悬浮全局急停按钮（z-index 最高，永不被遮挡）
```

### 2.2 顶栏 TopBar 元素
| 元素 | 说明 |
|---|---|
| 霓虹 Logo "W" | 30×30 方块，霓虹绿描边 + 同色辉光，等宽字体 |
| 系统名称 + 副标题 | 主标题 14px "W497 风速标定控制中心"；副标题 11px 等宽 "MAIN CONSOLE"（字间距 0.18em） |
| 设备汇总状态药丸 | 三态：绿（全部在线）/ 黄（部分异常）/ 红（设备故障）/ 灰（未连接），带状态点 + 同色辉光，live 状态 1.6s 呼吸动画 |
| 当前任务 Tag | processing 蓝色（运行中）/ default 灰色（空闲） |
| 系统时间 | HH:MM:SS，每秒刷新（FR-SYS-01），等宽字体 13px |
| 主题切换 | Bulb 图标 + Switch 小开关，深色为默认 |

### 2.3 侧边栏导航
antd Layout.Sider 折叠侧栏，展开 200px / 折叠 56px，主题随顶栏切换。

| 图标 | 页面 | 路由 |
|---|---|---|
| DashboardOutlined | 主仪表盘（默认） | `/dashboard` |
| ApiOutlined | 设备管理 | `/devices` |
| EnvironmentOutlined | 布点画面 | `/points` |
| AimOutlined | 运动控制 | `/motion` |
| ExperimentOutlined | 压力校验仪 | `/calibrator` |
| DeploymentUnitOutlined | 压力扫描阀 | `/pressure-scanner` |
| CloudOutlined | 温湿度计 | `/env-sensor` |
| HistoryOutlined | 历史记录 | `/history` |
| FileTextOutlined | 事件日志 | `/events` |
| SettingOutlined | 系统设置 | `/settings` |

### 2.4 主题系统（Cold Data Monitoring）
| 主题 | 应用背景 | 卡片背景 | 主色 | 字体 |
|---|---|---|---|---|
| 深色（默认） | `#06080e` | `#0c1018` | `#00e5a0`（霓虹绿） | IBM Plex Sans / IBM Plex Mono |
| 浅色 | `#f4f6fa` | `#ffffff` | `#00b37e`（降饱和绿） | IBM Plex Sans / IBM Plex Mono |

- 通过 `:root[data-theme='dark'|'light']` + CSS 变量体系实现，所有颜色以 `var(--*)` 引用，零闪烁切换。
- antd 组件通过 `#root .ant-*` 选择器覆写底色 / 边框 / 圆角，与 CSS 变量绑定。
- 霓虹强调色：primary `#00e5a0`、accent `#00c8ff`、magenta `#ff2d7b`、warning `#ffb800`、danger `#ff3355`。
- 浅色主题对霓虹色降饱和以保证对比度（如 primary 从 `#00e5a0` → `#00b37e`）。

### 2.5 实时数据通道
- 全部实时数据由后端通过 **WebSocket（5–10 Hz）**统一推送。
- 前端 Zustand store 集中订阅，所有页面共享同一份数据源：
  - `metricStore`：实时速度 / 环境 / PID / 变频器快照 + 60s 趋势环形缓冲
  - `deviceStore`：设备列表与状态
  - `taskStore`：当前任务进度与点位结果
  - `motionStore`：运动控制器 Profile 与实时状态
  - `cdpStore`：压力校验仪读数
  - `p1604Store`：压力扫描阀 18 通道快照与单位状态
  - `settingsStore`：可配置阈值（persist 到 localStorage）
  - `themeStore`：主题模式
- 离线/重连机制：心跳超时 2s 标记掉线，3s 自动重连。

---

## 3. 主仪表盘设计 `/dashboard`

主仪表盘采用 **antd Row/Col 24 栅格** 布局，3 行 6 区，全部在一屏内可见（1920×1080）。
通过 `.dashboard-grid-row` 类让同行 Card 等高对齐。

```
┌─────────────────────────────────────────────────────────────────────┐
│  Row 1：[A] 环境监测(6)  │  [B] 实时速度核心区(12)  │  [C] PID(6)  │
│  - 大气压 P (kPa)        │  v_target  v_calc  v_dut │  Kp Ki Kd   │
│  - 温度 T (°C)           │  36px 三色大字           │  [下发 PID] │
│  - 湿度 RH (%)           │  + recharts 三曲线       │  误差/P/I/D │
│  - ΔP (Pa)               │  v_target/v_calc/v_dut   │  输出 u%    │
├─────────────────────────────────────────────────────────────────────┤
│  Row 2：[D] 变频器(6)  │  [E] 运动控制摘要(6)  │  扫描点位(12)     │
│  - auto/manual 切换    │  当前角度 (霓虹青 30px)│  序号/总数       │
│  - 手动输出% + 下发     │  jog: −10° −1° +1° +10°│  点位网格（动态）│
│  - 频率 / 电流 / 输出%   │  注：当前轴 + 多轴提示 │  tooltip 详情   │
├─────────────────────────────────────────────────────────────────────┤
│  Row 3：[F] 自动测试控制 (24)                                        │
│  任务信息表单 + 点位表预览 + 进度条 + [开始/暂停/继续/停止] + 急停   │
└─────────────────────────────────────────────────────────────────────┘
```

栅格分配按"内容重量"：Row 1 三块重量相当 → 6/12/6（速度核心区为视觉焦点占 12）；
Row 2 扫描点位动态变化需要更多空间 → 6/6/12。

### 3.1 [A] 环境监测区 — EnvPanel
- 4 项环境指标垂直均分：大气压 P（kPa）、温度 T（°C）、湿度 RH（%）、ΔP（Pa）。
- 每项 MetricCard：24px 等宽字体 + 居中对齐 + 单位 + label（10px 大写字母间距）。
- 大气压由后端 Pa 自动换算为 kPa（÷1000）。
- 对应需求：FR-ENV-01、FR-ENV-02、FR-ENV-05。

### 3.2 [B] 实时速度核心区 — VelocityPanel（视觉焦点）
- 三列大字号显示 `v_target`、`v_calc`、`v_dut`，36px 等宽字体 + 制表数字。
- 颜色编码：v_target 琥珀（虚线）/ v_calc 霓虹绿 / v_dut 品红，与曲线同色。
- 下方嵌入 **recharts** 折线图：三曲线（v_target 虚线、v_calc 实线、v_dut 实线），滑动窗口 60 秒。
- 图例点 + 同色曲线，网格 / 轴颜色随主题切换（SVG 属性需用十六进制，不能用 `var()`）。
- 对应需求：FR-DYN-02、FR-DYN-03、FR-DYN-04。

### 3.3 [C] PID 调参与调试 — PidPanel
- 顶部三列 InputNumber：Kp / Ki / Kd（initialValues 从 settingsStore 读取）+ [下发 PID] 按钮。
- 调用 `setPidGains` 同步到后端，并写回 settingsStore 持久化。
- 底部 12px 文字显示实时值：误差 e、P/I/D 各项贡献、输出 u%（或 outputPct 兜底）。
- 对应需求：FR-PID-03、FR-PID-06。

### 3.4 [D] 变频器控制 — InverterPanel
- 顶部 Segmented 模式切换：自动 / 手动（FR-INV-04/05）。
- 手动模式下追加 InputNumber（0~100% 输出）+ [下发] 按钮。
- 调用 `setControlMode(mode, output?)` 统一下发，pending 期间禁用按钮避免连点。
- 底部三列 MetricCard：频率（Hz）/ 电流（A）/ 输出（%），26px 字号。
- **设计取舍**：W497 项目仅一台变频器，PID 闭环由后端统一管理，因此 UI 不暴露独立的 ID 下拉 / 目标频率输入 / [启动][停止] 按钮。手动模式下直接给输出%，更贴合 PID 闭环逻辑（自动模式输出% 由 PID 计算，手动模式输出% 由人给定）。
- 对应需求：FR-INV-01~07。

### 3.5 [E] 运动控制摘要 — MotionSummaryPanel
- 当前角度：30px 霓虹青（accent）大字号 + ° 单位。
- jog 步进按钮 4 等分铺满：`−10°` `−1°` `+1°` `+10°`，调用 `testService.jog`。
- 自动选用 motionStore 中当前选中 Profile 的首个启用轴；无 Profile 时显示 Empty 引导到 /motion 页配置。
- 底部 11px 提示：当前轴名 + 多轴/绝对定位提示。
- 软件急停不在此处暴露（已由全局悬浮急停按钮承载，避免重复）。
- 对应需求：FR-MOT-03、FR-MOT-05。

### 3.6 [F] 自动测试控制 — TaskFormPanel（全宽 24 列）
左半：任务信息表单
- `v_target`（m/s，必填）
- 测试人（手工输入，FR-USR-02）
- DUT SN（必填）
- 测试名称（可选）

右半：扫描点位网格 ScanPointsGrid + 进度条 + 控制按钮
- ScanPointsGrid 显示当前任务所有点位，当前点位高亮，已采点位按合格/不合格着色，tooltip 显示角度/状态/v_calc。
- 进度条显示总点数 / 当前点序号 / 当前阶段（移动/等待稳态/采样/完成）/ 剩余预估时间。
- 按钮：[开始] [暂停] [继续] [停止]；急停由全局悬浮按钮承载。
- 对应需求：FR-AUTO-09、FR-AUTO-10。

### 3.7 全局悬浮急停按钮 — GlobalEStopButton
- 位置：右下角悬浮固定（z-index 最高），永不被遮挡。
- 样式：72px 圆形红色按钮 + 同色辉光，文字「急停」。
- 行为：单击立刻执行 FR-EXC-02 流程，弹出全屏半透明红色遮罩 Modal + 「复位」确认按钮。
- 二次确认由 settingsStore.motionEstopConfirm 控制（默认开启）。

---

## 4. 二级页面设计

### 4.1 设备管理页 `/devices`

单一 Table 列表展示所有已注册设备的状态。

```
┌──────────────────────────────────────────────────────────────────┐
│  设备管理  共 N 个设备  [刷新]                                     │
├──────────────────────────────────────────────────────────────────┤
│  设备 ID           │ 类型          │ 状态                          │
│  env-1             │ 温湿度计      │ online                        │
│  inverter-1        │ 变频器        │ online                        │
│  motion-1          │ 运动控制器    │ online                        │
│  cdp-1             │ 压力校验仪    │ disconnected                  │
│  ...               │ ...           │ ...                           │
└──────────────────────────────────────────────────────────────────┘
```

#### 关键设计点
- **状态来源**：deviceStore 订阅后端 `device.status` 事件实时更新；[刷新] 按钮调用 `DeviceService.List` 主动拉取。
- **状态 Tag 颜色**：online=success / connecting=processing / reconnecting=warning / error=error / disconnected=default。
- **Wails 运行时检测**：未在 Wails 中运行时显示 Alert 提示，引导用户用 `task dev` 启动桌面应用。
- **设计取舍**：早期设计中"横向 Tab × 三栏（连接配置 / 实时状态 / 原始数据）"未落地。原因：
  - 设备连接配置已在 `/motion`（运动控制器 Profile）、`/settings`（CDP 配置）等页面就近承载；
  - 后端 `DeviceService` 暂未暴露 Connect/Disconnect/ReadRaw 接口；
  - 当前页面定位为"全局设备健康一览"，调试需求弱。
- 后续如需扩展，可考虑"列表 + 详情抽屉"形态：点击某行打开抽屉显示连接配置 / 实时状态 / 原始数据，单设备调试时再展开。
- 对应需求：FR-DEV-04。

### 4.2 布点画面 `/points`

列表 + 半圆示意图并列布局（Col span=10 + Col span=14）。

```
┌────────────────────────┬─────────────────────────────────────┐
│  点位列表（N）          │  半圆示意图（水平极坐标，仅正向）   │
│  [草稿输入框]           │       0° ──────── 90° ──────── 180°│
│  #1  0°   [pending]    │         ●  ●  ●  ●  ●              │
│  #2  15°  [passed]     │       ╱   ╲                          │
│  #3  30°  [running]    │     ╱       ╲                        │
│  ...                   │   ╱           ╲                      │
└────────────────────────┴─────────────────────────────────────┘
```

#### 关键设计点
- **数据来源**：任务运行时显示后端推送的实时点位状态（taskStore.progress.points）；空闲时使用底部草稿输入框（逗号分隔的角度，例如 `0,15,30,45,60`）。
- **点位列表**：序号 + 角度 + 状态 Tag（pending/passed/failed/running/skipped）+ 可选 v_calc 数值。
- **半圆示意图**：原生 SVG 自绘，水平极坐标布局（仅正向，FR-MOT-02）。viewBox 640 + `width="100%"` + `preserveAspectRatio="xMidYMid meet"`，响应式填充容器。点位圆点采用霓虹语义色（passed 绿 / failed 红 / running 琥珀 / skipped 灰 / pending 青），running 点带同色辉光。网格 / 连线 / 圆环 / 文字随明暗主题切换。
- **设计取舍**：早期设计中"批量生成（开始/停止/间隔角度）+ 可编辑点位表 + 模板保存"未落地。原因：当前点位由后端测试任务配置下发，前端仅需预览/编辑草稿，批量生成与模板管理需求弱。
- 对应需求：FR-AUTO-02、FR-AUTO-03、FR-AUTO-04。

### 4.3 运动控制画面 `/motion`

布局：左侧 Profile 侧栏 + 右侧主面板（4 轴卡片 + PID 实时曲线）。

```
┌─────────────────┬──────────────────────────────────────────────────┐
│  Profile 侧栏    │  主面板                                          │
│  - motion-1 ●   │  [motion-1] [B140-MC] ● 已连接  [连接][断开][停 │
│  - motion-2     │                                  止][急停]      │
│  [+ 新建]        │  ──────────────────────────────────────────────│
│  [⚙ 配置]        │  ┌── 轴 X ──┐ ┌── 轴 Y ──┐ ┌── 轴 Z ──┐ ┌─ U ─┐│
│                  │  │ 当前位置 │ │ 当前位置 │ │ 当前位置 │ │仪表盘││
│                  │  │  24.5 mm │ │  18.2 mm │ │  90.0 °  │ │  ●  ││
│                  │  │  监视    │ │  监视    │ │  监视    │ │ 45° ││
│                  │  │  点动    │ │  点动    │ │  点动    │ │点动 ││
│                  │  │  定位    │ │  定位    │ │  定位    │ │定位 ││
│                  │  └──────────┘ └──────────┘ └──────────┘ └────┘│
│                  │  ┌─ PID 实时曲线 ─────────────────────────────┐│
│                  │  │  recharts 折线图，误差/输出 随时间变化      ││
│                  │  └────────────────────────────────────────────┘│
└─────────────────┴──────────────────────────────────────────────────┘
```

#### 关键设计点
- **Profile 侧栏（ProfileSidebar）**：列出所有运动控制器 Profile，状态点 + 名称 + [新建][配置] 按钮。选中 ID 由 motionStore.selectedId 统一管理，使 Dashboard 立即同步。
- **主面板头部**：名称 + 型号 Tag + 状态点（已连接/未连接/已急停）+ 按钮组（连接/断开/停止/急停）。
- **4 轴卡片（AxisCard）**：仅显示 `enabled=true` 的轴，每轴 span=6 一行排开。每张卡片包含：
  - 头部：轴名 + 状态胶囊（运动中/到位/已回零）
  - 位置读数：**旋转轴（ROTARY）** 左侧嵌入 AngleGauge 圆形仪表盘（80×80 SVG，360° 刻度环 + 当前角度指针 + 同色辉光），右侧 22px 数字；**直线轴（LINEAR）** 仅居中显示 24px 数字。
  - 监视区：负向/正向限位指示灯（霓虹红 + 同色辉光）+ 归零 + 停止按钮
  - 点动区：步进 InputNumber + 前进/后退按钮（按步长 moveBy，限位触发时禁用对应方向）
  - 定位区：目标位置 InputNumber + [移动到] 按钮（含限位校验，超限红色警告）
- **AngleGauge**：自绘 SVG 圆形仪表盘，0/90/180/270 四主刻度，霓虹青（#00C8FF）指针随主题切换。
- **PID 实时曲线（PidLiveChart）**：recharts 折线图，显示误差 e 与输出 u 随时间变化。
- **错误提示**：顶部 Alert 显示 store.error（closable）；急停/控制器错误状态有专属 Alert 横幅。
- **配置弹窗（MotionControllerConfigDialog）**：BasicInfoTab + AxesConfigTab，支持新建/编辑 Profile，含连接参数与各轴详细配置。
- 对应需求：FR-MOT-01~06。

### 4.4 历史记录页 `/history`
- 顶部筛选条：时间区间、DUT SN、测试人、是否合格。
- 表格列：任务编号、测试名称、测试人、DUT SN、开始时间、状态、合格结论、操作（[详情] [重新导出] [删除]）。
- 状态 Tag 颜色统一使用 antd 语义色：`success` / `processing` / `warning` / `error` / `default`，与全局状态色规范一致。
- 合格结论 Tag：`success` / `error`。
- 详情视图：展开行内显示点位表 + 偏差图。
- 对应需求：FR-HIS-01~03。

### 4.5 事件日志页 `/events`
- 表格列：时间戳、来源模块、等级（trace/info/warn/error）、消息、详情 JSON（可展开）。
- 顶部筛选：时间区间、来源、等级。
- 支持导出为 CSV。
- 对应需求：FR-EXC-05。

### 4.6 系统设置页 `/settings`

左侧分类菜单 + 右侧当前分类表单（Col span=6 + Col span=18）。

```
┌──────────────────┬─────────────────────────────────────────────────┐
│  系统设置         │  [稳态判定]  [保存设置] [恢复默认]               │
│  以下参数影响...  │  ──────────────────────────────────────────────│
│                  │  ┌─ 稳态判定（FR-AUTO-05/06/07）────────────┐  │
│  ▸ 稳态判定      │  │  稳态容忍度 ε │ 稳态保持时长 │ 稳态超时  │  │
│   采样与判据     │  │  [m/s]        │ [s]          │ [s]       │  │
│   PID 默认参数   │  └────────────────────────────────────────────┘  │
│   运动控制       │                                                  │
│   压力校验仪     │                                                  │
└──────────────────┴─────────────────────────────────────────────────┘
```

7 个分类（左侧 antd Menu mode="inline"）：
1. **稳态判定**（stable）：稳态容忍度 ε（m/s）、稳态保持时长（s）、稳态超时（s）。对应 FR-AUTO-05/06/07。
2. **采样与判据**（sample）：采样窗口（s）、合格阈值、安装半径 r（m，TBD-03）。对应 FR-AUTO-08 / FR-RPT-01。
3. **PID 默认参数**（pid）：Kp / Ki / Kd 出厂默认值。对应 FR-PID-01。
4. **运动控制**（motion）：默认 jog 步长（°）、默认定位速度（°/s）、急停前二次确认开关。对应 FR-MOT-04。
5. **压力校验仪（CDP）**（cdp）：设备 ID、串口号、模块地址、波特率、启动时自动连接真实设备开关。修改后需重启应用生效。
6. **温湿度计**（env-sensor）：设备 ID、串口号、Modbus 从站地址（1..247）、波特率、启动时自动连接真实设备开关。修改后需重启应用生效。
7. **压力扫描阀（DAQ-P-1604）**（p1604）：设备 ID、设备 IP、TCP 端口、采样周期（ms）、压力单位、启动时自动连接真实设备开关。修改后需重启应用生效。

#### 关键设计点
- **顶部操作条始终可见**：[保存设置] + [恢复默认] 按钮放在右侧顶部 Card 中，避免用户滚到底部找按钮。
- **条件渲染**：右侧只渲染当前选中分类的 Card，避免长滚动。切换分类不重置表单（Form initialValues 只在挂载时读取一次）。
- **持久化**：settingsStore 使用 zustand persist 中间件写入 localStorage（key `w497-settings`，version 5）。CDP / 温湿度计 / 压力扫描阀字段变更时异步同步到磁盘文件 `%APPDATA%/W497/cdp-settings.json`、`env-sensor-settings.json`、`p1604-settings.json`，供后端 App.Startup 下次启动时读取。
- 对应需求：FR-AUTO-05~08、FR-PID-01、FR-MOT-04、FR-CDP-*、压力扫描阀 DAQ-P-1604。

### 4.7 压力校验仪页 `/calibrator`

CDP 模块式压力校验仪的连接、读数与操作界面。栅格布局：

```
┌──────────────────────────────────────────────────────────────────┐
│  Row 0：连接设置折叠区（CDPConnectionConfigCard，span=24）         │
│  - 串口号 / 模块地址 / 波特率 / 自动连接                            │
│  - [保存连接设置] 写盘 + 重启生效                                  │
│  - [立即连接] / [断开] 运行时切换真实/mock 驱动（无需重启）         │
├──────────────────────────────────────────────────────────────────┤
│  Row 1：错误告警横幅（仅 lastError 非空时渲染，closable）          │
├──────────────────────────────────────────────────────────────────┤
│  Row 2：设备信息卡片（CDPDeviceInfoCard，span=24）                 │
│  - 设备 ID / 连接状态 / 软件版本 / 传感器类型 / 量程 / 精度        │
├───────────────────────────────────┬──────────────────────────────┤
│  Row 3 左：测量值大数字（span=16） │  Row 3 右：操作按钮（span=8）│
│  - 实时压力 Pa（霓虹绿大字）       │  - 清零 / 取消清零 /        │
│  - 单位 / 原始读数                 │    波特率切换               │
├───────────────────────────────────┴──────────────────────────────┤
│  Row 4：历史曲线（CDPTrendChart，span=24）                        │
│  - recharts 折线图，60s 滚动窗口，X 轴 HH:MM:SS，Y 轴 Pa          │
└──────────────────────────────────────────────────────────────────┘
```

#### 关键设计点
- **生命周期管理**：useCalibratorLifecycle hook 封装订阅 / 轮询 / 错误自动消失 / 卸载 reset 副作用。
- **设备 ID 来源**：settingsStore.cdpDeviceId，缺失时回退到默认 `cdp-1`。
- **错误告警**：顶部 Alert banner，closable，关闭时调用 `clearError`。
- **连接配置**：CDPConnectionConfigCard 折叠区，修改后写回 settingsStore 并异步同步到磁盘文件，需重启应用生效（后端 App.Startup 读取）。
- **运行时连接切换**：[立即连接] 按钮调用后端 `ConnectionService.CDPConnect`（Close 当前设备 + Register 真实 cdp 驱动；失败回退 mock 并返回错误），[断开] 调用 `CDPDisconnect`（Close + Register mock）。让用户修改串口/地址/波特率后无需重启即可生效。deviceId 用 settings.cdpDeviceId（已注册 ID），表单改 deviceId 需重启生效。
- 对应需求：FR-CDP-*。

### 4.8 温湿度计页 `/env-sensor`

HMP60/HMP110 Modbus RTU 温湿度计的连接配置、设备信息、实时读数与历史趋势界面。栅格布局：

```
┌──────────────────────────────────────────────────────────────────┐
│  Row 0：连接设置折叠区（EnvConnectionConfigCard，span=24）         │
│  - 设备 ID / 串口号 / Modbus 从站地址 / 波特率 / 启动自动连接      │
│  - [保存连接设置] 写盘 + 重启生效                                  │
│  - [立即连接] / [断开] 运行时切换真实/mock 驱动（无需重启）         │
├──────────────────────────────────────────────────────────────────┤
│  Row 1：错误告警横幅（仅 deviceStatus === 'error' 或 'disconnected'│
│         时渲染，banner 样式，不可关闭——状态恢复后自动消失）        │
├──────────────────────────────────────────────────────────────────┤
│  Row 2：设备信息卡片（EnvDeviceInfoCard，span=24）                 │
│  - 型号 HMP60/HMP110 / 通信协议 Modbus RTU / 串口号 / 从站地址    │
│  - 波特率 / 数据格式 19200 8N2 / 设备 ID / 连接状态               │
│  - 顶部 Tag：设备 ID / 状态 / 真实设备 vs 模拟数据                │
├──────────────────────────────────────────────────────────────────┤
│  Row 3：3 列测量值大数字（EnvMetricCards，span=24 内部 8+8+8）    │
│  - 温度（霓虹绿 36px）/ 相对湿度（霓虹青 36px）/ 露点（品红 36px）│
├──────────────────────────────────────────────────────────────────┤
│  Row 4：历史趋势曲线（EnvTrendChart，span=24）                    │
│  - recharts 双曲线：温度（霓虹绿）+ 湿度（霓虹青）                │
│  - 60 点滚动窗口，X 轴 HH:MM:SS，Y 轴 auto domain                │
│  - 网格 / 轴颜色随明暗主题切换                                    │
└──────────────────────────────────────────────────────────────────┘
```

#### 关键设计点
- **数据来源**：实时读数来自 `useMetricStore.snapshot`（WS `metric.update` 推送，含 `temperature` / `humidity` / `dewpoint`）。后端 `envsensor.Driver.ReadOnce` 返回 `{humidity, temperature, dewpoint}`，前端 ws.ts 已对齐映射。
- **设备状态**：从 `useDeviceStore.list` 按 `envDeviceId` 查找。无独立 Wails Service 轮询（与 CDP 不同），完全依赖 WS 推送。
- **连接配置**：`EnvConnectionConfigCard` 折叠区，字段与 SettingsPage "温湿度计" 分类一致。保存后 `settingsStore.update` 自动调用 `settingsService.saveEnvSensorConfig` 同步到 `%APPDATA%/W497/env-sensor-settings.json`，后端 App.Startup 下次启动读取。
- **运行时连接切换**：[立即连接] 按钮调用后端 `ConnectionService.EnvSensorConnect`（Close 当前设备 + Register 真实 env_sensor 驱动；失败回退 mock 并返回错误），[断开] 调用 `EnvSensorDisconnect`（Close + Register mock）。让用户修改串口/从站/波特率后无需重启即可生效。deviceId 用 settings.envDeviceId（已注册 ID），表单改 deviceId 需重启生效。
- **错误告警**：派生自设备状态——`error` 显示红色 error banner，`disconnected` 显示黄色 warning banner。无 closable，状态恢复后自动消失。
- **趋势曲线本地缓冲**：用 `useRef` 持有 60 点环形缓冲，`useEffect` 依赖 `snapshot.ts`，每个数据帧追加一个点。不污染 `metricStore.trend`（该 trend 仅追加速度类字段）。
- **单文件实现**：温湿度计为只读传感器（无 SelfTest / 清零等操作），不像 CDP 那样拆 5 个子组件，全部子组件内联在 `EnvSensorPage.tsx` 中保持紧凑。
- **设计取舍**：温湿度计数据已在 Dashboard EnvPanel 一眼概览（P/T/RH/ΔP），但独立页面提供完整连接配置 + 设备信息 + 历史趋势，与 CDP `/calibrator` 对称。Dashboard EnvPanel 保留作为概览。
- 对应需求：FR-ENV-01~05。

### 4.9 压力扫描阀页面 `/pressure-scanner`

DAQ-P-1604 压力扫描阀的连接设置、设备信息与 18 通道实时监控页面（CH1~CH16 压力 + CH17 大气压 + CH18 大气温度）。

- **连接配置**：`PressureScannerConfigCard` 折叠区复用 `PressureScannerFormFields`，字段与 SettingsPage "压力扫描阀" 分类一致；支持 UDP 广播 `psi9000` 扫描发现设备、保存连接设置（重启生效）、立即连接真实设备与切换到模拟模式（`ConnectionService.P1604Connect / P1604Disconnect`）。
- **数据来源**：`p1604Store` 通过 Wails `P1604Service` 读取 18 通道快照；支持运行时切换压力单位与全部 16 路零点校准（`h` 命令）。
- **设备状态与数据来源标签**：从 `useDeviceStore.list` 按 `settings.p1604DeviceId` 查找，区分真实设备 / 模拟数据 / 未知来源。
- 对应后端：`P1604Service`、`ConnectionService`、`p1604` 驱动包、`%APPDATA%/W497/p1604-settings.json`。

---

## 5. 交互流程

### 5.1 自动测试主流程
```
1. 用户在 /points 配置点位 → 点击「应用到测试」
   ↓
2. 跳转回 /dashboard，[F]区显示点位表预览
   ↓
3. 用户填写任务信息(测试人/DUT SN/v_target) → 点击[开始]
   ↓
4. 进度条显示当前阶段: 移动中 → 等待稳态 → 采样中 → 下一点
   ↓
5. 全部完成 → 弹窗"测试完成" → 自动生成 Excel → 跳转 /history
```

### 5.2 手动控制流程
1. 切到 [D] 区的「手动模式」开关 → PID 自动关闭。
2. 用户输入目标频率 → 点击[设置频率] → 变频器立即跟随。
3. 配合 [E] 区 jog 按钮调整角度，观察 [B] 区实时速度。
4. 调试完成切回「自动模式」，PID 重新接管。

### 5.3 异常处理流程

#### 设备掉线（FR-EXC-01）
- 右下角浮出红色 Notification「环境传感器掉线」。
- 主页对应区域红框闪烁。
- 自动暂停测试 → 变频器平稳减速到 0 Hz → 运动轴保持位置 → PID 关闭。
- 弹窗询问：「重连后继续 / 中止任务」。

#### 软件急停（FR-EXC-02）
- 全屏半透明红色遮罩。
- 中央显示「系统已急停」+ 红色复位按钮。
- 用户必须手动点击「复位」并二次确认后才能再次启动任何控制。

#### 稳态超时（FR-EXC-03 / FR-AUTO-06）
- 进度条该点标橙色「未达稳态」，自动跳过继续，不弹窗打断流程。

#### PID 失稳（FR-EXC-04）
- 右下角浮出黄色 Notification「PID 输出震荡告警」。
- 根据配置项决定是否自动暂停。

---

## 6. 组件库与技术选型

| 类别 | 选用 | 备注 |
|---|---|---|
| 基础组件 | **Ant Design 5.x** | Table/Form/Modal/Menu/Segmented/Tag/Tooltip |
| 图表 | **recharts** | 折线图（速度趋势、PID 实时曲线）；轻量 React 原生 |
| SVG 自绘 | 原生 SVG | 圆形角度仪表盘 AngleGauge、半圆布点示意图 |
| 实时仪表盘数字 | 自封装 `<MetricCard>` | 大字号 + 单位 + 颜色编码 + 可选辉光 |
| 布局栅格 | **antd Row/Col 24 栅格** + `.dashboard-grid-row` 等高对齐 | |
| 状态管理 | **Zustand** + persist 中间件 | deviceStore / taskStore / metricStore / motionStore / cdpStore / settingsStore / themeStore |
| 路由 | **React Router v6** | 嵌套路由 |
| 主题 | `:root[data-theme]` CSS 变量 + `#root .ant-*` 覆写 | 零闪烁切换 |
| 字体 | **IBM Plex Sans** (正文) + **IBM Plex Mono** (数字/代码) | 通过 `--font-sans` / `--font-mono` CSS 变量统一引用 |
| 图标 | **@ant-design/icons** | 统一线性风格 |
| 桌面壳 | **Wails v3** (alpha.95) | Bindings 自动生成 + EventsOn 双向调用 |
| 构建 | **Vite 5** + TypeScript strict | `npm run typecheck` + `npm run build` |

### 前端目录结构

```
frontend/src/
├── app/              # 应用入口、路由、主题、ErrorBoundary
├── shared/           # 通用组件 (MetricCard/GlobalEStopButton/...)
│   └── types/        # 与 Go 后端 JSON 对齐的 TS 类型 (motion/cdp)
├── features/         # 按功能切分
│   ├── dashboard/    # 主仪表盘 + panels/ 子目录（6 个分区面板）
│   ├── devices/      # 设备管理
│   ├── points/       # 布点画面
│   ├── motion/       # 运动控制 (AxisCard/AngleGauge/ProfileSidebar/...)
│   ├── cdp/          # 压力校验仪
│   ├── envSensor/    # 温湿度计
│   ├── history/      # 历史记录
│   ├── events/       # 事件日志
│   └── settings/     # 系统设置
├── stores/           # Zustand stores
├── services/         # Wails 绑定 + WebSocket 客户端
└── theme/            # colors.ts (semantic/chartColors/statusColors + withAlpha)
```

---

## 7. 视觉设计规范（Cold Data Monitoring）

### 7.1 配色方案

CSS 变量体系，全部以 `var(--*)` 引用。深色为默认/主力主题，浅色为自适应变体（霓虹色降饱和）。

| CSS 变量 | 深色 | 浅色 | 用途 |
|---|---|---|---|
| `--bg-page` | `#06080e` | `#f4f6fa` | 应用背景 |
| `--bg-surface` | `#0c1018` | `#ffffff` | 卡片背景 |
| `--bg-muted` | `#111722` | `#f0f2f5` | 输入框/表头底 |
| `--bg-hover` | `#151d2b` | `#e8ecf1` | 悬停态 |
| `--fg-primary` | `#d0d8e8` | `#1a2332` | 一级文字 |
| `--fg-secondary` | `#6b7a94` | `#5c6b80` | 二级文字 |
| `--fg-tertiary` | `#3d4a5e` | `#9ca8b8` | 三级文字 / label |
| `--border-subtle` | `#151d2b` | `#e8ecf2` | 分隔线 |
| `--border-strong` | `#1e2a3c` | `#d0d6e0` | 输入框/卡片边 |
| `--color-primary` | `#00e5a0` | `#00b37e` | 主色（霓虹绿） |
| `--color-accent` | `#00c8ff` | `#0096c7` | 强调色（霓虹青） |
| `--color-magenta` | `#ff2d7b` | `#e0245e` | 待测设备色 |
| `--color-safe` | `#00e5a0` | `#00b37e` | 成功/在线 |
| `--color-warning` | `#ffb800` | `#c68a00` | 警告 |
| `--color-danger` | `#ff3355` | `#e0245e` | 错误/急停/超差 |
| `--color-muted` | `#6b7a94` | `#8a96a8` | 中性 |

图表系列色（明暗一致，霓虹在浅底上也清晰）：`--chart-target` `#ffb800`（琥珀）/ `--chart-calc` `#00e5a0`（霓虹绿）/ `--chart-dut` `#ff2d7b`（品红）。

### 7.2 字号规范

| 用途 | 字号 | 字重 | 字体 |
|---|---|---|---|
| 主页速度大字（v_calc 等） | 36px | 600 | IBM Plex Mono |
| 二级数据（频率/电流/输出） | 26px | 600 | IBM Plex Mono |
| 运动当前角度 | 30px | 600 | IBM Plex Mono |
| 旋转轴位置读数 | 22px | 700 | IBM Plex Mono |
| 卡片标题 | 12px | 500 | IBM Plex Sans |
| 正文 | 13px | 400 | IBM Plex Sans |
| 辅助文字 / label | 10–11px | 500 | IBM Plex Sans（label 大写字母间距 0.1em） |

### 7.3 间距规范
- 卡片内边距：12px 14px（Card body）/ 0 14px（Card head）。
- 卡片之间间距：12px（栅格 gutter [12, 12]）。
- 按钮组间距：4–8px。

### 7.4 圆角与阴影
- 卡片圆角：3px（`--radius-card`）。
- 按钮 / 输入框圆角：3px（`--radius-control`）。
- 状态药丸圆角：999px（`--radius-pill`）。
- 卡片阴影：`0 0 0 1px var(--border-subtle)`（细边框替代传统阴影，更工业感）。
- 悬停抬升：`0 10px 28px rgba(0,0,0,0.5), 0 0 0 1px var(--border-strong)`。
- 霓虹辉光：primary `0 0 12px rgba(0,229,160,0.45)` / danger `0 0 16px rgba(255,51,85,0.55)` / warning `0 0 12px rgba(255,184,0,0.45)`。

### 7.5 状态灯规范
- 状态药丸：内嵌 7×7 圆点，live 状态 1.6s 呼吸动画（`w497-pulse` keyframes）。
- 限位指示灯：8×8 圆点，触发时霓虹红 + 同色辉光，未触发时 `var(--border-strong)` 中性灰。
- 设备汇总状态：绿/黄/红/灰四态，药丸颜色 + 状态点辉光联动。

### 7.6 减少动效
- 通过 `@media (prefers-reduced-motion: reduce)` 尊重用户系统偏好，将所有动画/过渡时长压到 0.001ms。

---

## 8. 需求映射对照表

| 需求编号 | UI 实现位置 |
|---|---|
| FR-ENV-01/02/04 | 主页 [A] EnvPanel + `/env-sensor` 实时读数与历史趋势 |
| FR-DYN-01~04 | 主页 [B] VelocityPanel（[C] 差压与位移区已合并到 [A]/[B]） |
| FR-INV-01~07 | 主页 [D] InverterPanel（模式切换 + 输出%） |
| FR-DUT-01~04 | 主页 [B] v_dut 显示 |
| FR-PID-01~06 | 主页 [C] PidPanel + `/settings` PID 默认参数 |
| FR-MOT-01~06 | 主页 [E] MotionSummaryPanel + `/motion` AxisCard/AngleGauge + `/settings` 运动控制 |
| FR-AUTO-01~10 | 主页 [F] TaskFormPanel + ScanPointsGrid + `/points` |
| FR-DB-01~04 | `/history` |
| FR-RPT-01~03 | 任务完成自动 + `/history` 重新导出 |
| FR-EXC-01~05 | 全局悬浮 GlobalEStopButton + Modal 复位 + `/events` |
| FR-SYS-01~03 | 顶栏 TopBar |
| FR-HIS-01~03 | `/history` |
| FR-USR-01/02 | 主页 [F] 任务信息表单 |
| FR-CDP-* | `/calibrator` + `/settings` CDP 配置 |

---

## 9. 待评审点

1. 主页 [B] 实时速度核心区的 3 个大字号是否需要再额外加单位换算（如 km/h）？
2. 历史记录页是否需要按月份归档归并以减少列表长度？
3. 全局急停按钮的位置是否需要可配置（部分用户偏好左下角）？
4. 布点模板是否需要导入 CSV？（当前设计为不支持）
5. DevicesPage 是否需要扩展为"列表 + 详情抽屉"形态以支持单设备连接配置 / 原始数据调试？后端 `DeviceService` 需相应补 Connect/Disconnect/ReadRaw 接口。
6. InverterPanel 是否需要追加 [启动][停止] 按钮 + 目标频率输入？后端 `IDevice.Write({set_freq|stop})` 已支持，UI 改动小。

---

## 10. 后续步骤

v1.1 已与当前实现对齐，建议按以下方向继续推进：

1. **待评审点决策**：就 §9 中 6 个待评审点逐项给出决策，确需扩展的进入迭代排期。
2. ** DevicesPage 扩展（如决策落地）**：后端补 Connect/Disconnect/ReadRaw 接口，前端补详情抽屉 UI。
3. **性能优化**：1000Hz 采集场景下 WebSocket 推送频率与前端重渲染策略（已用 Zustand selector 精细订阅，可进一步分片）。
4. **测试覆盖**：补全 DashboardPage / MotionPage / SettingsPage 等关键页面的单元测试与 e2e 测试。

---

**文档结束**
v1.1 与当前实现完全对齐，可作为后续迭代的基线。
