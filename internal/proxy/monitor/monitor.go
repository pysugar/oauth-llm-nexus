package monitor

import (
	"context"
	"log"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// MaxRequestBodySize limits request body storage to 1MB
	MaxRequestBodySize = 1024 * 1024
	// MaxResponseBodySize limits response body storage to 512KB
	MaxResponseBodySize = 512 * 1024
	// MaxMemoryLogs limits in-memory log cache
	MaxMemoryLogs = 100
	// loggingConfigKey is the models.Config row that remembers the request logging switch.
	loggingConfigKey = "request_logging"
	// pruneInterval is how often expired request logs are deleted.
	pruneInterval = 6 * time.Hour
	// pruneBatch bounds each delete so a large first prune never holds the write lock for long.
	pruneBatch = 500
)

// ProxyMonitor manages API request logging and statistics
type ProxyMonitor struct {
	db        *gorm.DB
	enabled   atomic.Bool
	retention atomic.Int64 // time.Duration; 0 keeps every log

	// In-memory cache for recent logs (thread-safe)
	recentLogs []models.RequestLog
	logsMu     sync.RWMutex

	// In-memory stats (updated atomically)
	totalRequests atomic.Int64
	successCount  atomic.Int64
	errorCount    atomic.Int64
}

// NewProxyMonitor creates a new ProxyMonitor instance
func NewProxyMonitor(db *gorm.DB) *ProxyMonitor {
	pm := &ProxyMonitor{
		db:         db,
		recentLogs: make([]models.RequestLog, 0, MaxMemoryLogs),
	}

	// Auto-migrate the RequestLog table
	if err := db.AutoMigrate(&models.RequestLog{}); err != nil {
		log.Printf("[Monitor] Failed to migrate RequestLog table: %v", err)
	}

	// Load initial stats from DB
	pm.loadStatsFromDB()

	pm.enabled.Store(pm.initialEnabled())

	return pm
}

// initialEnabled decides the switch at startup: a saved choice wins, then NEXUS_REQUEST_LOGGING
// (off/false/0/no turns logging off), and otherwise logging is on.
func (pm *ProxyMonitor) initialEnabled() bool {
	var rows []models.Config
	if err := pm.db.Where("key = ?", loggingConfigKey).Limit(1).Find(&rows).Error; err != nil {
		log.Printf("[Monitor] Failed to load logging switch: %v", err)
	} else if len(rows) > 0 {
		if v, err := strconv.ParseBool(strings.TrimSpace(rows[0].Value)); err == nil {
			return v
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NEXUS_REQUEST_LOGGING"))) {
	case "off", "false", "0", "no":
		return false
	}
	return true
}

// SaveEnabled sets the switch and saves it, so it survives a restart.
func (pm *ProxyMonitor) SaveEnabled(enabled bool) error {
	if err := pm.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&models.Config{Key: loggingConfigKey, Value: strconv.FormatBool(enabled)}).Error; err != nil {
		return err
	}
	pm.SetEnabled(enabled)
	return nil
}

// SetEnabled enables or disables request logging
func (pm *ProxyMonitor) SetEnabled(enabled bool) {
	pm.enabled.Store(enabled)
	log.Printf("[Monitor] Logging %s", map[bool]string{true: "enabled", false: "disabled"}[enabled])
}

// IsEnabled returns whether logging is enabled
func (pm *ProxyMonitor) IsEnabled() bool {
	return pm.enabled.Load()
}

// LogHTTPRequest records provenance from the authenticated request and the socket peer.
func (pm *ProxyMonitor) LogHTTPRequest(r *http.Request, entry models.RequestLog) {
	entry.Method = r.Method
	entry.URL = r.URL.EscapedPath() // Gemini clients can send their credentials in the query string.
	if caller := clientkey.FromContext(r.Context()); caller != nil {
		entry.CallerName = caller.Name
		entry.CallerID = caller.ID
	}
	if peer, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		entry.PeerIP = peer.Addr().Unmap().WithZone("").String()
	}
	agent := strings.TrimSpace(r.UserAgent())
	if len(agent) > 256 {
		agent = agent[:256]
	}
	entry.UserAgent = agent
	entry.UpstreamTimings = UpstreamTimings(r, entry.Status)
	pm.LogRequest(entry)
}

// LogRequest logs an API request (async, non-blocking)
func (pm *ProxyMonitor) LogRequest(logEntry models.RequestLog) {
	if !pm.IsEnabled() {
		return
	}

	// Generate ID if not set
	if logEntry.ID == "" {
		logEntry.ID = uuid.New().String()
	}

	// Set timestamp if not set
	if logEntry.Timestamp == 0 {
		logEntry.Timestamp = time.Now().UnixMilli()
	}

	// Truncate bodies if too large
	if len(logEntry.RequestBody) > MaxRequestBodySize {
		logEntry.RequestBody = logEntry.RequestBody[:MaxRequestBodySize] + "...[truncated]"
	}
	if len(logEntry.UpstreamBody) > MaxRequestBodySize {
		logEntry.UpstreamBody = logEntry.UpstreamBody[:MaxRequestBodySize] + "...[truncated]"
	}
	if len(logEntry.ResponseBody) > MaxResponseBodySize {
		logEntry.ResponseBody = logEntry.ResponseBody[:MaxResponseBodySize] + "...[truncated]"
	}

	// Update in-memory stats
	pm.totalRequests.Add(1)
	if logEntry.Status >= 200 && logEntry.Status < 400 {
		pm.successCount.Add(1)
	} else {
		pm.errorCount.Add(1)
	}

	// Add to in-memory cache
	pm.logsMu.Lock()
	pm.recentLogs = append([]models.RequestLog{logEntry}, pm.recentLogs...)
	if len(pm.recentLogs) > MaxMemoryLogs {
		pm.recentLogs = pm.recentLogs[:MaxMemoryLogs]
	}
	pm.logsMu.Unlock()

	// Async save to DB
	go func(entry models.RequestLog) {
		if err := pm.db.Create(&entry).Error; err != nil {
			log.Printf("[Monitor] Failed to save log: %v", err)
		}
	}(logEntry)
}

