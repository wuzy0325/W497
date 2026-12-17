// Package motion 中的 usecase.go 实现 MotionManager 编排层。
//
// MotionManager 是运动控制器的应用编排层（usecase），负责：
//   - 管理多个 MotionController 实例的生命周期（创建、连接、断开、销毁）；
//   - 维护 Profile 配置（通过 ProfileStore 持久化到 YAML）；
//   - 转发上层调用（MoveTo/MoveBy/Jog/Home/Stop/EmergencyStop 等）到对应 controller；
//   - 周期性轮询所有 controller 状态，状态变化时通过 IEventBus 广播 "motion.status" 事件；
//   - 多线程安全：通过 sync.RWMutex 保护 controllers map 与 lastSnapshot。
//
// 设计原则（对应用户规则）：
//   - 规则 7：使用读写锁提高并发读性能，多 goroutine 安全；
//   - 规则 8：设备抽象层屏蔽不同型号控制器差异，提供统一接口；
//   - 规则 9：每个 controller 独立操作，互不阻塞；轮询在独立 goroutine 中进行；
//   - 规则 5/6：使用接口与类型注解，提高可维护性。
//
// 注意：本包名为 application/motion，导入 ports 包时使用显式别名 motion。
// ports.X 引用 ports 包的类型（MotionController、MotionControllerProfile 等），
// 当前包的导出标识符通过裸名访问。
// 架构修复：原本直接 import adapters/outbound/device/motion，
// 违反 Architecture-v1.md §1.3「application 禁止 import adapters」。
// 现已将核心类型上移至 ports/motion.go，application 层仅依赖 ports。
package motion

import (
	"context"
	"sync"
	"time"

	"w497/desktop-wails/ports"
	apperrors "w497/desktop-wails/shared/errors"
)

// ============================================================================
// SubTask 6.1: MotionManager 结构定义
// ============================================================================

// MotionManager 运动控制器编排层。
//
// 管理多个 MotionController 实例的生命周期与状态轮询，对上层屏蔽
// 多控制器差异，提供统一的管理接口与事件广播。
type MotionManager struct {
	// store Profile 持久化存储（接口，由 adapters 层的 YAML ProfileStore 实现）。
	store ports.ProfileStore
	// bus 事件总线，用于广播 "motion.status" 状态变化事件。
	bus ports.IEventBus
	// logger 日志记录器；可为 nil。
	logger ports.ILogger
	// mu 读写锁，保护 controllers 与 lastSnapshot 的并发访问。
	// 写锁用于 Connect/Disconnect/DeleteProfile/Shutdown；
	// 读锁用于 GetProfiles/StatusAll/MoveTo 等读操作。
	mu sync.RWMutex
	// controllers 按 Profile ID 索引的已创建控制器实例。
	controllers map[string]ports.MotionController
	// lastSnapshot 最近一次广播的状态快照，用于变化检测。
	lastSnapshot []ports.ControllerStatus
	// cancel 取消轮询 goroutine 的 CancelFunc；nil 表示未启动轮询。
	cancel context.CancelFunc
	// startOnce 确保 StartPolling 仅执行一次，避免重复调用创建多个轮询 goroutine。
	startOnce sync.Once
}

// ============================================================================
// SubTask 6.2: NewMotionManager 构造函数
// ============================================================================

// NewMotionManager 创建 MotionManager 实例。
//
// 入参：
//   - store ：Profile 持久化存储（调用方负责构造与路径管理）；
//   - bus   ：事件总线（用于广播 motion.status 事件）；
//   - logger：日志记录器（可为 nil）。
//
// 返回的 Manager 尚未加载 Profile，也未启动轮询；调用方应依次调用
// LoadProfiles() 与 StartPolling(ctx) 完成初始化。
func NewMotionManager(store ports.ProfileStore, bus ports.IEventBus, logger ports.ILogger) *MotionManager {
	return &MotionManager{
		store:       store,
		bus:         bus,
		logger:      logger,
		controllers: make(map[string]ports.MotionController),
	}
}

// ============================================================================
// SubTask 6.3: LoadProfiles 加载 Profile 并自动连接
// ============================================================================

