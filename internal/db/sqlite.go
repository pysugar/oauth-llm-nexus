package db

import (
	"crypto/rand"
	"encoding/hex"

	"log"
	"os"

	"strings"
	"sync"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/util"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// InitDB initializes the SQLite database connection and runs migrations.
func InitDB(dbPath string) (*gorm.DB, error) {
	gormLogLevel := logger.Warn
	if util.IsVerbose() {
		gormLogLevel = logger.Info
	}
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(gormLogLevel),
	})
	if err != nil {
		return nil, err
	}

	// Auto-migrate all models
	if err := db.AutoMigrate(&models.Config{}, &models.ModelPolicy{}, &models.ClientKey{}, &models.ModelPrice{}, &models.UsageRecord{}, &models.SpendCap{}, &models.ModelTag{}, &models.ModelCheck{}); err != nil {
		return nil, err
	}
	if err := migrateModelRoutes(db); err != nil {
		return nil, err
	}

	if err := ensureAPIKey(db); err != nil {
		return nil, err
	}

	// Ensure model routes are seeded from YAML if empty
	ensureModelRoutes(db)

	return db, nil
}

func migrateModelRoutes(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.ModelRoute{}); err != nil {
			return err
		}
		return tx.Exec("DROP INDEX IF EXISTS idx_model_provider").Error
	})
}

const legacyAPIKeyConfig = "api_key"

// ensureAPIKey creates the legacy credential on first run. An empty row is an explicit revocation.
func ensureAPIKey(db *gorm.DB) error {
	apiKey, err := generateLegacyAPIKey()
	if err != nil {
		return err
	}
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.Config{Key: legacyAPIKeyConfig, Value: apiKey})
	if result.Error == nil && result.RowsAffected != 0 {
		log.Print("Generated initial legacy API key")
	}
	return result.Error
}

// Cache present rows, including the empty revocation marker. Serialize cache fills with writes.
var apiKeyCache sync.Map // map[*gorm.DB]string
var apiKeyMu sync.Mutex

// InvalidateAPIKeyCache drops the memoized API key for db after an out-of-band update.
func InvalidateAPIKeyCache(db *gorm.DB) {
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	apiKeyCache.Delete(db)
}

// GetAPIKey retrieves the API key from database
func GetAPIKey(db *gorm.DB) string {
	key, _ := LegacyAPIKey(db)
	return key
}

// LegacyAPIKey returns the key and whether inference must require credentials even without named keys.
func LegacyAPIKey(db *gorm.DB) (key string, required bool) {
	if v, ok := apiKeyCache.Load(db); ok {
		return v.(string), true
	}
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	if v, ok := apiKeyCache.Load(db); ok {
		return v.(string), true
	}

	var config models.Config
	result := db.Where("key = ?", legacyAPIKeyConfig).Limit(1).Find(&config)
	if result.Error != nil {
		return "", true
	}
	if result.RowsAffected == 0 {
		return "", false
	}
	apiKeyCache.Store(db, config.Value)
	return config.Value, true
}

func generateLegacyAPIKey() (string, error) {
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return "", err
	}
	return "sk-" + hex.EncodeToString(keyBytes), nil
}

// RegenerateAPIKey rotates the legacy API key and returns the newly persisted secret.
func RegenerateAPIKey(db *gorm.DB) (string, error) {
	key, err := generateLegacyAPIKey()
	if err != nil {
		return "", err
	}
	if err := setLegacyAPIKey(db, key); err != nil {
		return "", err
	}
	return key, nil
}

// DeleteAPIKey revokes the legacy credential while keeping authentication required after restart.
func DeleteAPIKey(db *gorm.DB) error {
	return setLegacyAPIKey(db, "")
}

func setLegacyAPIKey(db *gorm.DB, key string) error {
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	if err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&models.Config{Key: legacyAPIKeyConfig, Value: key}).Error; err != nil {
		return err
	}
	apiKeyCache.Store(db, key)
	return nil
}

// ================= Model Routes =================

// YAMLRoute represents a single route entry in YAML
type YAMLRoute struct {
	Client   string `yaml:"client"`   // Client-facing model name
	Provider string `yaml:"provider"` // Backend provider (e.g., "google", "openai", "deepseek")
	Target   string `yaml:"target"`   // Backend model name
	Priority int    `yaml:"priority"` // Optional ordering priority (lower wins)
}

// YAMLConfig represents the structure of model_routes.yaml
type YAMLConfig struct {
	Routes []YAMLRoute `yaml:"routes"`
}

