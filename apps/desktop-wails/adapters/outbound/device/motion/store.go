// Package motion 中的 store.go 提供运动控制器 Profile 的 YAML 持久化存储。
//
// 功能概述：
//   - 从 YAML 文件加载 MotionControllerProfile 列表；
//   - 将内存中的 Profile 列表序列化写回 YAML 文件；
//   - 维护基于 map[string]MotionControllerProfile 的内存索引，支持按 ID 高效查找；
//   - 通过 sync.RWMutex 保护并发访问：写操作（Load / Save / Upsert / Delete）
//     持写锁，读操作（List / Get）持读锁，满足多线程安全要求。
//
// YAML 文件顶层结构示例：
//
//	profiles:
//	  - id: "motion-1"
//	    name: "B140 主控制器"
//	    type: "B140-MC"
//	    address: "192.168.1.100"
//	    port: 23
//	    auto_connect: true
//	    axes:
//	      - name: "X"
//	        enabled: true
//	        kind: "ROTARY"
//	        ...
//
// 设计说明：
//   - 顶层使用 wrapper 结构（profileFileYAML）而非直接序列化数组，便于后续
//     扩展文件级元数据字段（如版本号、最后修改时间等）；
//   - 内存中以 map 索引便于 O(1) 查找，序列化时转为数组并按 ID 排序以保证
//     输出稳定、可读、可对比；
//   - path 由调用方传入（典型值为 %APPDATA%/W497/motion-profiles.yaml），
//     store 本身不关心具体位置，便于测试与跨平台部署。
package motion

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"gopkg.in/yaml.v3"
)

// profileFileYAML 描述 YAML 文件的顶层结构。
//
// 仅包含 profiles 列表字段；保留为独立结构便于后续扩展文件级元数据。
type profileFileYAML struct {
	// Profiles 运动控制器配置档案列表。
	Profiles []MotionControllerProfile `yaml:"profiles"`
}

// ProfileStore 运动控制器 Profile 的 YAML 文件存储。
//
// 内部以 map[string]MotionControllerProfile 维护按 ID 索引的内存副本，
// 所有公开方法均通过 sync.RWMutex 保护并发访问，可在多线程环境下安全使用。
type ProfileStore struct {
	// path YAML 文件路径，由调用方传入。
	path string
	// mu 读写锁，保护 profiles 字段。
	mu sync.RWMutex
	// profiles 按 ID 索引的内存副本。
	profiles map[string]MotionControllerProfile
}

// NewProfileStore 创建一个 ProfileStore。
//
// 仅记录路径并初始化空的内存索引，不立即加载文件；调用方应在使用前
// 显式调用 Load() 读取已有数据。path 由调用方传入
// （典型值为 %APPDATA%/W497/motion-profiles.yaml）。
func NewProfileStore(path string) *ProfileStore {
	return &ProfileStore{
		path:     path,
		profiles: make(map[string]MotionControllerProfile),
	}
}

// Path 返回存储文件的路径（用于日志、调试、外部配置管理）。
func (s *ProfileStore) Path() string {
	return s.path
}

// Load 从 YAML 文件加载 Profile 列表到内存。
//
// 行为约定：
//   - 文件不存在时返回 nil（视为空列表，不视为错误），便于首次启动场景；
//   - 文件存在但内容为空时，清空内存索引并返回 nil；
//   - 读取或解析失败时返回错误，内存索引保持不变。
//
// 该方法持写锁，因为会重建内存索引。
func (s *ProfileStore) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		// 文件不存在视为空列表，不报错（首次启动场景）。
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("motion: 读取 Profile 文件失败: %w", err)
	}

	var file profileFileYAML
	// 仅当文件非空时解析，避免空文件触发 yaml 解析告警。
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &file); err != nil {
			return fmt.Errorf("motion: 解析 Profile YAML 失败: %w", err)
		}
	}

	// 重建内存索引（覆盖已有内容），后续同 ID 项覆盖前者。
	s.profiles = make(map[string]MotionControllerProfile, len(file.Profiles))
	for _, p := range file.Profiles {
		s.profiles[p.ID] = p
	}
	return nil
}

