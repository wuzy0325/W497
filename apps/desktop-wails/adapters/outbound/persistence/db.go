// Package persistence 提供 W497 系统 SQLite 持久化能力。
//
// 设计要点：
//   - 使用 modernc.org/sqlite 纯 Go 驱动，零 CGO，便于跨平台编译
//   - 启动时通过 embed FS 加载 migrations 目录下所有 .sql 文件并按文件名顺序执行
//   - DB 文件路径由调用方决定，默认推荐 %APPDATA%/W497/data.db
package persistence

import (
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strings"

	// 注册 modernc.org/sqlite 驱动，sql.Open("sqlite", ...)
	_ "modernc.org/sqlite"
)

// migrationsFS 嵌入迁移脚本（在编译时打包）。
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open 打开 SQLite 数据库连接并 ping 验证可用性。
func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("SQLite ping 失败: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("启用 SQLite 外键约束失败: %w", err)
	}
	return db, nil
}

// Migrate 按文件名升序顺序执行所有迁移脚本。
//
// 注意：当前版本不记录已执行版本号（v2 仅一份脚本，IF NOT EXISTS 保证幂等）；
// 待后续迁移文件增多时，再引入 schema_version 表追踪版本。
func Migrate(db *sql.DB) error {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("读取迁移目录失败: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		buf, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("读取迁移 %s 失败: %w", name, err)
		}
		if _, err := db.Exec(string(buf)); err != nil {
			return fmt.Errorf("执行迁移 %s 失败: %w", name, err)
		}
	}
	return nil
}
