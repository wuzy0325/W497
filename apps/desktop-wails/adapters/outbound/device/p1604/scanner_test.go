package p1604

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseDiscoveryResponse_ValidAndInvalidCSV_ParsesOrRejects(t *testing.T) {
	// 12 字段实测示例：端口位于索引 7
	msg := "192.168.3.101,00:11:22:33:44:55,,SN-1604-01,00F8,,,9000,255.255.255.0,192.168.3.1,0,0"
	result := parseDiscoveryResponse([]byte(msg), "192.168.3.200")
	require.NotNil(t, result)
	require.Equal(t, "192.168.3.101", result.Address)
	require.Equal(t, 9000, result.Port)
	require.Equal(t, "00:11:22:33:44:55", result.MacAddress)
	require.Equal(t, "SN-1604-01", result.SerialNumber)
	require.Equal(t, "00F8", result.FirmwareVersion)
	require.Equal(t, "p1604-00:11:22:33:44:55", result.ID)

	// IP 为空时回退到报文源地址
	fallback := ",AA:BB:CC:DD:EE:FF,,SN2,00F9,,,9100,255.255.255.0,192.168.1.1"
	result = parseDiscoveryResponse([]byte(fallback), "192.168.1.7")
	require.NotNil(t, result)
	require.Equal(t, "192.168.1.7", result.Address)
	require.Equal(t, 9100, result.Port)
	require.Equal(t, "p1604-AA:BB:CC:DD:EE:FF", result.ID)

	// 字段不足或 IP 缺失时返回 nil
	require.Nil(t, parseDiscoveryResponse([]byte("192.168.3.101,aa,bb"), "192.168.3.200"))
	require.Nil(t, parseDiscoveryResponse([]byte(",,,,,,,,,"), ""))
}

func TestBroadcastAddr_IPv4AndInvalidIP_ReturnsBroadcastOrEmpty(t *testing.T) {
	got := broadcastAddr(net.ParseIP("192.168.3.101").To4(), net.CIDRMask(24, 32))
	require.Equal(t, "192.168.3.255", got)

	got = broadcastAddr(net.ParseIP("10.0.0.5").To4(), net.CIDRMask(16, 32))
	require.Equal(t, "10.0.255.255", got)

	require.Equal(t, "", broadcastAddr(net.ParseIP("::1"), net.CIDRMask(24, 32)))
}

// 网卡枚举阻塞超时后应快速退化为受限广播地址，不阻塞扫描流程。
func TestBroadcastTargetsWithTimeout_BlockedEnumeration_FallsBackToLimitedBroadcast(t *testing.T) {
	unblock := make(chan struct{})
	defer close(unblock)
	start := time.Now()
	targets := broadcastTargetsWithTimeout(20*time.Millisecond, func() []string {
		<-unblock
		return nil
	})
	require.Equal(t, []string{limitedBroadcast}, targets)
	require.Less(t, time.Since(start), 500*time.Millisecond)
}
