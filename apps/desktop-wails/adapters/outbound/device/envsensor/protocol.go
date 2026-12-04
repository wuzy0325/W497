// Package envsensor 实现 Vaisala HMP60 / HMP110 系列温湿度探头的
// Modbus RTU 通信协议（over RS-485）。
//
// 依据文档：HMP60-HMP110-User-Guide-M211060EN-N.pdf（附录 A Modbus reference）
// 以及在 COM11 上对真实探头的实测结果。
//
// 通信参数（出厂 Modbus 默认，Table 8 / Table 53）：
//   - 波特率 19200，8 数据位，无校验，2 停止位（19200 8N2）
//   - 从站地址 240
//   - 上电后最多需 2s 才会响应 Modbus 请求
//
// 子包结构（对齐 cdp 驱动约定）：
//   - protocol.go ：协议常量、寄存器映射、CRC16、构帧/解析（纯函数，易单测）
//   - client.go   ：基于 go.bug.st/serial 的串口客户端实现
//   - driver.go   ：实现 device.Driver 接口，对接 BaseDevice
//
// 设计原则：
//   - 协议层与 IO 层解耦：buildReadHolding/parseResponse 等为纯函数
//   - 32 位浮点采用「低字在前」(little-endian / Modicon 字序，附录 A.3.1)
//   - Modbus 异常响应集中映射为 ModbusError
package envsensor

import (
	"encoding/binary"
	"fmt"
	"math"
)

// 通信默认参数（附录 A.1 Table 53）。
const (
	// DefaultBaudRate 出厂默认波特率 19200。
	DefaultBaudRate = 19200
	// DefaultDataBits 数据位 8。
	DefaultDataBits = 8
	// DefaultStopBits 停止位 2（Modbus 无校验时约定 2 停止位）。
	DefaultStopBits = 2
	// DefaultParity 校验位 None。
	DefaultParity = "N"
	// DefaultSlaveID 出厂默认 Modbus 从站地址 240。
	DefaultSlaveID byte = 240
)

// Modbus 功能码（附录 A.2 Table 54）。
const (
	// FuncReadHolding 读保持寄存器 0x03。
	FuncReadHolding byte = 0x03
	// FuncWriteMultiple 写多个寄存器 0x10。
	FuncWriteMultiple byte = 0x10
	// exceptionMask 异常响应的功能码最高位置 1。
	exceptionMask byte = 0x80
)

// 测量数据寄存器地址（0-based，附录 A.4.1 Table 56，32 位浮点）。
//
// 说明：文档以「寄存器号」(1-based) 与「地址」(0-based) 两种记法给出，
// Modbus 报文使用 0-based 地址；此处常量统一用 0-based 地址。
const (
	// AddrRH 相对湿度 %RH（寄存器号 1，地址 0x0000）。
	AddrRH uint16 = 0x0000
	// AddrTemperature 温度 °C（寄存器号 3，地址 0x0002）。
	AddrTemperature uint16 = 0x0002
	// AddrDewpoint 露点/霜点温度 °C（寄存器号 9，地址 0x0008）。
	AddrDewpoint uint16 = 0x0008
	// AddrAbsHumidity 绝对湿度 g/m³（寄存器号 15，地址 0x000E）。
	AddrAbsHumidity uint16 = 0x000E
	// AddrMixingRatio 混合比 g/kg（寄存器号 17，地址 0x0010）。
	AddrMixingRatio uint16 = 0x0010
)

// 状态与配置寄存器地址（附录 A.4.2 / A.4.3）。
const (
	// AddrErrorStatus 错误状态：0=有错误，1=无错误（寄存器号 513，地址 0x0200）。
	AddrErrorStatus uint16 = 0x0200
	// AddrModbusAddress Modbus 从站地址（寄存器号 1537，地址 0x0600，范围 1..247）。
	AddrModbusAddress uint16 = 0x0600
	// AddrBitRate 波特率码（寄存器号 1538，地址 0x0601）。
	AddrBitRate uint16 = 0x0601
	// AddrRestart 重启设备：写 1 触发（寄存器号 1542，地址 0x0605）。
	AddrRestart uint16 = 0x0605
)

