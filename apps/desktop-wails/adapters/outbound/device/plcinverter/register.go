// Package plcinverter 提供经 PLC 网关控制的变频器驱动（Modbus TCP）。
//
// 控制链路：W497 上位机 --(Modbus TCP)--> S7-200 SMART PLC --> ABB ACS510 --> 风机。
//
// PLC 侧提供的点表（2026-11-20）：
//   - 40001 / VW4000  写  UINT16  启停：1=启动，0=停止
//   - 40003 / VW4004  写  UINT16  目标频率：0..5000 → 0..50 Hz（每格 0.01 Hz）
//   - 40004 / VW4006  写  UINT16  故障复位：写 1 脉冲，无需回写 0
//   - 40008 / VW4014  读  UINT16  实际频率：0..5000 → 0..50 Hz
//   - 40010 / VW4018  读  UINT16  故障状态：0=正常，1=故障
//
// 现场未提供：上位机心跳、PLC 心跳、运行允许、风机运行状态、输出电流、
// 输出百分比、故障码、急停状态、联锁状态。这些缺值不得被当成 0 或"正常"。
//
// 报文层零基偏移由点表换算（偏移 = 参考号 - 40001），尚未由 PLC 工程师
// 在报文层确认；联调前须以 PLC 在线监控或抓包核对，禁止直接用于现场电机。
package plcinverter

// RegisterMap PLC 通信寄存器映射（PDU 偏移地址，0-based）。
//
// 按点表换算：40001→0、40003→2、40004→3、40008→7、40010→9。
type RegisterMap struct {
	StartStopAddr    uint16 // 40001 启停寄存器（写 1 启动 / 0 停止）
	FreqSetpointAddr uint16 // 40003 目标频率寄存器（0..5000）
	ResetReqAddr     uint16 // 40004 故障复位寄存器（写 1 脉冲）

	StatusBlockAddr   uint16 // 读区起始地址
	StatusBlockCount  uint16 // 读区寄存器数量
	ActualFreqOffset  uint16 // 实际频率在读区内的偏移（对应 40008）
	FaultStatusOffset uint16 // 故障状态在读区内的偏移（对应 40010）
}

// DefaultRegisterMap 返回按 PLC 点表换算的默认映射。
func DefaultRegisterMap() RegisterMap {
	return RegisterMap{
		StartStopAddr:     0,
		FreqSetpointAddr:  2,
		ResetReqAddr:      3,
		StatusBlockAddr:   0,
		StatusBlockCount:  10,
		ActualFreqOffset:  7,
		FaultStatusOffset: 9,
	}
}

// Scaling 寄存器原始值 → 工程量的换算倍率。
type Scaling struct {
	FreqScale float64 // 频率倍率：Hz = raw / FreqScale（每格 0.01 Hz → 100）
}

// DefaultScaling 返回按点表换算的默认倍率。
func DefaultScaling() Scaling {
	return Scaling{FreqScale: 100}
}
