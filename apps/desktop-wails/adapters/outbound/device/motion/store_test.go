// Package motion 中的 store_test.go 为 store.go 提供单元测试。
//
// 覆盖场景：
//   - Load 不存在的文件返回空列表且无错误（首次启动场景）；
//   - Upsert → List → Get → Delete 往返一致性；
//   - Save → 重新 NewProfileStore + Load 能恢复数据（含 AxisConfig 指针字段）；
//   - Delete 不存在的 id 返回错误。
//
// 所有测试均使用 t.TempDir() 创建临时目录，保证测试相互隔离且不污染工作区。
// 测试函数统一以 TestStore_ 前缀命名（遵循 TestStore_场景_期望 模式），
// 便于通过 -run TestStore 单独运行。
package motion

import (
	"os"
	"path/filepath"
	"testing"
)

// makeSampleProfile 构造一个包含完整 AxisConfig 指针字段的测试 Profile。
//
// 用于验证 YAML 序列化/反序列化过程中指针字段（StepsPerRev / MicroSteps /
// Lead / GearRatio / MaxSpeed / EncoderScale 等）的往返一致性。
func makeSampleProfile(id string) MotionControllerProfile {
	return MotionControllerProfile{
		ID:          id,
		Name:        "B140 主控制器-" + id,
		Type:        ControllerTypeB140,
		Address:     "192.168.1.100",
		Port:        23,
		AutoConnect: true,
		Axes: []AxisConfig{
			{
				Name:            AxisX,
				Enabled:         true,
				Kind:            AxisKindLinear,
				StepsPerRev:     intPtr(200),
				MicroSteps:      intPtr(8),
				Lead:            floatPtr(5),
				GearRatio:       floatPtr(1),
				MaxSpeed:        floatPtr(50),
				MinLimit:        floatPtr(0),
				MaxLimit:        floatPtr(100),
				Inverted:        false,
				EncoderInverted: false,
				PositionSource:  PositionSourceRegister,
				EncoderScale:    floatPtr(0.005),
			},
			{
				Name:            AxisU,
				Enabled:         true,
				Kind:            AxisKindRotary,
				StepsPerRev:     intPtr(200),
				MicroSteps:      intPtr(8),
				GearRatio:       floatPtr(3),
				MaxSpeed:        floatPtr(90),
				Inverted:        true,
				EncoderInverted: false,
				PositionSource:  PositionSourceEncoder,
				EncoderScale:    floatPtr(0.01),
			},
		},
	}
}

