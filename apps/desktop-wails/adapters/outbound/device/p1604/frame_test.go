package p1604

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// chunkReader 每次只返回最多 n 字节，用于模拟 TCP 分段到达。
type chunkReader struct {
	data []byte
	n    int
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := r.n
	if n > len(r.data) {
		n = len(r.data)
	}
	if n > len(p) {
		n = len(p)
	}
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

func encodeFrame(payload []byte) []byte {
	frame := make([]byte, 2+len(payload))
	binary.BigEndian.PutUint16(frame[:2], uint16(2+len(payload)))
	copy(frame[2:], payload)
	return frame
}

func TestFrameReader_SegmentedFrames_ReturnsPayloads(t *testing.T) {
	// 两个连续帧 + 一个 00 00 空帧占位
	raw := append([]byte{}, encodeFrame([]byte("A"))...)
	raw = append(raw, 0x00, 0x00)
	raw = append(raw, encodeFrame([]byte("hello"))...)

	fr := newFrameReader(&chunkReader{data: raw, n: 1})

	p1, err := fr.ReadFrame()
	require.NoError(t, err)
	require.Equal(t, "A", string(p1))

	p2, err := fr.ReadFrame()
	require.NoError(t, err)
	require.Equal(t, "hello", string(p2))
}

// len < 2 视为异常：清空缓冲区重新对齐，不影响后续合法帧读取。
func TestFrameReader_InvalidLength_ClearsBufferAndReadsNextFrame(t *testing.T) {
	raw := append([]byte{0x00, 0x01}, encodeFrame([]byte("A"))...) // 异常长度 1 后跟合法帧
	// 使用 2 字节分段读取模拟 TCP 分块：异常长度前缀与后续合法帧不会一次性被读入缓冲区
	fr := newFrameReader(&chunkReader{data: raw, n: 2})
	payload, err := fr.ReadFrame()
	require.NoError(t, err)
	require.Equal(t, "A", string(payload))
}

// 超过最大安全长度的帧长度应返回错误。
func TestFrameReader_TooLargeLength_ReturnsError(t *testing.T) {
	fr := newFrameReader(bytes.NewReader([]byte{0x20, 0x00})) // 8192 > maxFramePayloadLen
	_, err := fr.ReadFrame()
	require.Error(t, err)
	require.Contains(t, err.Error(), "非法帧长度")
}

// buildStreamPayload 按设备原始顺序构造 0810 数据流负载：
// 前 16 个压力值 CH16→CH1 逆序，随后大气压力 CH17、大气温度 CH18。
func buildStreamPayload(channels []float64) []byte {
	payload := make([]byte, streamFrameLen)
	payload[0] = 0x01
	binary.BigEndian.PutUint16(payload[1:3], 0x0001)
	raw := make([]float64, NumChannels)
	for i := 0; i < NumPressureChannels; i++ {
		raw[i] = channels[NumPressureChannels-1-i] // CH16..CH1
	}
	raw[16] = channels[16]
	raw[17] = channels[17]
	for i, v := range raw {
		offset := streamHeaderSize + i*4
		binary.BigEndian.PutUint32(payload[offset:offset+4], math.Float32bits(float32(v)))
	}
	return payload
}

func TestParseStreamFrame_ReversedChannels_ReturnsOrderedValues(t *testing.T) {
	// 期望正序：CH1=1, CH2=2, ..., CH16=16；CH17=101325；CH18=25.5
	input := make([]float64, NumChannels)
	for i := 0; i < NumPressureChannels; i++ {
		input[i] = float64(i + 1)
	}
	input[ChannelAtmPressure] = 101325
	input[ChannelAtmTemperature] = 25.5

	payload := buildStreamPayload(input)
	got, err := parseStreamFrame(payload)
	require.NoError(t, err)
	require.Len(t, got, NumChannels)
	for i := 0; i < NumPressureChannels; i++ {
		require.InDelta(t, float64(i+1), got[i], 1e-4, "CH%d 应为正序值", i+1)
	}
	require.InDelta(t, 101325, got[ChannelAtmPressure], 1e-1)
	require.InDelta(t, 25.5, got[ChannelAtmTemperature], 1e-4)
}

func TestParseStreamFrame_InvalidFrame_ReturnsError(t *testing.T) {
	input := make([]float64, NumChannels)
	payload := buildStreamPayload(input)

	_, err := parseStreamFrame(payload[:len(payload)-1])
	require.Error(t, err)
	require.Contains(t, err.Error(), "长度异常")

	badHeader := append([]byte(nil), payload...)
	badHeader[0] = 0x02
	_, err = parseStreamFrame(badHeader)
	require.Error(t, err)
	require.Contains(t, err.Error(), "帧头无效")

	nanPayload := append([]byte(nil), payload...)
	binary.BigEndian.PutUint32(nanPayload[streamHeaderSize:streamHeaderSize+4], math.Float32bits(float32(math.NaN())))
	_, err = parseStreamFrame(nanPayload)
	require.Error(t, err)
	require.Contains(t, err.Error(), "数值无效")
}

func TestIsASCIIFrame_ASCIIAndBinary_ClassifiesCorrectly(t *testing.T) {
	require.True(t, isASCIIFrame([]byte("A")))
	require.True(t, isASCIIFrame([]byte("0.1 0.2\r\n")))
	require.False(t, isASCIIFrame([]byte{0x01, 0x00, 0x00}))
	require.False(t, isASCIIFrame(nil))
}
