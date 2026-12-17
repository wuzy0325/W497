package p1604

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	discoveryCmd      = "psi9000"
	discoverySendPort = 7000
	discoveryRecvPort = 7001
	limitedBroadcast  = "255.255.255.255"
	scanResultPrefix  = "p1604"
	// interfaceEnumTimeout 网卡枚举超时：部分异常虚拟网卡会让 Windows 网卡枚举长期阻塞。
	interfaceEnumTimeout = 500 * time.Millisecond
)

// DefaultScanTimeout 默认 UDP 广播发现等待响应时长。
const DefaultScanTimeout = 3 * time.Second

// ScanResult 局域网内发现的一台 DAQ-P-1604 设备。
type ScanResult struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Address         string `json:"address"`
	Port            int    `json:"port"`
	MacAddress      string `json:"macAddress,omitempty"`
	SerialNumber    string `json:"serialNumber,omitempty"`
	FirmwareVersion string `json:"firmwareVersion,omitempty"`
}

// Scanner DAQ-P-1604 局域网发现器。
//
// 并发安全：内部互斥锁保证同一时刻只执行一轮 UDP 扫描（避免重复占用 UDP 端口）。
type Scanner struct {
	mu sync.Mutex
}

// NewScanner 构造局域网发现器。
func NewScanner() *Scanner {
	return &Scanner{}
}

// Discover 通过 UDP 广播 psi9000 发现局域网内的 DAQ-P-1604 设备。
//
// 流程（参考 WISPA）：向各网段广播地址的 7000 端口发送 "psi9000"，
// 在本机 7001 端口（被占用时回退临时端口）监听设备回复的 CSV 响应，
// 直到 timeout 到期或 ctx 取消。返回去重后的设备列表。
func (s *Scanner) Discover(ctx context.Context, timeout time.Duration) ([]ScanResult, error) {
	if timeout <= 0 {
		timeout = DefaultScanTimeout
	}
	if !s.mu.TryLock() {
		return nil, fmt.Errorf("p1604: 设备扫描已在进行中")
	}
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("p1604: 设备扫描已取消: %w", err)
	}

	// 先做有界网卡枚举（避免异常虚拟网卡阻塞导致已绑定的 UDP 端口长期占用），
	// 超时则退化为受限广播地址。
	targets := broadcastTargetsWithTimeout(interfaceEnumTimeout, broadcastTargets)

	conn, err := openDiscoveryConn()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	if err := sendDiscoveryBroadcasts(conn, targets); err != nil {
		return nil, err
	}
	return collectDiscoveryResults(ctx, conn, timeout), nil
}

// openDiscoveryConn 打开 UDP 发现监听端口：优先 7001，被占用时回退临时端口。
func openDiscoveryConn() (*net.UDPConn, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: discoveryRecvPort})
	if err == nil {
		return conn, nil
	}
	// 7001 被占用时回退到临时端口：设备回复发送方源端口，临时端口同样可收到
	conn, err = net.ListenUDP("udp4", &net.UDPAddr{Port: 0})
	if err != nil {
		return nil, fmt.Errorf("p1604: 打开 UDP 扫描端口失败: %w", err)
	}
	return conn, nil
}

