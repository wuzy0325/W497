// Package main 是 W497 桌面应用的 Wails v3 入口。
//
// 启动顺序：
//  1. 解析数据目录与配置
//  2. 构造 App 容器并执行 Startup（初始化日志/总线/DB/设备）
//  3. 启动 WebSocket Hub，得到端口号
//  4. 构造 Wails v3 Application，注册 DeviceService / TestService
//  5. 通过 Flags 把 WS 端口暴露给前端
//  6. 应用启动事件循环
package main

import (
	"context"
	"embed"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"w497/desktop-wails/adapters/inbound/wails"
	"w497/desktop-wails/adapters/inbound/wsx"
	"w497/desktop-wails/ports"
)

// 嵌入前端构建产物，由 Wails 在打包时静态提供。
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 1) 确定数据目录与数据库路径
	dbPath := defaultDBPath()

	// 2) 构造并启动业务容器
	app := wails.NewApp(dbPath)
	if err := app.Startup(context.Background()); err != nil {
		// 启动失败属于不可恢复错误，直接终止进程
		application.Fatal("App Startup 失败: %v", err)
	}

	// 3) 启动 WebSocket Hub
	hub := wsx.NewHub(app.EventBus(), app.Logger())
	wsPort, err := hub.Start(context.Background())
	if err != nil {
		application.Fatal("WebSocket Hub 启动失败: %v", err)
	}
	app.Logger().Info("WebSocket 端口已分配", ports.F("port", wsPort))

	// 4) 构造 Wails v3 应用
	wails := application.New(application.Options{
		Name:        "W497 工业测试与控制中心",
		Description: "面向风速/皮托管校准类应用的工业测试与控制中心系统",
		LogLevel:    slog.LevelInfo,
		Services: []application.Service{
			application.NewService(app.DeviceService),
			application.NewService(app.TestService),
			application.NewService(app.ReportService),
			application.NewService(app.EventService),
			// 运动控制器服务：暴露 MotionManager 的连接/Profile/命令等能力给前端
			application.NewService(app.MotionService),
			// CDP 压力校验仪服务：暴露清零/取消清零/读取测量值等能力给前端
			application.NewService(app.CDPService),
			// 压力扫描阀（DAQ-P-1604）服务：暴露 18 通道快照/零点校准/单位切换/设备发现给前端
			application.NewService(app.P1604Service),
			// 设置服务：前后端共享 CDP / 温湿度计 / 压力扫描阀配置（前端写文件 → 后端启动读取）
			application.NewService(app.SettingsService),
			// 连接服务：运行时切换 CDP / 温湿度计 / 压力扫描阀真实/mock 驱动（无需重启应用）
			application.NewService(app.ConnectionService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		// 将 WS 端口透传给前端（通过 wails.Flags）
		Flags: map[string]any{
			"wsPort":     wsPort,
			"appVersion": "0.1.0",
		},
		OnShutdown: func() {
			hub.Stop()
			app.Shutdown()
		},
	})

	// 5) 创建主窗口
	wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "W497 工业测试与控制中心",
		Width:  1920,
		Height: 1080,
		URL:    "/",
	})

	// 6) 阻塞运行
	if err := wails.Run(); err != nil {
		os.Stderr.WriteString("Wails 运行异常: " + err.Error() + "\n")
		os.Exit(1)
	}
}

// defaultDBPath 返回默认 SQLite 数据库路径：%APPDATA%/W497/data.db。
// 若 APPDATA 不可用，则回退到可执行文件同目录。
func defaultDBPath() string {
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		dir := filepath.Join(appdata, "W497")
		_ = os.MkdirAll(dir, 0o755)
		return filepath.Join(dir, "data.db")
	}
	exe, err := os.Executable()
	if err != nil {
		return "data.db"
	}
	return filepath.Join(filepath.Dir(exe), "data.db")
}
