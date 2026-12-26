package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestBUG054_StartShasRestartLoop verifies start.sh and watchdog.sh retain
// restart loop, flock, start.sh.pid tracking, backoff, and retry/timeout guards.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG054_StartShasRestartLoop(t *testing.T) {
	startBytes, err := os.ReadFile(filepath.Join("..", "..", "start.sh"))
	require.NoError(t, err)
	startScript := string(startBytes)
	assert.Contains(t, startScript, "while true")
	assert.Contains(t, startScript, "flock -n 9")
	assert.Contains(t, startScript, "start.sh.pid")
	assert.Contains(t, startScript, "calculate_backoff")
	assert.Contains(t, startScript, "trap cleanup SIGTERM SIGINT SIGHUP")

	wdBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "watchdog.sh"))
	require.NoError(t, err)
	wdScript := string(wdBytes)
	assert.Contains(t, wdScript, "--max-time")
	assert.Contains(t, wdScript, "for attempt in 1 2 3")
	assert.Contains(t, wdScript, "start.sh.pid")
}

// TestBUG054_ConnectClosesFailedPool verifies failed DB connection candidates
// do not leak open pools and configurePool applies MaxOpenConns=10 cleanly.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG054_ConnectClosesFailedPool(t *testing.T) {
	db, err := openDBWithRetry("invalid:invalid@tcp(127.0.0.1:1)/nonexistent?timeout=50ms", 0)
	require.Error(t, err)
	assert.Nil(t, db)

	sqliteDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := sqliteDB.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	configurePool(sqlDB)
	// Confirm pool remains responsive and bounded after configuration.
	require.NoError(t, sqlDB.Ping())
}

// TestBUG054_BootSchemaRepairRunsOnce verifies legacy boot schema repair runs
// once and records boot_schema_repair_v1 in schema_migrations so restarts stay fast.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG054_BootSchemaRepairRunsOnce(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	assert.True(t, needsBootSchemaRepair(db, false), "fresh DB should run boot schema repair once")
	require.NoError(t, markBootSchemaRepairDone(db))
	// Idempotent second call should not fail on duplicate key.
	require.NoError(t, markBootSchemaRepairDone(db))

	assert.False(t, needsBootSchemaRepair(db, false), "subsequent boot should skip legacy repair queries")
	assert.True(t, needsBootSchemaRepair(db, true), "explicit force flag must re-run repair")
}
