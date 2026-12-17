package p1604

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// effectiveDeadline 返回 timeout 与 ctx 截止时间中更早的一个。
func effectiveDeadline(ctx context.Context, timeout time.Duration) time.Time {
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		return ctxDeadline
	}
	return deadline
}

// watchdogClose 在 timeout 后强制关闭 conn，作为 Windows 上 SetDeadline 失效时的硬兜底。
//
// 返回的停止函数用于取消 watchdog：返回 true 表示到期前已取消，false 表示已触发关闭。
func watchdogClose(conn net.Conn, timeout time.Duration) func() bool {
	var mu sync.Mutex
	fired := false
	finished := false
	timer := time.AfterFunc(timeout, func() {
		mu.Lock()
		if finished {
			mu.Unlock()
			return
		}
		fired = true
		mu.Unlock()
		_ = conn.Close()
	})
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		if finished {
			return !fired
		}
		finished = true
		timer.Stop()
		return !fired
	}
}

// sendDirect 发送纯 ASCII 命令（不附加换行符），写 deadline 仅在本次写期间生效。
func (c *client) sendDirect(ctx context.Context, cmd string, timeout time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := c.conn.SetWriteDeadline(effectiveDeadline(ctx, timeout)); err != nil {
		return err
	}
	defer func() { _ = c.conn.SetWriteDeadline(time.Time{}) }()
	_, err := io.WriteString(c.conn, cmd)
	return err
}

// readFrameTimeout 在指定超时内读取一帧长度前缀响应。
func (c *client) readFrameTimeout(ctx context.Context, timeout time.Duration) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := c.conn.SetReadDeadline(effectiveDeadline(ctx, timeout)); err != nil {
		return nil, err
	}
	defer func() { _ = c.conn.SetReadDeadline(time.Time{}) }()
	return c.reader.ReadFrame()
}

// readLoop 后台读取数据流帧与 ASCII 命令响应，直到主动停止或连接失效。
//
// 单帧解析失败（如异常残留帧）不终止连接，继续读取下一帧；
// 读超时用于周期性检查停止信号，超过 noDataTimeout 无任何数据则判定连接失效。
func (c *client) readLoop() {
	defer close(c.doneCh)
	defer func() { _ = c.conn.SetReadDeadline(time.Time{}) }()

	lastData := time.Now()
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		_ = c.conn.SetReadDeadline(time.Now().Add(readTimeout))
		payload, err := c.reader.ReadFrame()
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				if time.Since(lastData) > noDataTimeout {
					c.setFatal(fmt.Errorf("p1604: 超过 %s 未收到数据帧", noDataTimeout))
					return
				}
				continue
			}
			select {
			case <-c.stopCh:
				return
			default:
			}
			c.setFatal(fmt.Errorf("p1604: 读取数据流失败: %w", err))
			return
		}
		if len(payload) == 0 {
			continue
		}
		if isASCIIFrame(payload) {
			c.deliverResponse(payload)
			continue
		}
		values, err := parseStreamFrame(payload)
		if err != nil {
			continue
		}
		unit, unitConfirmed := c.UnitState()
		snapshot := Snapshot{
			Timestamp:     time.Now(),
			Values:        values,
			Unit:          unit,
			UnitConfirmed: unitConfirmed,
		}
		c.latestMu.Lock()
		c.latest = &snapshot
		c.latestMu.Unlock()
		lastData = time.Now()
		select {
		case c.notify <- struct{}{}:
		default:
		}
	}
}

// deliverResponse 把 ASCII 响应帧投递给等待中的命令（若有）。
func (c *client) deliverResponse(payload []byte) {
	c.pendingMu.Lock()
	ch := c.pending
	c.pendingMu.Unlock()
	if ch == nil {
		return
	}
	copied := append([]byte(nil), payload...)
	select {
	case ch <- copied:
	default:
	}
}

// FatalErr 返回后台读循环记录的连接级错误（nil 表示连接仍正常）。
func (c *client) FatalErr() error {
	c.fatalMu.Lock()
	defer c.fatalMu.Unlock()
	return c.fatalErr
}

func (c *client) setFatal(err error) {
	c.fatalMu.Lock()
	if c.fatalErr == nil {
		c.fatalErr = err
	}
	c.fatalMu.Unlock()
	select {
	case c.notify <- struct{}{}:
	default:
	}
}