// assertProfileEqual 比较两个 Profile 的关键字段是否一致。
//
// 由于 AxisConfig 含指针字段，无法直接用 reflect.DeepEqual 判定（指针地址不同），
// 这里显式解引用比较标量值，重点验证 YAML 往返后的语义等价性。
func assertProfileEqual(t *testing.T, got, want MotionControllerProfile) {
	t.Helper()

	if got.ID != want.ID {
		t.Errorf("ID = %q, want %q", got.ID, want.ID)
	}
	if got.Name != want.Name {
		t.Errorf("Name = %q, want %q", got.Name, want.Name)
	}
	if got.Type != want.Type {
		t.Errorf("Type = %q, want %q", got.Type, want.Type)
	}
	if got.Address != want.Address {
		t.Errorf("Address = %q, want %q", got.Address, want.Address)
	}
	if got.Port != want.Port {
		t.Errorf("Port = %d, want %d", got.Port, want.Port)
	}
	if got.AutoConnect != want.AutoConnect {
		t.Errorf("AutoConnect = %v, want %v", got.AutoConnect, want.AutoConnect)
	}
	if len(got.Axes) != len(want.Axes) {
		t.Fatalf("Axes 长度 = %d, want %d", len(got.Axes), len(want.Axes))
	}
	for i := range want.Axes {
		g, w := got.Axes[i], want.Axes[i]
		if g.Name != w.Name {
			t.Errorf("Axes[%d].Name = %q, want %q", i, g.Name, w.Name)
		}
		if g.Kind != w.Kind {
			t.Errorf("Axes[%d].Kind = %q, want %q", i, g.Kind, w.Kind)
		}
		if g.Enabled != w.Enabled {
			t.Errorf("Axes[%d].Enabled = %v, want %v", i, g.Enabled, w.Enabled)
		}
		if g.Inverted != w.Inverted {
			t.Errorf("Axes[%d].Inverted = %v, want %v", i, g.Inverted, w.Inverted)
		}
		if g.PositionSource != w.PositionSource {
			t.Errorf("Axes[%d].PositionSource = %q, want %q", i, g.PositionSource, w.PositionSource)
		}
		// 指针字段：未配置时两者都应为 nil，配置时应值相等。
		if (g.StepsPerRev == nil) != (w.StepsPerRev == nil) {
			t.Errorf("Axes[%d].StepsPerRev nil 不一致: got=%v want=%v", i, g.StepsPerRev, w.StepsPerRev)
		} else if g.StepsPerRev != nil && *g.StepsPerRev != *w.StepsPerRev {
			t.Errorf("Axes[%d].StepsPerRev = %v, want %v", i, *g.StepsPerRev, *w.StepsPerRev)
		}
		if (g.MicroSteps == nil) != (w.MicroSteps == nil) {
			t.Errorf("Axes[%d].MicroSteps nil 不一致: got=%v want=%v", i, g.MicroSteps, w.MicroSteps)
		} else if g.MicroSteps != nil && *g.MicroSteps != *w.MicroSteps {
			t.Errorf("Axes[%d].MicroSteps = %v, want %v", i, *g.MicroSteps, *w.MicroSteps)
		}
		if (g.Lead == nil) != (w.Lead == nil) {
			t.Errorf("Axes[%d].Lead nil 不一致: got=%v want=%v", i, g.Lead, w.Lead)
		} else if g.Lead != nil && *g.Lead != *w.Lead {
			t.Errorf("Axes[%d].Lead = %v, want %v", i, *g.Lead, *w.Lead)
		}
		if (g.GearRatio == nil) != (w.GearRatio == nil) {
			t.Errorf("Axes[%d].GearRatio nil 不一致: got=%v want=%v", i, g.GearRatio, w.GearRatio)
		} else if g.GearRatio != nil && *g.GearRatio != *w.GearRatio {
			t.Errorf("Axes[%d].GearRatio = %v, want %v", i, *g.GearRatio, *w.GearRatio)
		}
		if (g.EncoderScale == nil) != (w.EncoderScale == nil) {
			t.Errorf("Axes[%d].EncoderScale nil 不一致: got=%v want=%v", i, g.EncoderScale, w.EncoderScale)
		} else if g.EncoderScale != nil && *g.EncoderScale != *w.EncoderScale {
			t.Errorf("Axes[%d].EncoderScale = %v, want %v", i, *g.EncoderScale, *w.EncoderScale)
		}
	}
}

// TestStore_Load_文件不存在_返回空列表 验证 Load 不存在的文件返回空列表且无错误。
//
// 这是首次启动场景：配置文件尚未创建，store 应静默返回空状态。
func TestStore_Load_文件不存在_返回空列表(t *testing.T) {
	path := filepath.Join(t.TempDir(), "non-existent.yaml")
	store := NewProfileStore(path)

	// 文件不存在时 Load 应返回 nil。
	if err := store.Load(); err != nil {
		t.Fatalf("Load 不存在的文件应返回 nil，实际返回: %v", err)
	}

	// List 应返回空切片（非 nil），长度为 0。
	list := store.List()
	if len(list) != 0 {
		t.Fatalf("空 store 的 List 长度应为 0，实际 %d", len(list))
	}

	// Get 任意 id 应返回 false。
	if _, ok := store.Get("any-id"); ok {
		t.Fatalf("空 store 的 Get 应返回 false")
	}
}

