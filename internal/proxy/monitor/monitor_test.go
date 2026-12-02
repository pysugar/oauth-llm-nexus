package monitor

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"gorm.io/gorm"
)

func newMonitorTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:monitor-%s-%d?mode=memory&cache=shared", t.Name(), time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.AutoMigrate(&models.Config{}, &models.RequestLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestLoggingIsOnByDefault(t *testing.T) {
	t.Setenv("NEXUS_REQUEST_LOGGING", "")
	if !NewProxyMonitor(newMonitorTestDB(t)).IsEnabled() {
		t.Fatal("expected request logging on when nothing is saved")
	}
}

func TestLoggingEnvTurnsDefaultOff(t *testing.T) {
	t.Setenv("NEXUS_REQUEST_LOGGING", "off")
	if NewProxyMonitor(newMonitorTestDB(t)).IsEnabled() {
		t.Fatal("expected NEXUS_REQUEST_LOGGING=off to turn the default off")
	}
}

func TestLoggingSwitchSurvivesRestart(t *testing.T) {
	t.Setenv("NEXUS_REQUEST_LOGGING", "")
	db := newMonitorTestDB(t)
	if err := NewProxyMonitor(db).SaveEnabled(false); err != nil {
		t.Fatalf("save: %v", err)
	}
	if NewProxyMonitor(db).IsEnabled() {
		t.Fatal("expected the saved off switch to hold after a restart")
	}

	// A saved choice wins over the environment default.
	t.Setenv("NEXUS_REQUEST_LOGGING", "off")
	if err := NewProxyMonitor(db).SaveEnabled(true); err != nil {
		t.Fatalf("save: %v", err)
	}
	if !NewProxyMonitor(db).IsEnabled() {
		t.Fatal("expected the saved on switch to win over NEXUS_REQUEST_LOGGING=off")
	}
}

func seedLogs(t *testing.T, db *gorm.DB, n int, age time.Duration) {
	t.Helper()
	ts := time.Now().Add(-age).UnixMilli()
	rows := make([]models.RequestLog, n)
	for i := range rows {
		rows[i] = models.RequestLog{ID: fmt.Sprintf("%s-%d", age, i), Timestamp: ts, Status: 200}
	}
	if err := db.CreateInBatches(rows, 200).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func TestPruneDeletesOnlyExpiredLogsInBatches(t *testing.T) {
	db := newMonitorTestDB(t)
	pm := NewProxyMonitor(db)
	seedLogs(t, db, pruneBatch*2+7, 8*24*time.Hour) // more than two batches, all expired
	seedLogs(t, db, 3, 6*24*time.Hour)              // inside a 7-day window

	n, err := pm.Prune(7 * 24 * time.Hour)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if n != pruneBatch*2+7 {
		t.Fatalf("pruned %d, want %d", n, pruneBatch*2+7)
	}
	var left int64
	db.Model(&models.RequestLog{}).Count(&left)
	if left != 3 {
		t.Fatalf("%d logs left, want the 3 recent ones", left)
	}
	if got := pm.GetStats().TotalRequests; got != 3 {
		t.Fatalf("stats total %d after prune, want 3", got)
	}
}

func TestZeroRetentionKeepsEverything(t *testing.T) {
	db := newMonitorTestDB(t)
	pm := NewProxyMonitor(db)
	seedLogs(t, db, 5, 400*24*time.Hour)
	pm.StartRetention(t.Context(), 0)
	if n, _ := pm.Prune(0); n != 0 {
		t.Fatalf("pruned %d with zero retention", n)
	}
	if pm.RetentionDays() != 0 {
		t.Fatalf("retention days %d, want 0", pm.RetentionDays())
	}
}