// 测试寄存器（附录 A.4.4 Table 60），用于验证 Modbus 实现正确性。
const (
	// AddrTestInt 16 位整型测试寄存器，固定值 -12345（地址 0x1F00）。
	AddrTestInt uint16 = 0x1F00
	// AddrTestFloat 32 位浮点测试寄存器，固定值 -123.45（地址 0x1F01）。
	AddrTestFloat uint16 = 0x1F01
)

// BitRateCode 将波特率映射为写入 AddrBitRate 的编码（附录 A.4.2 Table 57）。
//
// 5=9600 / 6=19200 / 7=38400 / 8=57600。返回 ok=false 表示不支持的波特率。
func BitRateCode(baud int) (uint16, bool) {
	switch baud {
	case 9600:
		return 5, true
	case 19200:
		return 6, true
	case 38400:
		return 7, true
	case 57600:
		return 8, true
	default:
		return 0, false
	}
}

// ModbusError 表示设备返回的 Modbus 异常响应。
//
// 功能码最高位置 1（如 0x03→0x83），随后 1 字节异常码。
type ModbusError struct {
	Function byte // 原始功能码（未置异常位）
	Code     byte // 异常码（1=非法功能，2=非法地址，3=非法数据值，4=设备故障...）
}

// Error 实现 error 接口。
func (e *ModbusError) Error() string {
	return fmt.Sprintf("envsensor: Modbus 异常 function=0x%02X code=%d (%s)",
		e.Function, e.Code, exceptionText(e.Code))
}

// exceptionText 返回标准 Modbus 异常码的中文描述。
func exceptionText(code byte) string {
	switch code {
	case 1:
		return "非法功能码"
	case 2:
		return "非法数据地址"
	case 3:
		return "非法数据值"
	case 4:
		return "从站设备故障"
	case 5:
		return "确认(处理中)"
	case 6:
		return "从站设备忙"
	default:
		return "未知异常"
	}
}

// crc16 计算 Modbus RTU 的 CRC16（多项式 0xA001，初值 0xFFFF）。
//
// 返回的 uint16 在帧中以「低字节在前」追加（见 appendCRC）。
func crc16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// appendCRC 在 payload 尾部追加 CRC16（低字节在前，符合 Modbus RTU）。
func appendCRC(payload []byte) []byte {
	c := crc16(payload)
	return append(payload, byte(c&0xFF), byte(c>>8))
}

// buildReadHolding 构造「读保持寄存器」(0x03) 请求帧。
//
// 帧结构：slave | 0x03 | startHi | startLo | countHi | countLo | crcLo | crcHi
func buildReadHolding(slave byte, start, count uint16) []byte {
	payload := []byte{
		slave,
		FuncReadHolding,
		byte(start >> 8), byte(start & 0xFF),
		byte(count >> 8), byte(count & 0xFF),
	}
	return appendCRC(payload)
}

// buildWriteMultiple 构造「写多个寄存器」(0x10) 请求帧。
//
// values 中每个 uint16 为一个寄存器值（大端存入报文）。
func buildWriteMultiple(slave byte, start uint16, values []uint16) []byte {
	count := uint16(len(values))
	byteCount := byte(count * 2)
	payload := make([]byte, 0, 7+int(byteCount))
	payload = append(payload,
		slave,
		FuncWriteMultiple,
		byte(start>>8), byte(start&0xFF),
		byte(count>>8), byte(count&0xFF),
		byteCount,
	)
	for _, v := range values {
		payload = append(payload, byte(v>>8), byte(v&0xFF))
	}
	return appendCRC(payload)
}

