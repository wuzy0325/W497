// Package motion_test 对 motion 包的 Driver 多控制器类型分发器进行单元测试。
//
// 使用外部测试包（package motion_test）而非内部测试包（package motion），
// 原因：内部测试包会形成 motion → b140 → motion 的循环导入（Go 不允许）。
// 外部测试包可以自由导入 b140 子包，通过 Driver.Controller() 访问底层控制器。
//
// 覆盖场景：
//   - New 在不同 controllerType 下创建正确的底层控制器（mock/b140/simulated）
//   - WriteOnce 各命令路由正确（move_to/estop/unknown 等）
//   - ReadOnce 字段映射符合预期（angle/target/moving/homed/posLimit/negLimit）
//   - 未知命令返回错误
package motion_test

import (
	"context"
	"testing"

	"w497/desktop-wails/adapters/outbound/device/motion"
	"w497/desktop-wails/adapters/outbound/device/motion/b140"
	"w497/desktop-wails/ports"
)

// init 在测试启动时注册 B140 工厂，使 driver 可创建 B140Controller 实例。
//
// 设计动机：motion 包不能直接 import b140 子包（循环导入），
// 因此通过 B140Factory 函数变量解耦。现在 B140Factory 已上移至 ports 包，
// 外部测试包直接赋值 ports.B140Factory 即可。
// 生产环境应由 factory.go 或 main.go 执行相同注入。
func init() {
	// 直接赋值 ports.B140Factory（而非 SetB140Factory）：
	// SetB140Factory 内部使用 sync.Once 仅生效一次，测试场景下若需重复注入会失效；
	// 测试包独立编译，init() 串行执行，直接赋值无竞态风险。
	// 注意：NewB140Controller 第二参数为 logger，测试环境传 nil 即可。
	ports.B140Factory = func(profile ports.MotionControllerProfile) ports.MotionController {
		return b140.NewB140Controller(profile, nil)
	}
}

// TestDriver_New_无controllerType_返回SimulatedController 验证 opts 为空时创建 simulated controller（视为 mock）。
//
// 期望：Controller() 返回的底层控制器为 *motion.SimulatedController 类型。
func TestDriver_New_无controllerType_返回SimulatedController(t *testing.T) {
	d := motion.New(motion.Config{Host: "127.0.0.1", Port: "502"}, nil, nil)
	if d == nil {
		t.Fatal("New 返回 nil")
	}
	c := d.Controller()
	if c == nil {
		t.Fatal("Controller() 返回 nil")
	}
	// 由于 SimulatedController 为 motion 包内导出类型，外部测试包可直接类型断言。
	if _, ok := c.(*motion.SimulatedController); !ok {
		t.Fatalf("期望 *motion.SimulatedController，实际 %T", c)
	}
}

// TestDriver_New_controllerType为b140_返回B140Controller 验证 opts 含 controllerType=b140 时创建 B140 controller。
//
// 期望：Controller() 返回的底层控制器为 *b140.B140Controller 类型。
// 前置条件：B140Factory 已在 init() 中注册。
func TestDriver_New_controllerType为b140_返回B140Controller(t *testing.T) {
	opts := map[string]string{
		"controllerType": "b140",
		"host":           "127.0.0.1",
		"port":           "23",
		"id":             "b140-1",
		"name":           "B140 测试控制器",
	}
	d := motion.New(motion.Config{Host: "127.0.0.1", Port: "23"}, opts, nil)
	c := d.Controller()
	if _, ok := c.(*b140.B140Controller); !ok {
		t.Fatalf("期望 *b140.B140Controller，实际 %T", c)
	}
}

// TestDriver_New_controllerType为simulated_返回SimulatedController 验证 opts 含 controllerType=simulated 时创建 SimulatedController。
//
// 期望：Controller() 返回的底层控制器为 *motion.SimulatedController 类型。
func TestDriver_New_controllerType为simulated_返回SimulatedController(t *testing.T) {
	opts := map[string]string{
		"controllerType": "simulated",
	}
	d := motion.New(motion.Config{}, opts, nil)
	c := d.Controller()
	if _, ok := c.(*motion.SimulatedController); !ok {
		t.Fatalf("期望 *motion.SimulatedController，实际 %T", c)
	}
}