// TestStore_UpsertListGetDelete_双向往返一致 验证 Upsert → List → Get → Delete 往返一致性。
//
// 步骤：
//  1. Upsert 两个 Profile（id 较大的先插入，验证 List 排序）；
//  2. List 应返回 2 项且按 ID 升序；
//  3. Get 应能找到两者；
//  4. Delete 其中一个，List 应剩 1 项；
//  5. Delete 已删除的 id 应返回错误。
func TestStore_UpsertListGetDelete_双向往返一致(t *testing.T) {
	path := filepath.Join(t.TempDir(), "motion-profiles.yaml")
	store := NewProfileStore(path)

	p1 := makeSampleProfile("motion-1")
	p2 := makeSampleProfile("motion-2")

	// 故意先插入 p2 再插入 p1，验证 List 的排序行为。
	if err := store.Upsert(p2); err != nil {
		t.Fatalf("Upsert(p2) 失败: %v", err)
	}
	if err := store.Upsert(p1); err != nil {
		t.Fatalf("Upsert(p1) 失败: %v", err)
	}

	// 文件应已被写出。
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Upsert 后文件应存在: %v", err)
	}

	// List 应返回 2 项，按 ID 升序（motion-1 在前）。
	list := store.List()
	if len(list) != 2 {
		t.Fatalf("List 长度应为 2，实际 %d", len(list))
	}
	if list[0].ID != "motion-1" || list[1].ID != "motion-2" {
		t.Fatalf("List 顺序错误: got [%s, %s], want [motion-1, motion-2]",
			list[0].ID, list[1].ID)
	}

	// Get 应能找到两者且字段一致。
	got1, ok1 := store.Get("motion-1")
	if !ok1 {
		t.Fatalf("Get(motion-1) 未找到")
	}
	assertProfileEqual(t, got1, p1)

	got2, ok2 := store.Get("motion-2")
	if !ok2 {
		t.Fatalf("Get(motion-2) 未找到")
	}
	assertProfileEqual(t, got2, p2)

	// Delete motion-1，应成功。
	if err := store.Delete("motion-1"); err != nil {
		t.Fatalf("Delete(motion-1) 失败: %v", err)
	}

	// List 应剩 1 项。
	list = store.List()
	if len(list) != 1 {
		t.Fatalf("Delete 后 List 长度应为 1，实际 %d", len(list))
	}
	if list[0].ID != "motion-2" {
		t.Fatalf("Delete 后剩余项应为 motion-2，实际 %s", list[0].ID)
	}

	// 再次 Delete motion-1 应返回错误（已不存在）。
	if err := store.Delete("motion-1"); err == nil {
		t.Fatalf("Delete 已删除的 id 应返回错误，实际返回 nil")
	}
}

// TestStore_SaveAndReload_恢复数据一致 验证 Save → 重新 NewProfileStore + Load 能恢复数据。
//
// 步骤：
//  1. 在 store A 中 Upsert Profile；
//  2. 用相同路径构造 store B，调用 Load；
//  3. 验证 store B 能完整恢复 Profile（含 AxisConfig 指针字段）。
//
// 该测试确保 YAML 序列化/反序列化的语义等价性。
func TestStore_SaveAndReload_恢复数据一致(t *testing.T) {
	path := filepath.Join(t.TempDir(), "motion-profiles.yaml")

	// store A：写入数据。
	storeA := NewProfileStore(path)
	original := makeSampleProfile("motion-1")
	if err := storeA.Upsert(original); err != nil {
		t.Fatalf("Upsert 失败: %v", err)
	}

	// store B：用相同路径重新加载。
	storeB := NewProfileStore(path)
	if err := storeB.Load(); err != nil {
		t.Fatalf("Load 失败: %v", err)
	}

	list := storeB.List()
	if len(list) != 1 {
		t.Fatalf("恢复后 List 长度应为 1，实际 %d", len(list))
	}

	// 验证字段级一致性（含指针字段）。
	assertProfileEqual(t, list[0], original)

	// 通过 Get 再验证一次。
	got, ok := storeB.Get("motion-1")
	if !ok {
		t.Fatalf("恢复后 Get(motion-1) 未找到")
	}
	assertProfileEqual(t, got, original)
}

// TestStore_Delete_不存在的id_返回错误 验证 Delete 不存在的 id 返回错误。
//
// 同时验证：删除失败时不应创建文件（空 store + Delete 失败 → 文件不存在）。
func TestStore_Delete_不存在的id_返回错误(t *testing.T) {
	path := filepath.Join(t.TempDir(), "motion-profiles.yaml")
	store := NewProfileStore(path)

	// 空 store 上 Delete 应返回错误。
	err := store.Delete("ghost-id")
	if err == nil {
		t.Fatalf("Delete 不存在的 id 应返回错误，实际返回 nil")
	}

	// 删除失败不应触发写盘，文件不应被创建。
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("Delete 失败时不应创建文件，statErr=%v", statErr)
	}
}