// Save 将内存中的 Profile 列表序列化为 YAML 并写入文件。
//
// 行为约定：
//   - 将 map 转为数组并按 ID 升序排序，保证输出稳定可对比；
//   - 使用 yaml.Marshal 序列化，os.WriteFile 写盘，文件权限 0644；
//   - 若文件所在目录不存在，自动创建（os.MkdirAll，权限 0755）。
//
// 该方法持写锁。Upsert / Delete 在持锁状态下通过 saveLocked 复用本方法的
// 序列化逻辑，避免重复加锁导致死锁。
func (s *ProfileStore) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

// saveLocked 在已持有写锁的前提下执行序列化与写盘。
//
// 该方法不获取锁，仅供 Save / Upsert / Delete 等已持锁方法内部复用，
// 避免对非重入的 sync.RWMutex 重复加锁导致死锁。
func (s *ProfileStore) saveLocked() error {
	// 将 map 转为数组并按 ID 排序，保证输出顺序稳定。
	list := make([]MotionControllerProfile, 0, len(s.profiles))
	for _, p := range s.profiles {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].ID < list[j].ID
	})

	file := profileFileYAML{Profiles: list}
	data, err := yaml.Marshal(file)
	if err != nil {
		return fmt.Errorf("motion: 序列化 Profile YAML 失败: %w", err)
	}

	// 自动创建父目录，便于调用方直接传入尚未存在的路径。
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("motion: 创建 Profile 文件目录失败: %w", err)
		}
	}

	if err := os.WriteFile(s.path, data, 0644); err != nil {
		return fmt.Errorf("motion: 写入 Profile 文件失败: %w", err)
	}
	return nil
}

// List 返回所有 Profile，按 ID 升序排序。
//
// 返回的是切片副本，调用方修改不会影响内部状态。该方法持读锁。
func (s *ProfileStore) List() []MotionControllerProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]MotionControllerProfile, 0, len(s.profiles))
	for _, p := range s.profiles {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].ID < list[j].ID
	})
	return list
}

// Get 按 ID 查找 Profile。
//
// 找到时返回 (profile, true)；未找到时返回 (零值, false)。
// 该方法持读锁。
func (s *ProfileStore) Get(id string) (MotionControllerProfile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p, ok := s.profiles[id]
	return p, ok
}

// Upsert 插入或更新 Profile，并自动持久化到 YAML 文件。
//
// 以 profile.ID 为键：已存在则更新，不存在则插入。写盘失败时返回错误
// （但内存索引已被修改，调用方如需强一致应自行重试 Load）。
// 该方法持写锁。
func (s *ProfileStore) Upsert(profile MotionControllerProfile) error {
	s.mu.Lock()
	// 以 ID 为键写入：存在则覆盖，不存在则新增。
	s.profiles[profile.ID] = profile
	// 在持锁状态下写盘，保证内存与文件一致。
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("motion: Upsert Profile 后写盘失败 (id=%q): %w", profile.ID, err)
	}
	return nil
}

// Delete 按 ID 删除 Profile，并自动持久化到 YAML 文件。
//
// id 不存在时返回错误且不修改文件；删除成功后写盘。
// 该方法持写锁。
func (s *ProfileStore) Delete(id string) error {
	s.mu.Lock()
	if _, ok := s.profiles[id]; !ok {
		s.mu.Unlock()
		return fmt.Errorf("motion: 要删除的 Profile 不存在: id=%q", id)
	}
	delete(s.profiles, id)
	// 在持锁状态下写盘，保证内存与文件一致。
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("motion: Delete Profile 后写盘失败 (id=%q): %w", id, err)
	}
	return nil
}