// StartRetention deletes request logs older than retention now and then every six hours until
// ctx ends. A retention of zero or less keeps every log.
func (pm *ProxyMonitor) StartRetention(ctx context.Context, retention time.Duration) {
	if retention <= 0 {
		return
	}
	pm.retention.Store(int64(retention))
	go func() {
		pm.Prune(retention)
		t := time.NewTicker(pruneInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pm.Prune(retention)
			}
		}
	}()
}

// RetentionDays reports how many days of request logs are kept (0 = all of them).
func (pm *ProxyMonitor) RetentionDays() int {
	return int(time.Duration(pm.retention.Load()) / (24 * time.Hour))
}

// Prune deletes request logs older than retention, a batch at a time, and returns how many it
// removed.
func (pm *ProxyMonitor) Prune(retention time.Duration) (int64, error) {
	if retention <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-retention).UnixMilli()
	var total int64
	for {
		res := pm.db.Exec("DELETE FROM request_logs WHERE id IN (SELECT id FROM request_logs WHERE timestamp < ? LIMIT ?)", cutoff, pruneBatch)
		if res.Error != nil {
			log.Printf("[Monitor] Failed to prune request logs: %v", res.Error)
			return total, res.Error
		}
		total += res.RowsAffected
		if res.RowsAffected < pruneBatch {
			break
		}
	}
	if total > 0 {
		log.Printf("[Monitor] Pruned %d request logs older than %s", total, retention)
		pm.loadStatsFromDB()
	}
	return total, nil
}

// Get returns the log entry with id, or nil.
func (pm *ProxyMonitor) Get(id string) *models.RequestLog {
	var rows []models.RequestLog
	if err := pm.db.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		log.Printf("[Monitor] Failed to read log %s: %v", id, err)
	}
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

// GetLogs returns recent request logs with optional time filter
func (pm *ProxyMonitor) GetLogs(limit int, sinceMinutes int) []models.RequestLog {
	if limit <= 0 {
		limit = 100
	}

	var logs []models.RequestLog
	query := pm.db.Order("timestamp DESC").Limit(limit)

	// Apply time filter if specified
	if sinceMinutes > 0 {
		sinceTime := time.Now().Add(-time.Duration(sinceMinutes) * time.Minute).UnixMilli()
		query = query.Where("timestamp >= ?", sinceTime)
	}

	if err := query.Find(&logs).Error; err != nil {
		log.Printf("[Monitor] Failed to get logs from DB: %v", err)
		// Fallback to memory
		pm.logsMu.RLock()
		defer pm.logsMu.RUnlock()
		if limit > len(pm.recentLogs) {
			limit = len(pm.recentLogs)
		}
		return pm.recentLogs[:limit]
	}
	return logs
}

// GetLogsWithPagination returns logs with pagination support for history view
func (pm *ProxyMonitor) GetLogsWithPagination(page, pageSize int, search string) ([]models.RequestLog, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 100
	}

	var logs []models.RequestLog
	var total int64

	query := pm.db.Model(&models.RequestLog{})

	// Apply search filter
	if search != "" {
		searchPattern := "%" + search + "%"
		query = query.Where(`model LIKE @q OR provider LIKE @q OR url LIKE @q OR account_email LIKE @q OR error LIKE @q
			OR caller_name LIKE @q OR peer_ip LIKE @q OR user_agent LIKE @q`, map[string]interface{}{"q": searchPattern})
	}

	// Count total
	query.Count(&total)

	// Get page
	offset := (page - 1) * pageSize
	if err := query.Order("timestamp DESC").Offset(offset).Limit(pageSize).Find(&logs).Error; err != nil {
		log.Printf("[Monitor] Failed to get logs with pagination: %v", err)
		return nil, 0
	}

	return logs, total
}

// GetStats returns aggregated request statistics
func (pm *ProxyMonitor) GetStats() models.RequestStats {
	return models.RequestStats{
		TotalRequests: pm.totalRequests.Load(),
		SuccessCount:  pm.successCount.Load(),
		ErrorCount:    pm.errorCount.Load(),
	}
}

// Clear clears all logs from memory and database
func (pm *ProxyMonitor) Clear() error {
	// Clear memory
	pm.logsMu.Lock()
	pm.recentLogs = pm.recentLogs[:0]
	pm.logsMu.Unlock()

	// Reset stats
	pm.totalRequests.Store(0)
	pm.successCount.Store(0)
	pm.errorCount.Store(0)

	// Clear DB
	if err := pm.db.Exec("DELETE FROM request_logs").Error; err != nil {
		log.Printf("[Monitor] Failed to clear logs: %v", err)
		return err
	}

	log.Printf("[Monitor] All logs cleared")
	return nil
}

// loadStatsFromDB loads initial statistics from database
func (pm *ProxyMonitor) loadStatsFromDB() {
	var total, success, errors int64

	pm.db.Model(&models.RequestLog{}).Count(&total)
	pm.db.Model(&models.RequestLog{}).Where("status >= 200 AND status < 400").Count(&success)
	pm.db.Model(&models.RequestLog{}).Where("status < 200 OR status >= 400").Count(&errors)

	pm.totalRequests.Store(total)
	pm.successCount.Store(success)
	pm.errorCount.Store(errors)

	log.Printf("[Monitor] Loaded stats: total=%d, success=%d, errors=%d", total, success, errors)
}