// parseReadHolding 校验并解析「读保持寄存器」响应，返回寄存器数据字节段。
//
// 响应结构：slave | 0x03 | byteCount | data... | crcLo | crcHi
//
// 校验项：最短长度、CRC、从站地址、功能码/异常、byteCount 一致性。
func parseReadHolding(resp []byte, slave byte) ([]byte, error) {
	if len(resp) < 5 {
		return nil, fmt.Errorf("envsensor: 响应过短 (%d 字节): % X", len(resp), resp)
	}
	if err := checkCRC(resp); err != nil {
		return nil, err
	}
	if resp[0] != slave {
		return nil, fmt.Errorf("envsensor: 从站地址不匹配: 期望 %d, 实际 %d", slave, resp[0])
	}
	if resp[1] == (FuncReadHolding | exceptionMask) {
		return nil, &ModbusError{Function: FuncReadHolding, Code: resp[2]}
	}
	if resp[1] != FuncReadHolding {
		return nil, fmt.Errorf("envsensor: 功能码不匹配: 期望 0x%02X, 实际 0x%02X",
			FuncReadHolding, resp[1])
	}
	byteCount := int(resp[2])
	// 帧总长 = 地址(1)+功能(1)+计数(1)+数据(byteCount)+CRC(2)
	if len(resp) < 3+byteCount+2 {
		return nil, fmt.Errorf("envsensor: 数据长度不足: byteCount=%d, 实际帧长=%d",
			byteCount, len(resp))
	}
	return resp[3 : 3+byteCount], nil
}

// parseWriteMultiple 校验「写多个寄存器」响应。
//
// 响应结构：slave | 0x10 | startHi | startLo | countHi | countLo | crcLo | crcHi
func parseWriteMultiple(resp []byte, slave byte) error {
	if len(resp) < 5 {
		return fmt.Errorf("envsensor: 写响应过短 (%d 字节): % X", len(resp), resp)
	}
	if err := checkCRC(resp); err != nil {
		return err
	}
	if resp[0] != slave {
		return fmt.Errorf("envsensor: 从站地址不匹配: 期望 %d, 实际 %d", slave, resp[0])
	}
	if resp[1] == (FuncWriteMultiple | exceptionMask) {
		return &ModbusError{Function: FuncWriteMultiple, Code: resp[2]}
	}
	if resp[1] != FuncWriteMultiple {
		return fmt.Errorf("envsensor: 功能码不匹配: 期望 0x%02X, 实际 0x%02X",
			FuncWriteMultiple, resp[1])
	}
	return nil
}

// checkCRC 校验帧尾 CRC16（低字节在前）。
func checkCRC(frame []byte) error {
	if len(frame) < 3 {
		return fmt.Errorf("envsensor: 帧过短无法校验 CRC")
	}
	body := frame[:len(frame)-2]
	want := uint16(frame[len(frame)-2]) | uint16(frame[len(frame)-1])<<8
	got := crc16(body)
	if want != got {
		return fmt.Errorf("envsensor: CRC 校验失败: 期望 0x%04X, 计算 0x%04X", want, got)
	}
	return nil
}

// floatAt 从「读保持寄存器」数据段解析一个 32 位浮点。
//
// data 为 parseReadHolding 返回的数据字节段（不含地址/功能/计数/CRC）。
// startAddr 为本次读取的起始寄存器地址，addr 为目标浮点所在寄存器地址。
//
// 字序：Vaisala 采用「低字在前」(little-endian / Modicon)——
// 地址 addr 存放低 16 位，addr+1 存放高 16 位（附录 A.3.1）。
// 每个寄存器内部为大端（Modbus 标准）。
func floatAt(data []byte, startAddr, addr uint16) (float64, error) {
	off := int(addr-startAddr) * 2
	if off < 0 || off+4 > len(data) {
		return 0, fmt.Errorf("envsensor: 浮点偏移越界 off=%d len=%d", off, len(data))
	}
	low := binary.BigEndian.Uint16(data[off : off+2])  // 低 16 位
	high := binary.BigEndian.Uint16(data[off+2 : off+4]) // 高 16 位
	bits := uint32(high)<<16 | uint32(low)
	return float64(math.Float32frombits(bits)), nil
}

// int16At 从数据段解析一个 16 位有符号整数（用于错误状态 / 测试寄存器）。
func int16At(data []byte, startAddr, addr uint16) (int16, error) {
	off := int(addr-startAddr) * 2
	if off < 0 || off+2 > len(data) {
		return 0, fmt.Errorf("envsensor: 整型偏移越界 off=%d len=%d", off, len(data))
	}
	return int16(binary.BigEndian.Uint16(data[off : off+2])), nil
}
