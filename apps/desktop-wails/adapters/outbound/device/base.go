// Package device 提供 W497 系统的设备适配器实现集合。
//
// 子包：
//   - mock/        ：物理仿真驱动，无硬件状态下用于联调
//   - motion/      ：4 轴运动控制器（TCP）
//   - envsensor/   ：温湿度计（Modbus RTU）
//   - dut/         ：被测风速设备（RS232）
//   - pressure/    ：高精度压力传感器（RS232）
//
// 本包核心：
//   - Driver 接口：具体协议适配器实现入口（Connect/Disconnect/ReadOnce/WriteOnce）
//   - BaseDevice：组合 Driver，统一生命周期、读循环、状态管理
//   - Factory：根据 DeviceConfig.Driver 字段创建对应实现
//
// 设计原则：
//   - 每个设备实例独占一个读循环 goroutine（用户规则 9）
//   - 状态字段使用 atomic.Value，避免读锁竞争
//   - 读取失败不退出循环，由 DeviceManager 决策重连
package device

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"w497/desktop-wails/ports"
)

// Driver 具体协议适配器需实现的接口。
//
// 实现要求：
//   - Connect 幂等
//   - Disconnect 释放底层连接资源
//   - ReadOnce / WriteOnce 必须接受 ctx 控制超时
type Driver interface {
	Connect(ctx context.Context) error
	Disconnect() error
	ReadOnce(ctx context.Context) (ports.Reading, error)
	WriteOnce(ctx context.Context, cmd ports.Command) error
}

// BaseDevice 设备基类，组合 Driver 提供完整 IDevice 行为。
//
// 公开方法均为并发安全，符合 ports.IDevice 接口契约：
//   - Open / Close 串行
//   - Read / Write / Status / Subscribe 可并发
type BaseDevice struct {
	cfg    ports.DeviceConfig
	driver Driver
	logger ports.ILogger

	// status 当前设备状态，使用 atomic.Value 存放 ports.DeviceStatus。
	status atomic.Value

	// out 推送通道，readLoop 写入，外部 Subscribe 消费。
	out chan ports.Reading

	// stop / stopped 用于关闭 readLoop。
	stop    chan struct{}
	stopped chan struct{}

	// mu 保护 opened 与 Open/Close 的串行约束。
	mu     sync.Mutex
	opened bool
}

// NewBase 构造 BaseDevice。
func NewBase(cfg ports.DeviceConfig, drv Driver, logger ports.ILogger) *BaseDevice {
	b := &BaseDevice{
		cfg:     cfg,
		driver:  drv,
		logger:  logger,
		out:     make(chan ports.Reading, 64),
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	b.status.Store(ports.StatusDisconnected)
	return b
}

// ID 返回设备唯一 ID。
func (b *BaseDevice) ID() string { return b.cfg.ID }

// Type 返回设备类型。
func (b *BaseDevice) Type() ports.DeviceType { return b.cfg.Type }

// Status 返回当前设备状态。
func (b *BaseDevice) Status() ports.DeviceStatus {
	return b.status.Load().(ports.DeviceStatus)
}

// Subscribe 返回推送通道。
func (b *BaseDevice) Subscribe() <-chan ports.Reading { return b.out }

// RawDriver 返回底层具体驱动实例。
//
// 用于上层 Service 做类型断言调用协议级方法（如 CDP 的 ReadRange / ReadSoftwareVersion），
// 这些方法不属于 device.Driver 通用接口但属于具体协议的能力。
//
// 调用方需自行做类型断言与 nil 检查。
func (b *BaseDevice) RawDriver() Driver { return b.driver }

// Open 连接设备并启动读循环。支持从关闭状态重新打开。
func (b *BaseDevice) Open(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.opened {
		return nil
	}
	// 从关闭状态重新打开时，重建生命周期通道。
	// readLoop 通过参数捕获本次通道引用，避免 Open 重建字段后旧 readLoop 读到新通道导致无法退出。
	stop := make(chan struct{})
	stopped := make(chan struct{})
	b.stop = stop
	b.stopped = stopped
	b.status.Store(ports.StatusConnecting)
	if err := b.driver.Connect(ctx); err != nil {
		b.status.Store(ports.StatusError)
		return err
	}
	b.status.Store(ports.StatusOnline)
	b.opened = true
	go b.readLoop(stop, stopped)
	return nil
}

// Close 停止读循环并断连。重复 Close 安全。
//
// 注意：out 通道保持开放，已订阅方无需重新订阅。
func (b *BaseDevice) Close() error {
	b.mu.Lock()
	if !b.opened {
		b.mu.Unlock()
		return nil
	}
	b.opened = false
	// 捕获本次 Open 设置的 stop/stopped 局部引用。
	// 避免在 Close 等待 stopped 期间，并发的 Open 重建 b.stopped 字段导致 Close 读到新通道而立即返回。
	stop := b.stop
	stopped := b.stopped
	close(stop)
	b.mu.Unlock()

	// 等待本次 readLoop 退出后再释放 driver。
	<-stopped
	b.status.Store(ports.StatusDisconnected)
	return b.driver.Disconnect()
}

// Read 主动读一帧数据。
func (b *BaseDevice) Read(ctx context.Context) (ports.Reading, error) {
	return b.driver.ReadOnce(ctx)
}

// Write 下发命令。
func (b *BaseDevice) Write(ctx context.Context, cmd ports.Command) error {
	return b.driver.WriteOnce(ctx, cmd)
}

// readLoop 独立 goroutine，按配置采样率轮询读取。
// 读取失败仅记日志并标记 Error 状态，不退出循环。
//
// stop/stopped 通过参数传入（由 Open 创建），而非读取字段：
// 避免 Open 重建 b.stop/b.stopped 字段后，旧 readLoop 读到新通道导致无法退出。
func (b *BaseDevice) readLoop(stop, stopped chan struct{}) {
	defer close(stopped)

	// 采样率兜底：≤0 使用 2Hz。
	rate := b.cfg.SampleRate
	if rate <= 0 {
		rate = 2
	}
	interval := time.Second / time.Duration(rate)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			r, err := b.driver.ReadOnce(ctx)
			cancel()
			if err != nil {
				b.status.Store(ports.StatusError)
				if b.logger != nil {
					b.logger.Warn("设备读取失败",
						ports.F("id", b.cfg.ID),
						ports.F("type", string(b.cfg.Type)),
						ports.F("err", err.Error()),
					)
				}
				continue
			}
			b.status.Store(ports.StatusOnline)
			r.DeviceID = b.cfg.ID
			// 推送非阻塞，避免下游消费慢卡住采样
			select {
			case b.out <- r:
			default:
			}
		}
	}
}
