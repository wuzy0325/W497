package ports

import "time"

// IClock 时钟抽象。
//
// 抽象目的：在单元测试中可以注入假时钟，避免 time.Now / time.Sleep 直接依赖系统时间。
type IClock interface {
	// Now 当前时间。
	Now() time.Time
	// Sleep 阻塞 d 之后返回。
	Sleep(d time.Duration)
}