// sendDiscoveryBroadcasts 向所有目标广播地址的 7000 端口发送发现命令。
func sendDiscoveryBroadcasts(conn *net.UDPConn, targets []string) error {
	sent := 0
	var lastSendErr error
	for _, target := range targets {
		ip := net.ParseIP(target)
		if ip == nil || ip.To4() == nil {
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
		if _, err := conn.WriteToUDP([]byte(discoveryCmd), &net.UDPAddr{IP: ip.To4(), Port: discoverySendPort}); err != nil {
			lastSendErr = err
			continue
		}
		sent++
	}
	if sent == 0 && lastSendErr != nil {
		return fmt.Errorf("p1604: 发送发现广播失败: %w", lastSendErr)
	}
	return nil
}

// collectDiscoveryResults 在 timeout 内收集设备回复并去重，及时响应 ctx 取消。
func collectDiscoveryResults(ctx context.Context, conn *net.UDPConn, timeout time.Duration) []ScanResult {
	deadline := time.Now().Add(timeout)
	results := make([]ScanResult, 0)
	seen := make(map[string]bool)
	buf := make([]byte, 1024)
	for {
		if ctx.Err() != nil {
			break
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		// 单次读超时取剩余时间与 200ms 的较小值，便于及时响应 ctx 取消
		readWait := remaining
		if readWait > 200*time.Millisecond {
			readWait = 200 * time.Millisecond
		}
		_ = conn.SetReadDeadline(time.Now().Add(readWait))
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			break
		}
		remoteIP := ""
		if remote != nil {
			remoteIP = remote.IP.String()
		}
		result := parseDiscoveryResponse(buf[:n], remoteIP)
		if result != nil && !seen[result.ID] {
			seen[result.ID] = true
			results = append(results, *result)
		}
	}
	return results
}

// broadcastTargetsWithTimeout 为网卡枚举设置硬性时间上限，超时回退到受限广播地址。
//
// 说明：超时返回后仍在阻塞的枚举 goroutine 无法被强制取消（net.Interfaces 无 ctx 版本），
// 会挂起到其内部 syscall 返回；这是有意接受的代价，保证扫描流程不被阻塞。
func broadcastTargetsWithTimeout(timeout time.Duration, enumerate func() []string) []string {
	resultCh := make(chan []string, 1)
	go func() {
		resultCh <- enumerate()
	}()
	select {
	case targets := <-resultCh:
		return targets
	case <-time.After(timeout):
		return []string{limitedBroadcast}
	}
}

// parseDiscoveryResponse 解析设备发现响应 CSV。
//
// 实测响应格式（12 字段，至少 9 字段有效）：
//
//	<IP>,<MAC>,<保留>,<序列号/型号>,<固件版本>,<保留>,<保留>,<端口>,<子网掩码>,<网关>,...
//
// 端口位于索引 7；IP 为空时使用 remoteIP（回复报文的源地址）作为备选。
func parseDiscoveryResponse(data []byte, remoteIP string) *ScanResult {
	msg := strings.TrimSpace(string(data))
	parts := strings.Split(msg, ",")
	if len(parts) < 9 {
		return nil
	}

	ip := strings.TrimSpace(parts[0])
	if ip == "" {
		ip = strings.TrimSpace(remoteIP)
	}
	if ip == "" {
		return nil
	}

	port := DefaultPort
	if p, err := strconv.Atoi(strings.TrimSpace(parts[7])); err == nil && p > 0 && p <= 65535 {
		port = p
	}

	mac := strings.TrimSpace(parts[1])
	serial := strings.TrimSpace(parts[3])
	firmware := strings.TrimSpace(parts[4])

	result := &ScanResult{
		Name:            "DAQ-P-1604",
		Address:         ip,
		Port:            port,
		MacAddress:      mac,
		SerialNumber:    serial,
		FirmwareVersion: firmware,
	}
	if mac != "" {
		result.ID = fmt.Sprintf("%s-%s", scanResultPrefix, mac)
	} else {
		result.ID = fmt.Sprintf("%s-%s-%d", scanResultPrefix, ip, port)
	}
	return result
}

// broadcastTargets 返回受限广播地址与所有启用网卡的 IPv4 广播地址（已去重）。
func broadcastTargets() []string {
	targets := map[string]bool{limitedBroadcast: true}
	interfaces, err := net.Interfaces()
	if err != nil {
		return []string{limitedBroadcast}
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil || ipNet.IP.IsLoopback() {
				continue
			}
			if bcast := broadcastAddr(ipNet.IP.To4(), ipNet.Mask); bcast != "" {
				targets[bcast] = true
			}
		}
	}
	result := make([]string, 0, len(targets))
	for target := range targets {
		result = append(result, target)
	}
	return result
}

// broadcastAddr 计算 IPv4 子网广播地址：broadcast = address | ~mask。
func broadcastAddr(ip net.IP, mask net.IPMask) string {
	if len(ip) != 4 || len(mask) != 4 {
		return ""
	}
	broadcast := make(net.IP, 4)
	for i := range ip {
		broadcast[i] = ip[i] | ^mask[i]
	}
	return broadcast.String()
}
