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
