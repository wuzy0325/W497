package persistence

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// 验证 Open + Migrate 可建立完整 schema。
func TestOpenAndMigrate(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	db, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	require.NoError(t, Migrate(db))

	// 检查关键表存在
	for _, name := range []string{"task", "point_result", "sample_raw", "event_log", "config"} {
		row := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", name)
		var got string
		require.NoError(t, row.Scan(&got), "表 %s 应存在", name)
		require.Equal(t, name, got)
	}
}

// 验证 Migrate 多次执行是幂等的。
func TestMigrate_Idempotent(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	require.NoError(t, Migrate(db))
	require.NoError(t, Migrate(db))
}
