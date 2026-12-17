package p1604

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

const (
	// lengthPrefixSize 长度前缀字节数（2 字节大端无符号整数，含自身）。
	lengthPrefixSize = 2
	// maxFramePayloadLen 单帧负载最大安全长度，防止异常长度前缀导致内存暴涨。
	maxFramePayloadLen = 4096
	// frameReadBufferSize 单次底层 Read 使用的临时缓冲大小。
	frameReadBufferSize = 1024
)

// frameReader 实现 w1601 长度前缀模式的帧读取器。
//
// 内部维护应用层缓冲区，平滑处理 TCP 分段到达与读超时后的半帧残留：
// ReadFrame 返回超时错误时，已读到的部分字节仍保留在 buf 中，下一次调用继续补齐。
type frameReader struct {
	r   io.Reader
	buf []byte
	tmp []byte
}

func newFrameReader(r io.Reader) *frameReader {
	return &frameReader{
		r:   r,
		buf: make([]byte, 0, maxFramePayloadLen),
		tmp: make([]byte, frameReadBufferSize),
	}
}

// fillAtLeast 持续读取直到缓冲区至少包含 need 字节或发生错误。
// 读到的部分字节在发生错误前会先追加到 buf，以便读超时后继续拼接半帧。
func (fr *frameReader) fillAtLeast(need int) error {
	for len(fr.buf) < need {
		n, err := fr.r.Read(fr.tmp)
		if n > 0 {
			fr.buf = append(fr.buf, fr.tmp[:n]...)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// ReadFrame 读取一帧完整数据（2 字节长度前缀 + payload），返回 payload。
//
// 长度字段为 16 位大端无符号整数且包含自身 2 字节：payload 长度 = 长度值 - 2。
// 长度为 0 的部分固件用于表示无数据应答，消费 2 字节前缀后继续等待下一帧。
// 调用方应通过 conn.SetReadDeadline 控制等待超时。
func (fr *frameReader) ReadFrame() ([]byte, error) {
	for {
		if len(fr.buf) < lengthPrefixSize {
			if err := fr.fillAtLeast(lengthPrefixSize); err != nil {
				return nil, err
			}
		}
		frameLen := int(binary.BigEndian.Uint16(fr.buf[:lengthPrefixSize]))
		if frameLen < lengthPrefixSize {
			// 协议约定 len < 2 视为异常：清空缓冲区重新对齐，不终止连接。
			fr.buf = fr.buf[:0]
			continue
		}
		if frameLen > maxFramePayloadLen {
			return nil, fmt.Errorf("p1604: 非法帧长度 %d", frameLen)
		}
		if len(fr.buf) < frameLen {
			if err := fr.fillAtLeast(frameLen); err != nil {
				return nil, err
			}
		}
		payloadLen := frameLen - lengthPrefixSize
		payload := make([]byte, payloadLen)
		copy(payload, fr.buf[lengthPrefixSize:frameLen])
		fr.buf = fr.buf[frameLen:]
		if len(fr.buf) == 0 {
			fr.buf = fr.buf[:0]
		}
		return payload, nil
	}
}

// isASCIIFrame 判断帧负载是否为 ASCII 文本响应（命令应答/置零系数列表）。
//
// 检查前 64 字节是否全部为可打印 ASCII（0x20~0x7E）或 CR/LF。
// 二进制数据流帧首字节固定为 0x01，会被判定为非 ASCII。
func isASCIIFrame(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	checkLen := len(data)
	if checkLen > 64 {
		checkLen = 64
	}
	for _, b := range data[:checkLen] {
		if b != 0x0d && b != 0x0a && (b < 0x20 || b > 0x7e) {
			return false
		}
	}
	return true
}

// parseStreamFrame 解析 0810 内容掩码下的二进制流帧负载（不含 2 字节长度前缀）。
//
// 帧格式（77 字节）：
//
//	┌─ 头部 5B ──────┬─ 通道数据 72B（18×float32 BE）──────────────┐
//	│ byte0=0x01      │ CH16, CH15, ..., CH1（前 16 个压力值逆序） │
//	│ seq(2B)         │ 大气压力 CH17、大气温度 CH18（正序）        │
//	│ 保留(2B)        │                                            │
//	└─────────────────┴────────────────────────────────────────────┘
//
// 返回值长度 18：下标 0~15 = CH1~CH16 压力（已由 CH16→CH1 反转为 CH1→CH16），
// 下标 16 = CH17 大气压力（Pa），下标 17 = CH18 大气温度（°C）。
func parseStreamFrame(data []byte) ([]float64, error) {
	if len(data) != streamFrameLen {
		return nil, fmt.Errorf("p1604: 数据帧长度异常（期望 %d，实际 %d）", streamFrameLen, len(data))
	}
	if data[0] != 0x01 {
		return nil, fmt.Errorf("p1604: 数据帧头无效（期望 0x01，实际 0x%02X）", data[0])
	}
	values := make([]float64, NumChannels)
	for i := 0; i < NumChannels; i++ {
		offset := streamHeaderSize + i*4
		bits := binary.BigEndian.Uint32(data[offset : offset+4])
		v := math.Float32frombits(bits)
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, fmt.Errorf("p1604: 通道 %d 数值无效 %v", i+1, v)
		}
		values[i] = float64(v)
	}
	// 前 16 路压力通道在设备帧中按 CH16→CH1 逆序排列，反转为 CH1→CH16 正序。
	for i := 0; i < NumPressureChannels/2; i++ {
		j := NumPressureChannels - 1 - i
		values[i], values[j] = values[j], values[i]
	}
	return values, nil
}