// TestDriver_WriteOnce_MoveTo_下发成功 验证 move_to 命令正确路由到底层 controller。
//
// axis 参数编码：1=X，position=90。
// 期望：X 轴位置更新为 90。
//
// 注意：ports.Command.Params 为 map[string]float64，无法存储字符串，
// 因此 axis 用整数编码（1=X, 2=Y, 3=Z, 4=U）。
func TestDriver_WriteOnce_MoveTo_下发成功(t *testing.T) {
	opts := map[string]string{
		"controllerType": "simulated",
	}
	d := motion.New(motion.Config{}, opts, nil)
	ctx := context.Background()
	if err := d.Connect(ctx); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}
	cmd := ports.Command{
		Name:   "move_to",
		Params: map[string]float64{"axis": 1, "position": 90},
	}
	if err := d.WriteOnce(ctx, cmd); err != nil {
		t.Fatalf("WriteOnce 失败: %v", err)
	}
	status, err := d.Controller().Status(ctx)
	if err != nil {
		t.Fatalf("Status 失败: %v", err)
	}
	if len(status.Axes) == 0 {
		t.Fatal("无启用轴")
	}
	if status.Axes[0].Position != 90 {
		t.Errorf("期望位置 90，实际 %v", status.Axes[0].Position)
	}
}

// TestDriver_WriteOnce_EmergencyStop_下发成功 验证 estop 命令触发急停状态。
//
// 期望：status.EmergencyStopped == true。
func TestDriver_WriteOnce_EmergencyStop_下发成功(t *testing.T) {
	opts := map[string]string{
		"controllerType": "simulated",
	}
	d := motion.New(motion.Config{}, opts, nil)
	ctx := context.Background()
	if err := d.Connect(ctx); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}
	if err := d.WriteOnce(ctx, ports.Command{Name: "estop"}); err != nil {
		t.Fatalf("WriteOnce estop 失败: %v", err)
	}
	status, err := d.Controller().Status(ctx)
	if err != nil {
		t.Fatalf("Status 失败: %v", err)
	}
	if !status.EmergencyStopped {
		t.Error("期望 EmergencyStopped=true")
	}
}

// TestDriver_ReadOnce_默认_返回完整状态 验证 ReadOnce 返回的 Reading.Fields 包含必要字段。
//
// 流程：移动到位置 45 → 调用 ReadOnce → 检查字段。
// 期望：Fields 含 angle/target/moving/homed/posLimit/negLimit，且 angle==45；
//       DeviceID 等于 opts["id"]。
func TestDriver_ReadOnce_默认_返回完整状态(t *testing.T) {
	opts := map[string]string{
		"controllerType": "simulated",
		"id":             "motion-1",
	}
	d := motion.New(motion.Config{}, opts, nil)
	ctx := context.Background()
	if err := d.Connect(ctx); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}
	if err := d.WriteOnce(ctx, ports.Command{
		Name:   "move_to",
		Params: map[string]float64{"axis": 1, "position": 45},
	}); err != nil {
		t.Fatalf("WriteOnce move_to 失败: %v", err)
	}
	reading, err := d.ReadOnce(ctx)
	if err != nil {
		t.Fatalf("ReadOnce 失败: %v", err)
	}
	if reading.DeviceID != "motion-1" {
		t.Errorf("期望 DeviceID=motion-1，实际 %q", reading.DeviceID)
	}
	expected := []string{"angle", "target", "moving", "homed", "posLimit", "negLimit"}
	for _, k := range expected {
		if _, ok := reading.Fields[k]; !ok {
			t.Errorf("缺少字段 %q", k)
		}
	}
	if reading.Fields["angle"] != 45 {
		t.Errorf("期望 angle=45，实际 %v", reading.Fields["angle"])
	}
}

// TestDriver_WriteOnce_未知命令_返回错误 验证未知命令返回错误。
//
// 期望：WriteOnce 返回非 nil 错误。
func TestDriver_WriteOnce_未知命令_返回错误(t *testing.T) {
	opts := map[string]string{
		"controllerType": "simulated",
	}
	d := motion.New(motion.Config{}, opts, nil)
	ctx := context.Background()
	err := d.WriteOnce(ctx, ports.Command{Name: "unknown_cmd"})
	if err == nil {
		t.Fatal("期望未知命令返回错误")
	}
}
