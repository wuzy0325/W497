package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"w497/desktop-wails/adapters/outbound/device/plcinverter"
	"w497/desktop-wails/ports"
)

// plcprobe PLC 网关变频器通信探针。
//
// 用途：在接入业务编排器与启动真实风机之前，离线验证 Modbus TCP 通信、
// 实际频率/故障状态读取与命令下发（对应 tasks/plan.md 阶段 C）。
//
// 用法：
//
//	plcprobe -host <PLC IP> [-port 502] [-unit 255]
//	plcprobe -host <PLC IP> -setfreq 25          # 写目标频率 25.00 Hz
//	plcprobe -host <PLC IP> -start              # 写 40001=1 启动
//	plcprobe -host <PLC IP> -stop               # 写 40001=0 停止
//	plcprobe -host <PLC IP> -reset              # 写 40004=1 故障复位
//
// 只读轮询不写任何寄存器（默认无心跳）；写命令仅在显式指定时执行。
// 注意：写命令会改变 PLC 输出，仅允许在获得现场安全许可后使用。
func main() {
	host := flag.String("host", "", "PLC IP 地址（必填）")
	port := flag.Int("port", 502, "PLC TCP 端口")
	unit := flag.Int("unit", 255, "Modbus Unit ID（现场建议 255）")
	times := flag.Int("times", 5, "只读轮询次数")
	setFreq := flag.Float64("setfreq", -1, "写入目标频率（Hz，-1 不写）")
	start := flag.Bool("start", false, "向 40001 写 1 启动")
	stop := flag.Bool("stop", false, "向 40001 写 0 停止")
	reset := flag.Bool("reset", false, "向 40004 写 1 故障复位")
	logFrames := flag.Bool("logframes", false, "打印原始收发帧")
	flag.Parse()

	if *host == "" {
		fmt.Println("用法: plcprobe -host <PLC IP> [-port 502] [-unit 255] [-times 5] [-setfreq 25] [-start] [-stop] [-reset] [-logframes]")
		os.Exit(1)
	}

	cfg, err := plcinverter.ParseConfig(map[string]string{
		"host":      *host,
		"port":      strconv.Itoa(*port),
		"unitId":    strconv.Itoa(*unit),
		"logFrames": strconv.FormatBool(*logFrames),
	})
	if err != nil {
		fmt.Printf("配置错误: %v\n", err)
		os.Exit(1)
	}

	drv := plcinverter.New(cfg, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	fmt.Printf("=== PLC 变频器通信探针: %s:%d (Unit %d) ===\n", *host, *port, *unit)
	if err := drv.Connect(ctx); err != nil {
		fmt.Printf("连接失败: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = drv.Disconnect() }()
	fmt.Println("连接成功")

	if *start {
		fmt.Println("向 40001 写 1（启动）...")
		if err := drv.WriteOnce(ctx, ports.Command{Name: "start"}); err != nil {
			fmt.Printf("  ❌ %v\n", err)
		} else {
			fmt.Println("  ✅")
		}
	}
	if *stop {
		fmt.Println("向 40001 写 0（停止）...")
		if err := drv.WriteOnce(ctx, ports.Command{Name: "stop"}); err != nil {
			fmt.Printf("  ❌ %v\n", err)
		} else {
			fmt.Println("  ✅")
		}
	}
	if *reset {
		fmt.Println("向 40004 写 1（故障复位）...")
		if err := drv.WriteOnce(ctx, ports.Command{Name: "reset"}); err != nil {
			fmt.Printf("  ❌ %v\n", err)
		} else {
			fmt.Println("  ✅")
		}
	}
	if *setFreq >= 0 {
		fmt.Printf("向 40003 写目标频率 %.2f Hz ...\n", *setFreq)
		if err := drv.WriteOnce(ctx, ports.Command{Name: "set_freq", Params: map[string]float64{"value": *setFreq}}); err != nil {
			fmt.Printf("  ❌ %v\n", err)
		} else {
			fmt.Println("  ✅")
		}
	}

	for i := 0; i < *times; i++ {
		r, err := drv.ReadOnce(ctx)
		if err != nil {
			fmt.Printf("[%s] ❌ 读取失败: %v\n", time.Now().Format("15:04:05.000"), err)
			os.Exit(1)
		}
		f := r.Fields
		fmt.Printf("[%s] freq=%.2fHz fault=%.0f\n",
			r.Timestamp.Format("15:04:05.000"),
			f["freq"], f["fault"])
		time.Sleep(500 * time.Millisecond)
	}
	fmt.Println("\n完成")
}