// LoadProfiles 从 YAML 文件加载所有 Profile，并对 AutoConnect=true 的 Profile
// 异步发起连接。
//
// 行为约定：
//   - 调用 store.Load() 读取 YAML 文件；文件不存在视为空列表，不报错；
//   - 调用 store.List() 获取 Profile 列表；
//   - 对 AutoConnect=true 的 Profile，启动独立 goroutine 调用 Connect，
//     每个连接互不阻塞（用户规则 9）；
//   - 异步 Connect 失败仅记日志，不阻塞启动流程；
//   - 使用 recover 防止 goroutine panic 导致进程崩溃。
func (m *MotionManager) LoadProfiles() error {
	if m.store == nil {
		return apperrors.New("MOTION_STORE_NOT_INITIALIZED", "ProfileStore 未初始化")
	}
	if err := m.store.Load(); err != nil {
		return apperrors.New("MOTION_LOAD_FAIL", "加载 Profile 失败").Wrap(err)
	}
	profiles := m.store.List()
	for _, p := range profiles {
		if !p.AutoConnect {
			continue
		}
		// 复制循环变量，避免闭包捕获问题。
		profile := p
		go func() {
			defer func() {
				if r := recover(); r != nil {
					if m.logger != nil {
						m.logger.Error("motion: 自动连接 panic",
							ports.F("id", profile.ID), ports.F("panic", r))
					}
				}
			}()
			// 自动连接使用 10s 超时 context，避免单次连接故障阻塞过久。
			// 应用退出时主 ctx 取消，但自动连接不应被 Startup 的 ctx 直接控制
			// （Startup ctx 在应用运行期间不会取消，仅在关闭时取消）。
			connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := m.Connect(connectCtx, profile.ID); err != nil {
				if m.logger != nil {
					m.logger.Warn("motion: 自动连接失败",
						ports.F("id", profile.ID), ports.F("err", err.Error()))
				}
			}
		}()
	}
	return nil
}

// ============================================================================
// SubTask 6.4: Profile 管理（查询/新增/删除）
// ============================================================================

// GetProfiles 返回所有 Profile 列表，委托给 store.List()。
//
// 返回的是切片副本，调用方修改不影响内部状态。
func (m *MotionManager) GetProfiles() []ports.MotionControllerProfile {
	if m.store == nil {
		return nil
	}
	return m.store.List()
}

// UpsertProfile 新增或更新 Profile，并同步到已存在的 controller。
//
// 行为约定：
//   - 调用 store.Upsert 持久化 Profile 到 YAML；
//   - 若该 ID 对应的 controller 已存在（已 Connect），调用 ApplyConfig 应用新配置；
//   - 若 ApplyConfig 失败返回错误（Profile 已持久化，但配置未生效）。
func (m *MotionManager) UpsertProfile(profile ports.MotionControllerProfile) error {
	if m.store == nil {
		return apperrors.New("MOTION_STORE_NOT_INITIALIZED", "ProfileStore 未初始化")
	}
	if err := m.store.Upsert(profile); err != nil {
		return apperrors.New("MOTION_UPSERT_FAIL", "Upsert Profile 失败").Wrap(err)
	}
	// 若 controller 已存在，应用新配置
	m.mu.RLock()
	ctrl, ok := m.controllers[profile.ID]
	m.mu.RUnlock()
	if ok {
		if err := ctrl.ApplyConfig(context.Background(), profile); err != nil {
			return apperrors.New("MOTION_APPLY_CONFIG_FAIL", "ApplyConfig 失败 (id="+profile.ID+")").Wrap(err)
		}
	}
	return nil
}

// DeleteProfile 删除 Profile，并清理对应 controller。
//
// 行为约定：
//   - 若 controller 存在，先调用 Disconnect 断开连接；
//   - 从 controllers map 中删除 controller 实例；
//   - 调用 store.Delete 持久化删除到 YAML。
func (m *MotionManager) DeleteProfile(id string) error {
	if m.store == nil {
		return apperrors.New("MOTION_STORE_NOT_INITIALIZED", "ProfileStore 未初始化")
	}
	// 先在写锁下取出并删除 controller，避免长时间持锁。
	m.mu.Lock()
	ctrl, ok := m.controllers[id]
	if ok {
		delete(m.controllers, id)
	}
	m.mu.Unlock()
	if ok {
		// 在锁外调用 Disconnect，避免阻塞其他设备访问（用户规则 9）。
		// 失败时记录日志但不阻塞删除流程（Profile 已从 map 移除，资源后续 GC 自然回收）。
		if err := ctrl.Disconnect(context.Background()); err != nil && m.logger != nil {
			m.logger.Warn("motion: 删除 Profile 时 Disconnect 失败",
				ports.F("id", id), ports.F("err", err.Error()))
		}
	}
	if err := m.store.Delete(id); err != nil {
		return apperrors.New("MOTION_DELETE_FAIL", "Delete Profile 失败").Wrap(err)
	}
	return nil
}

