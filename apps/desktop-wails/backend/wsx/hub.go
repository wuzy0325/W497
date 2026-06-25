// Package wsx 提供 W497 系统的 WebSocket 实时数据广播服务。
//
// 工作方式：
//   - 启动内部 HTTP 服务（监听 127.0.0.1 上的端口）
//   - 暴露 /ws 端点供前端建立 WebSocket 连接
//   - 启动后通过 SetReadinessCallback 回调把端口告知调用方
//   - Hub 订阅 EventBus 的 metric.update / device.status 等主题，
//     并向所有 client 广播；为防止积压，每个 client 各有缓冲 channel，
//     满则丢弃当前帧（保护实时性）
//
// 频率控制：
//   - metric.update 限频 10Hz（推送间隔 ≥100ms）
//   - 其他主题不限频
package wsx

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"w497/desktop-wails/ports"
)

// 限频参数（默认 10Hz）。
const (
	metricMinIntervalMS = 100
)

// 推送主题集合。
var pushTopics = []string{
	"metric.update",
	"device.status",
	"task.progress",
	"pid.debug",
	"event.log",
}

// Hub WebSocket 中心。
type Hub struct {
	bus    ports.IEventBus
	logger ports.ILogger

	mu      sync.RWMutex
	clients map[*client]struct{}

	server   *http.Server
	listener net.Listener
	upgrader websocket.Upgrader

	lastMetricSent time.Time
}

// client 表示一个前端 WebSocket 连接。
type client struct {
	conn *websocket.Conn
	send chan []byte
}

// NewHub 构造 Hub（尚未启动）。
func NewHub(bus ports.IEventBus, logger ports.ILogger) *Hub {
	return &Hub{
		bus:     bus,
		logger:  logger,
		clients: make(map[*client]struct{}),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true }, // Wails 本地通信
		},
	}
}

// Start 启动 HTTP/WS 服务监听在本地随机端口。
// 返回真实绑定的 TCP 端口（>0）。
func (h *Hub) Start(ctx context.Context) (int, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.handleWS)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	h.listener = ln
	h.server = &http.Server{Handler: mux}
	go func() {
		if err := h.server.Serve(ln); err != nil && err != http.ErrServerClosed {
			if h.logger != nil {
				h.logger.Error("WebSocket Hub 异常退出", ports.F("err", err.Error()))
			}
		}
	}()

	// 订阅总线主题，转发到所有 client
	for _, topic := range pushTopics {
		t := topic
		ch := h.bus.Subscribe(t)
		go h.forwardLoop(ctx, t, ch)
	}

	port := ln.Addr().(*net.TCPAddr).Port
	if h.logger != nil {
		h.logger.Info("WebSocket Hub 已启动", ports.F("port", port))
	}
	return port, nil
}

// Stop 关闭 Hub（关闭 HTTP server 与所有 client）。
func (h *Hub) Stop() {
	if h.server != nil {
		_ = h.server.Shutdown(context.Background())
	}
	h.mu.Lock()
	for c := range h.clients {
		close(c.send)
		_ = c.conn.Close()
	}
	h.clients = map[*client]struct{}{}
	h.mu.Unlock()
}

// handleWS HTTP 升级到 WebSocket。
func (h *Hub) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{conn: conn, send: make(chan []byte, 128)}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	go h.writePump(c)
	go h.readPump(c)
}

// readPump 读取客户端消息（仅用于心跳/检测断线）。
func (h *Hub) readPump(c *client) {
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(1024)
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

// writePump 向客户端写消息。
func (h *Hub) writePump(c *client) {
	defer func() { _ = c.conn.Close() }()
	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}

// forwardLoop 把 EventBus 上某 topic 的消息转发到所有 client。
// metric.update 主题有 10Hz 限频，超频丢弃。
func (h *Hub) forwardLoop(ctx context.Context, topic string, ch <-chan any) {
	for {
		select {
		case <-ctx.Done():
			return
		case payload, ok := <-ch:
			if !ok {
				return
			}
			if topic == "metric.update" {
				if time.Since(h.lastMetricSent) < time.Duration(metricMinIntervalMS)*time.Millisecond {
					continue
				}
				h.lastMetricSent = time.Now()
			}
			msg, err := json.Marshal(map[string]any{
				"type": topic,
				"ts":   time.Now().Format(time.RFC3339Nano),
				"data": payload,
			})
			if err != nil {
				continue
			}
			h.broadcast(msg)
		}
	}
}

// broadcast 把字节消息推给所有 client（满则丢弃）。
func (h *Hub) broadcast(msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.send <- msg:
		default:
			// 客户端消费过慢，丢弃当前帧
		}
	}
}