// ensureModelRoutes seeds model routes from YAML if table is empty
func ensureModelRoutes(db *gorm.DB) {
	var count int64
	db.Model(&models.ModelRoute{}).Where("role = ?", "member").Count(&count)

	if count > 0 {
		return
	}

	// Try to load from config file - check multiple locations
	homeDir, _ := os.UserHomeDir()
	configPaths := []string{
		"config/model_routes.yaml",
		"/etc/nexus/model_routes.yaml",
		"/opt/homebrew/etc/nexus/model_routes.yaml",
		"/usr/local/etc/nexus/model_routes.yaml",
	}
	// Add home directory paths
	if homeDir != "" {
		configPaths = append(configPaths,
			homeDir+"/.config/nexus/model_routes.yaml",
			homeDir+"/.nexus/model_routes.yaml",
		)
	}

	var data []byte
	var err error
	for _, path := range configPaths {
		data, err = os.ReadFile(path)
		if err == nil {
			log.Printf("📦 Loading model routes from: %s", path)
			break
		}
	}

	if data == nil {
		return
	}

	var config YAMLConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		log.Printf("❌ Failed to parse model_routes.yaml: %v", err)
		return
	}

	// Only seed targets declared in the active provider configuration.
	for _, route := range config.Routes {
		provider := NormalizeProvider(route.Provider)
		if err := ValidateRouteProvider(route.Client, provider); err != nil {
			continue
		}
		db.Create(&models.ModelRoute{
			ClientModel:    route.Client,
			TargetProvider: provider,
			TargetModel:    route.Target,
			Priority:       route.Priority,
			IsActive:       true,
		})
	}

}

// LoadRoutingConfig reads bindings and policies from the same transaction.
func LoadRoutingConfig(tx *gorm.DB) (map[string]ModelRouting, error) {
	var rows []models.ModelRoute
	if err := tx.Where("is_active = ?", true).Order("priority asc, id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]ModelRouting, len(rows))
	for _, row := range rows {
		row.TargetProvider = NormalizeProvider(row.TargetProvider)
		cfg := out[row.ClientModel]
		cfg.Strategy = models.StrategyFailover
		if row.Role == "exclude" {
			if cfg.Excludes == nil {
				cfg.Excludes = make(map[string]bool)
			}
			cfg.Excludes[row.TargetProvider] = true
		} else {
			cfg.Members = append(cfg.Members, row)
		}
		out[row.ClientModel] = cfg
	}
	var policies []models.ModelPolicy
	if err := tx.Find(&policies).Error; err != nil {
		return nil, err
	}
	for _, row := range policies {
		cfg := out[row.ClientModel]
		cfg.Strategy = normalizePolicyStrategy(row.Strategy)
		cfg.Discovery = row.Discovery
		out[row.ClientModel] = cfg
	}
	return out, nil
}

// The plugin belongs to one GORM configuration, including its WithContext sessions.
type routingObserver struct{ publish func() }

func (routingObserver) Name() string              { return "nexus:routing" }
func (routingObserver) Initialize(*gorm.DB) error { return nil }

// ObserveRouting binds the compiler before the gateway accepts requests.
func ObserveRouting(database *gorm.DB, publish func()) {
	observer := routingObserver{publish}
	database.Config.Plugins[observer.Name()] = observer
}

// NotifyRoutesChanged publishes committed changes to the compiler.
func NotifyRoutesChanged(database *gorm.DB) {
	if observer, ok := database.Config.Plugins[(routingObserver{}).Name()].(routingObserver); ok {
		observer.publish()
	}
}

func normalizePolicyStrategy(s string) string {
	if norm := strings.ToLower(strings.TrimSpace(s)); models.ValidStrategy(norm) {
		return norm
	}
	return models.StrategyFailover
}

type ModelRouting struct {
	Members   []models.ModelRoute
	Excludes  map[string]bool
	Discovery *string
	Strategy  string
}

// DeleteRoutesWithoutProvider removes routes whose target provider fails registered and returns
// them, so a removed backend leaves no dead bindings behind.
func DeleteRoutesWithoutProvider(db *gorm.DB, registered func(providerID string) bool) ([]models.ModelRoute, error) {
	var stale []models.ModelRoute
	err := db.Transaction(func(tx *gorm.DB) error {
		var rows []models.ModelRoute
		if err := tx.Find(&rows).Error; err != nil {
			return err
		}
		ids := make([]uint, 0)
		for _, row := range rows {
			if !registered(NormalizeProvider(row.TargetProvider)) {
				stale = append(stale, row)
				ids = append(ids, row.ID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		return tx.Delete(&models.ModelRoute{}, ids).Error
	})
	if err != nil {
		return nil, err
	}
	if len(stale) > 0 {
		NotifyRoutesChanged(db)
	}
	return stale, nil
}