// ============================================================================
// SubTask 6.5: Connect / Disconnect
// ============================================================================

// Connect 根据 Profile 创建对应 controller 并建立连接。
//
// 路由规则（按 profile.Type 分发）：
//   - B140-MC       ：调用 ports.B140Factory（未注册则返回错误）；
//   - SIMULATED-MC  ：调用 ports.NewSimulated（仅用于单元测试）；
//   - 其他           ：返回错误。
//
// 连接失败时清理 controller（不加入 map），避免残留未连接实例。
// 该方法持写锁以保护 controllers map。
func (m *MotionManager) Connect(ctx context.Context, id string) error {
	if m.store == nil {
		return apperrors.New("MOTION_STORE_NOT_INITIALIZED", "ProfileStore 未初始化")
	}
	profile, ok := m.store.Get(id)
	if !ok {
		return apperrors.New("MOTION_PROFILE_NOT_FOUND", "Profile 不存在: id="+id)
	}

	// 根据 Type 创建对应 controller（使用工厂变量避免循环导入）。
	var ctrl ports.MotionController
	switch profile.Type {
	case ports.ControllerTypeB140:
		if ports.B140Factory == nil {
			return apperrors.New("MOTION_FACTORY_NOT_REGISTERED", "B140Factory 未注册，无法创建 B140 控制器 (id="+id+")")
		}
		ctrl = ports.B140Factory(profile)
	case ports.ControllerTypeSimulated:
		if ports.NewSimulated != nil {
			ctrl = ports.NewSimulated(profile)
		} else {
			return apperrors.New("MOTION_FACTORY_NOT_REGISTERED", "NewSimulated 工厂未注册，无法创建模拟控制器 (id="+id+")")
		}
	default:
		return apperrors.New("MOTION_UNKNOWN_TYPE", "未知的控制器类型 "+string(profile.Type)+" (id="+id+")")
	}

	// 建立连接（在加入 map 之前，失败时不残留）。
	if err := ctrl.Connect(ctx); err != nil {
		return apperrors.New("MOTION_CONNECT_FAIL", "Connect 失败 (id="+id+")").Wrap(err)
	}

	// 加入 map（持写锁）。
	m.mu.Lock()
	m.controllers[id] = ctrl
	m.mu.Unlock()
	return nil
}

// Disconnect 断开指定控制器的连接。
//
// 注意：与 DeleteProfile 不同，Disconnect 不删除 controller 实例，
// 保留在 map 中以便后续重连；仅将 controller 状态变为未连接。
// 若 controller 不存在（未 Connect），返回错误。
func (m *MotionManager) Disconnect(ctx context.Context, id string) error {
	m.mu.RLock()
	ctrl, ok := m.controllers[id]
	m.mu.RUnlock()
	if !ok {
		return apperrors.New("MOTION_NOT_CONNECTED", "控制器未连接，无法 Disconnect (id="+id+")")
	}
	return ctrl.Disconnect(ctx)
}

// ============================================================================
// SubTask 6.6: 运动命令转发
// ============================================================================

// getController 在读锁下查找 controller，未找到返回错误（提示需先 Connect）。
func (m *MotionManager) getController(id string) (ports.MotionController, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ctrl, ok := m.controllers[id]
	if !ok {
		return nil, apperrors.New("MOTION_CTRL_NOT_FOUND", "控制器不存在，请先 Connect (id="+id+")")
	}
	return ctrl, nil
}

// MoveTo 绝对定位：将指定轴移动到目标位置（工程单位）。
func (m *MotionManager) MoveTo(ctx context.Context, id string, axis ports.AxisName, position float64) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.MoveTo(ctx, axis, position)
}

// MoveBy 相对定位：将指定轴增量移动 delta（工程单位）。
func (m *MotionManager) MoveBy(ctx context.Context, id string, axis ports.AxisName, delta float64) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.MoveBy(ctx, axis, delta)
}

// Jog 点动：以指定速度移动轴（速度符号决定方向）。
func (m *MotionManager) Jog(ctx context.Context, id string, axis ports.AxisName, velocity float64) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.Jog(ctx, axis, velocity)
}

// Home 回零：执行控制器的回零序列。
func (m *MotionManager) Home(ctx context.Context, id string, axis ports.AxisName) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.Home(ctx, axis)
}

