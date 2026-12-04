// testenv 是温湿度计（HMP60/HMP110 Modbus RTU）命令行测试工具。
//
// 用途：在指定串口上用 envsensor.Client 读取温湿度数据，验证硬件接线与协议实现。
//
// 默认参数：COM11 / 19200 8N2 / 从站 240（HMP60/HMP110 出厂设置）。
//
// 用法：
//
//	go run ./cmd/testenv              # 默认 COM11
//	go run ./cmd/testenv COM5         # 指定串口
//	go run ./cmd/testenv COM5 9600 100 # 指定串口 + 波特率 + 从站地址
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"w497/desktop-wails/adapters/outbound/device/envsensor"
)

func main() {
	portName := "COM11"
	baudRate := envsensor.DefaultBaudRate
	slaveID := int(envsensor.DefaultSlaveID)

	// 命令行参数覆盖：[port] [baudRate] [slaveId]
	if len(os.Args) > 1 {
		portName = os.Args[1]
	}
	if len(os.Args) > 2 {
		if v, err := strconv.Atoi(os.Args[2]); err == nil {
			baudRate = v
		}
	}
	if len(os.Args) > 3 {
		if v, err := strconv.Atoi(os.Args[3]); err == nil {
			slaveID = v
		}
	}

	fmt.Printf("=== 温湿度计通信测试 ===\n")
	fmt.Printf("串口: %s, 波特率: %d 8N2, 从站: %d\n\n", portName, baudRate, slaveID)

	// 构造配置（与 settings_service.go 的 EnvSensorSettingsConfig 字段映射对齐）
	cfg := envsensor.Config{
		Port:     portName,
		BaudRate: baudRate,
		DataBits: envsensor.DefaultDataBits,
		StopBits: envsensor.DefaultStopBits,
		Parity:   envsensor.DefaultParity,
		SlaveID:  byte(slaveID),
	}

	client, err := envsensor.NewClient(cfg)
	if err != nil {
		fmt.Printf("❌ 打开串口失败: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	// HMP60/HMP110 上电后最多需 2s 才响应 Modbus 请求，先等待
	fmt.Println("等待设备就绪（2s）...")
	time.Sleep(2 * time.Second)

	// 测试项序列：读取测量值 / 错误状态 / 内置自测
	tests := []struct {
		name string
		fn   func() error
	}{
		{"ReadMeasurement 温湿度", func() error {
			m, e := client.ReadMeasurement()
			if e == nil {
				fmt.Printf("    -> 湿度 %.2f %%RH, 温度 %.2f °C, 露点 %.2f °C\n",
					m.Humidity, m.Temperature, m.Dewpoint)
			}
			return e
		}},
		{"ReadErrorStatus 错误状态", func() error {
			ok, e := client.ReadErrorStatus()
			if e == nil {
				if ok {
					fmt.Println("    -> 无错误")
				} else {
					fmt.Println("    -> ⚠️ 设备报告错误")
				}
			}
			return e
		}},
		{"SelfTest 内置自测", func() error {
			ti, tf, e := client.SelfTest()
			if e == nil {
				fmt.Printf("    -> 整型=%d (期望 -12345), 浮点=%.2f (期望 -123.45)\n", ti, tf)
			}
			return e
		}},
	}

	allOK := true
	for _, t := range tests {
		fmt.Printf("%s ... ", t.name)
		if err := t.fn(); err != nil {
			fmt.Printf("❌ %v\n", err)
			allOK = false
		} else {
			fmt.Println("✅")
		}
		time.Sleep(300 * time.Millisecond)
	}

	if allOK {
		fmt.Println("\n✅✅✅ 全部通过！")
	} else {
		fmt.Println("\n⚠️ 部分测试失败，请检查接线 / 从站地址 / 波特率")
	}
}
