package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"w497/desktop-wails/adapters/outbound/device/cdp"
	"go.bug.st/serial"
)

func testRaw(portName string, baudRate int) {
	mode := &serial.Mode{
		BaudRate: baudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.TwoStopBits,
	}

	port, err := serial.Open(portName, mode)
	if err != nil {
		fmt.Printf("  ❌ 打开失败: %v\n", err)
		return
	}
	defer port.Close()

	_ = port.SetReadTimeout(2 * time.Second)
	time.Sleep(200 * time.Millisecond)
	port.ResetInputBuffer()

	cmds := []struct {
		name string
		data string
	}{
		{"OVER (001:R:OVER)", "001:R:OVER\x00"},
		{"MRMD (001:R:MRMD)", "001:R:MRMD\x00"},
		{"OSENS (001:R:OSENS)", "001:R:OSENS\x00"},
	}

	for _, cmd := range cmds {
		_ = port.ResetInputBuffer()
		n, err := port.Write([]byte(cmd.data))
		if err != nil {
			fmt.Printf("    ❌ 写入失败: %v\n", err)
			continue
		}
		fmt.Printf("  %s (写 %d 字节)", cmd.name, n)

		resp := make([]byte, 256)
		n, err = port.Read(resp)
		if err != nil {
			fmt.Printf(" → ❌ %v\n", err)
		} else if n > 0 {
			fmt.Printf(" → ✅ %d 字节 [%s] %q\n", n, hex.EncodeToString(resp[:n]), string(resp[:n]))
		} else {
			fmt.Printf(" → ❌ 无响应\n")
		}
		time.Sleep(400 * time.Millisecond)
	}
}

func testCDPClient(portName, address string) {
	client, err := cdp.NewClient(portName, address)
	if err != nil {
		fmt.Printf("  ❌ 打开串口失败: %v\n", err)
		return
	}
	defer client.Close()

	tests := []struct {
		name string
		fn   func() error
	}{
		{"OVER 版本", func() error {
			v, e := client.ReadSoftwareVersion()
			if e == nil { fmt.Printf("    -> %s\n", v) }
			return e
		}},
		{"OSENS 类型", func() error {
			v, e := client.ReadSensorType()
			if e == nil {
				m := map[string]string{"A": "绝压", "D": "差压", "G": "表压"}
				fmt.Printf("    -> %s (%s)\n", v, m[v])
			}
			return e
		}},
		{"MRMD 测量", func() error {
			v, u, e := client.ReadMeasurement()
			if e == nil { fmt.Printf("    -> %.6f %s\n", v, u) }
			return e
		}},
		{"ORAN 量程", func() error {
			a, b, c, d, e := client.ReadRange()
			if e == nil { fmt.Printf("    -> %s ~ %s, type=%s, acc=%s\n", a, b, c, d) }
			return e
		}},
	}

	allOK := true
	for _, t := range tests {
		fmt.Printf("  %s ... ", t.name)
		err := t.fn()
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			allOK = false
		} else {
			fmt.Printf("✅\n")
		}
		time.Sleep(300 * time.Millisecond)
	}
	if allOK {
		fmt.Println("  ✅✅✅ 全部通过！")
	}
}

func main() {
	portName := "COM8"
	if len(os.Args) > 1 {
		portName = os.Args[1]
	}

	fmt.Printf("=== CDP 设备通信测试: %s ===\n\n", portName)

	// 原始字节测试
	for _, baud := range []int{4800, 9600, 19200, 38400} {
		fmt.Printf("--- 波特率 %d ---\n", baud)
		testRaw(portName, baud)
		fmt.Println()
	}

	// CDP 协议测试
	fmt.Println("--- CDP 协议测试 (4800) ---")
	testCDPClient(portName, "001")
}