// Stop 停止指定轴运动；axis 为空时停止所有轴。
func (m *MotionManager) Stop(ctx context.Context, id string, axis ports.AxisName) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.Stop(ctx, axis)
}

// EmergencyStop 急停：立即中止所有轴运动并禁用伺服。
func (m *MotionManager) EmergencyStop(ctx context.Context, id string) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.EmergencyStop(ctx)
}

// ResetEmergencyStop 解除急停：恢复伺服使能并重应用方向配置。
func (m *MotionManager) ResetEmergencyStop(ctx context.Context, id string) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.ResetEmergencyStop(ctx)
}

// DefinePosition 定义当前位置为指定值（设置原点偏移）。
func (m *MotionManager) DefinePosition(ctx context.Context, id string, axis ports.AxisName, position float64) error {
	ctrl, err := m.getController(id)
	if err != nil {
		return err
	}
	return ctrl.DefinePosition(ctx, axis, position)
}

// ============================================================================
// SubTask 6.7: StatusAll 状态聚合
// ============================================================================

// StatusAll 读取所有控制器的实时状态。
//
// 行为约定：
//   - 遍历 controllers map，调用每个 controller.Status(ctx)；
//   - 失败时填充 LastError 字段，并尝试复用上次成功的状态快照；
//   - 返回状态列表（顺序不保证，调用方如需排序应自行处理）。
//
// 该方法在读锁下收集 id 与 controller 引用，实际 Status 调用在锁外进行，
// 避免长时间持锁阻塞其他设备访问（用户规则 9）。
func (m *MotionManager) StatusAll(ctx context.Context) []ports.ControllerStatus {
	// 在读锁下收集 controller 引用，避免在锁外调用 Status 时被并发修改。
	m.mu.RLock()
	ids := make([]string, 0, len(m.controllers))
	ctrls := make([]ports.MotionController, 0, len(m.controllers))
	for id, ctrl := range m.controllers {
		ids = append(ids, id)
		ctrls = append(ctrls, ctrl)
	}
	m.mu.RUnlock()

	// 并行调用每个 controller.Status，避免单控制器故障拖累全局。
	// 串行调用下 N 个控制器最坏耗时 5N 秒（单次 TCP I/O 最坏 5s），
	// 远超 100ms 轮询节拍；并行后最坏耗时降为单次 I/O 时长（约 5s）。
	// 用户规则 9：每个设备实例独立 goroutine，互不阻塞。
	type resultEntry struct {
		index  int
		status ports.ControllerStatus
		err    error
	}
	results := make([]resultEntry, len(ctrls))
	var wg sync.WaitGroup
	for i, ctrl := range ctrls {
		i, ctrl := i, ctrl // 复制循环变量，避免闭包捕获问题
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, err := ctrl.Status(ctx)
			// 各 goroutine 写入 results 的不同下标，互不覆盖，无需额外加锁。
			results[i] = resultEntry{index: i, status: status, err: err}
		}()
	}
	wg.Wait()

	out := make([]ports.ControllerStatus, 0, len(results))
	for _, r := range results {
		if r.err != nil {
			// 失败时复用上次快照的轴数据并填充 LastError，
			// 但连接/急停等控制状态始终以控制器返回的快照为准，
			// 防止控制器已断开却沿用旧快照的 Connected=true。
			last := m.findLastStatus(ids[r.index])
			out = append(out, mergeStatusErrorSnapshot(last, r.status, r.err))
			continue
		}
		out = append(out, r.status)
	}
	return out
}

// mergeStatusErrorSnapshot 合并「上次成功快照」与「本次 Status 返回的错误快照」。
//
// 轴数据沿用上次成功快照，避免通信异常时位置清零抖动；
// 连接/急停状态以本次返回快照为准（即使返回零值状态也视为已断开）；
// ID/Name/Type 仅在本次快照非空时覆盖，保留上次元信息。
func mergeStatusErrorSnapshot(
	last ports.ControllerStatus,
	returned ports.ControllerStatus,
	err error,
) ports.ControllerStatus {
	if returned.ID != "" {
		last.ID = returned.ID
		last.Name = returned.Name
		last.Type = returned.Type
	}
	last.Connected = returned.Connected
	last.EmergencyStopped = returned.EmergencyStopped
	last.LastError = err.Error()
	return last
}

// findLastStatus 在 lastSnapshot 中查找指定 ID 的上次状态。
//
// 未找到时返回零值状态（仅填充 ID 字段）。该方法持读锁。
func (m *MotionManager) findLastStatus(id string) ports.ControllerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.lastSnapshot {
		if s.ID == id {
			return s
		}
	}
	return ports.ControllerStatus{ID: id}
}

// ============================================================================
// SubTask 6.8: StartPolling 状态轮询
// ============================================================================

// StartPolling 启动状态轮询 goroutine。
//
// 行为约定：
//   - 创建可取消的派生 context（基于入参 ctx），保存 cancel 到 m.cancel；
//   - 启动独立 goroutine，每 100ms 调用 StatusAll 获取所有控制器状态；
//   - 状态变化时（字段级对比，见 snapshotChanged）通过 bus.Publish 广播 "motion.status" 事件；
//   - 当 pollCtx 取消时（Shutdown 或父 ctx 取消）goroutine 退出。
//
// 注意：通过 sync.Once 保证仅执行一次；重复调用安全无副作用。
func (m *MotionManager) StartPolling(ctx context.Context) {
	m.startOnce.Do(func() {
		pollCtx, cancel := context.WithCancel(ctx)
		m.mu.Lock()
		m.cancel = cancel
		m.mu.Unlock()

		go func() {
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-pollCtx.Done():
					return
				case <-ticker.C:
					snapshot := m.StatusAll(pollCtx)
					if m.snapshotChanged(snapshot) {
						m.mu.Lock()
						m.lastSnapshot = snapshot
						m.mu.Unlock()
						if m.bus != nil {
							m.bus.Publish("motion.status", map[string]any{"controllers": snapshot})
						}
					}
				}
			}
		}()
	})
}

// snapshotChanged 通过字段级对比判断状态是否变化。
//
// 优化点：
//   - 避免 JSON 序列化的反射开销（高频路径 100ms 节拍下显著）；
//   - 比较顺序：数量 → 各控制器 connected/emergencyStopped/lastError → 各轴 position/moving/homed/posLimit/negLimit。
//
// 该方法持读锁读取 lastSnapshot。
func (m *MotionManager) snapshotChanged(snapshot []ports.ControllerStatus) bool {
	m.mu.RLock()
	last := m.lastSnapshot
	m.mu.RUnlock()
	if len(snapshot) != len(last) {
		return true
	}
	// 构建 id -> index 映射，加速查找。
	lastIdx := make(map[string]int, len(last))
	for i, s := range last {
		lastIdx[s.ID] = i
	}
	for _, cur := range snapshot {
		idx, ok := lastIdx[cur.ID]
		if !ok {
			return true
		}
		prev := last[idx]
		if prev.Connected != cur.Connected ||
			prev.EmergencyStopped != cur.EmergencyStopped ||
			prev.LastError != cur.LastError ||
			len(prev.Axes) != len(cur.Axes) {
			return true
		}
		for i := range cur.Axes {
			a, b := prev.Axes[i], cur.Axes[i]
			if a.Position != b.Position ||
				a.Moving != b.Moving ||
				a.Homed != b.Homed ||
				a.PosLimit != b.PosLimit ||
				a.NegLimit != b.NegLimit ||
				a.TargetPosition != b.TargetPosition {
				return true
			}
		}
	}
	return false
}

// ============================================================================
// SubTask 6.9: Shutdown 关闭
// ============================================================================

// Shutdown 停止轮询并断开所有控制器。
//
// 行为约定：
//   - 调用 cancel() 取消轮询 goroutine（若已启动）；
//   - 遍历所有 controllers 调用 Disconnect 断开连接；
//   - 清空 controllers map 与 cancel。
//
// 该方法在写锁下取出 controllers 副本与 cancel，实际 Disconnect 在锁外执行，
// 避免长时间持锁。Shutdown 后 Manager 可重新 LoadProfiles + StartPolling 使用。
func (m *MotionManager) Shutdown() {
	// 在写锁下取出 cancel 与 controllers 副本，并清空内部状态。
	m.mu.Lock()
	cancel := m.cancel
	m.cancel = nil
	controllers := m.controllers
	m.controllers = make(map[string]ports.MotionController)
	m.mu.Unlock()

	// 取消轮询 goroutine。
	if cancel != nil {
		cancel()
	}
	// 在锁外断开所有控制器，避免长时间持锁（用户规则 9）。
	for _, ctrl := range controllers {
		if err := ctrl.Disconnect(context.Background()); err != nil && m.logger != nil {
			m.logger.Warn("motion: Shutdown 时 Disconnect 失败", ports.F("err", err.Error()))
		}
	}
}
