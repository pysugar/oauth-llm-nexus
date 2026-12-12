package db

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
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
	if err := db.AutoMigrate(&models.Config{}, &models.ModelPolicy{}, &models.ClientKey{}, &models.ModelPrice{}, &models.UsageRecord{}, &models.SpendCap{}, &models.ModelTag{}); err != nil {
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

func notifyRoutesChanged(database *gorm.DB) {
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

// GetAllModelRoutes returns all routes from database ordered by client_model and priority.
func GetAllModelRoutes(db *gorm.DB) []models.ModelRoute {
	var routes []models.ModelRoute
	db.Where("role = ?", "member").Order("client_model, priority asc, id asc").Find(&routes)
	return routes
}

type ModelRouting struct {
	Members   []models.ModelRoute
	Excludes  map[string]bool
	Discovery *string
	Strategy  string
}

// SelectModelProvider promotes the selected provider/model pair, creating it if necessary.
// Without a target model, it selects the provider's first active route by priority and ID.
func SelectModelProvider(db *gorm.DB, clientModel, targetProvider, targetModel, strategy string) error {
	clientModel = strings.TrimSpace(clientModel)
	targetProvider = NormalizeProvider(targetProvider)
	targetModel = strings.TrimSpace(targetModel)
	if clientModel == "" || targetProvider == "" {
		return fmt.Errorf("clientModel and targetProvider are required")
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		var existing []models.ModelRoute
		if err := tx.Where("client_model = ? AND role = ?", clientModel, "member").Order("priority asc, id asc").Find(&existing).Error; err != nil {
			return err
		}

		matches := func(row models.ModelRoute) bool {
			return NormalizeProvider(row.TargetProvider) == targetProvider && (targetModel == "" || row.TargetModel == targetModel)
		}
		selected := slices.IndexFunc(existing, func(row models.ModelRoute) bool { return row.IsActive && matches(row) })
		if selected < 0 {
			selected = slices.IndexFunc(existing, matches)
		}

		if selected < 0 {
			mapped := targetModel
			if mapped == "" {
				mapped = clientModel
			}
			row := models.ModelRoute{
				ClientModel:    clientModel,
				TargetProvider: targetProvider,
				TargetModel:    mapped,
				Priority:       0,
				IsActive:       true,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else {
			updates := map[string]any{
				"priority":  0,
				"is_active": true,
			}
			if err := tx.Model(&existing[selected]).Updates(updates).Error; err != nil {
				return err
			}
		}

		priority := 1
		for i := range existing {
			if i == selected {
				continue
			}
			if err := tx.Model(&existing[i]).Update("priority", priority).Error; err != nil {
				return err
			}
			priority++
		}
		if strategy != "" {
			return saveModelPolicy(tx, clientModel, strategy)
		}
		return nil
	})
	if err != nil {
		return err
	}
	notifyRoutesChanged(db)
	return nil
}

// SetModelPolicy persists the routing strategy for clientModel and publishes the change.
func SetModelPolicy(db *gorm.DB, clientModel, strategy string) error {
	if err := saveModelPolicy(db, clientModel, strategy); err != nil {
		return err
	}
	notifyRoutesChanged(db)
	return nil
}

func saveModelPolicy(tx *gorm.DB, clientModel, strategy string) error {
	clientModel = strings.TrimSpace(clientModel)
	strategy = strings.ToLower(strings.TrimSpace(strategy))
	if clientModel == "" || !models.ValidStrategy(strategy) {
		return fmt.Errorf("invalid client model or routing strategy %q", strategy)
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "client_model"}},
		DoUpdates: clause.AssignmentColumns([]string{"strategy", "updated_at"}),
	}).Create(&models.ModelPolicy{ClientModel: clientModel, Strategy: strategy}).Error
}

// SyncModelFailover appends discovered bindings and commits the routing policy atomically.
func SyncModelFailover(db *gorm.DB, client, strategy string, routes []models.ModelRoute) error {
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := saveModelPolicy(tx, client, strategy); err != nil {
			return err
		}
		var last int
		if err := tx.Model(&models.ModelRoute{}).Where("client_model = ? AND role = ?", client, "member").
			Select("COALESCE(MAX(priority), 0)").Scan(&last).Error; err != nil {
			return err
		}
		for _, row := range routes {
			row.Role = "member"
			row.Priority = last + 1
			result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "client_model"}, {Name: "target_provider"}, {Name: "target_model"}}, DoNothing: true}).Create(&row)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected > 0 {
				last++
			}
		}
		return nil
	})
	if err == nil {
		notifyRoutesChanged(db)
	}
	return err
}

// CreateModelRoute creates a new route and publishes the change
func CreateModelRoute(db *gorm.DB, route *models.ModelRoute) error {
	route.Role = "member"
	route.TargetProvider = NormalizeProvider(route.TargetProvider)
	if err := db.Create(route).Error; err != nil {
		return err
	}
	notifyRoutesChanged(db)
	return nil
}

// UpdateModelRoute updates a route and publishes the change
func UpdateModelRoute(db *gorm.DB, route *models.ModelRoute) error {
	route.Role = "member"
	route.TargetProvider = NormalizeProvider(route.TargetProvider)
	if err := db.Transaction(func(tx *gorm.DB) error {
		var current models.ModelRoute
		err := tx.Where("id = ? AND role = ?", route.ID, "member").First(&current).Error
		if err != nil {
			return err
		}
		route.ReasoningEffort = ""
		if err == nil && current.ClientModel == route.ClientModel &&
			NormalizeProvider(current.TargetProvider) == route.TargetProvider && current.TargetModel == route.TargetModel {
			route.ReasoningEffort = current.ReasoningEffort
		}
		return tx.Save(route).Error
	}); err != nil {
		return err
	}
	notifyRoutesChanged(db)
	return nil
}

// SetModelRouteReasoning updates only the candidate the caller inspected.
func SetModelRouteReasoning(db *gorm.DB, route models.ModelRoute, effort string) error {
	result := db.Model(&models.ModelRoute{}).
		Where("role = ?", "member").Where("id = ? AND client_model = ? AND target_provider = ? AND target_model = ?",
		route.ID, route.ClientModel, route.TargetProvider, route.TargetModel).
		Update("reasoning_effort", effort)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	notifyRoutesChanged(db)
	return nil
}

// DeleteModelRoute deletes a route and publishes the change
func DeleteModelRoute(db *gorm.DB, id uint) error {
	if err := db.Where("role = ?", "member").Delete(&models.ModelRoute{}, id).Error; err != nil {
		return err
	}
	notifyRoutesChanged(db)
	return nil
}

// ErrRouteOrderMismatch means a reorder did not name exactly the model's active routes, which
// happens when the page that sent it is out of date.
var ErrRouteOrderMismatch = errors.New("route order does not match the model's current routes")

// ReorderModelRoutes gives clientModel's active routes priorities 0..n-1 in the order of ids.
// ids must name every active route exactly once; inactive routes keep their place after them.
func ReorderModelRoutes(db *gorm.DB, clientModel string, ids []uint) error {
	clientModel = strings.TrimSpace(clientModel)
	err := db.Transaction(func(tx *gorm.DB) error {
		var rows []models.ModelRoute
		if err := tx.Where("client_model = ? AND role = ?", clientModel, "member").Order("priority asc, id asc").Find(&rows).Error; err != nil {
			return err
		}
		pos := make(map[uint]int, len(ids))
		for i, id := range ids {
			if _, dup := pos[id]; dup {
				return ErrRouteOrderMismatch
			}
			pos[id] = i
		}
		active := 0
		for _, row := range rows {
			if !row.IsActive {
				continue
			}
			active++
			if _, ok := pos[row.ID]; !ok {
				return ErrRouteOrderMismatch
			}
		}
		if active != len(ids) {
			return ErrRouteOrderMismatch
		}
		next := len(ids)
		for _, row := range rows {
			priority, ok := pos[row.ID]
			if !row.IsActive {
				priority, ok = next, true
				next++
			}
			if ok && priority != row.Priority {
				if err := tx.Model(&models.ModelRoute{}).Where("id = ?", row.ID).Update("priority", priority).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	notifyRoutesChanged(db)
	return nil
}

// DeleteModelAlias removes every route of clientModel and its routing policy, so the name falls
// back to catalog discovery. It returns how many routes were removed.
func DeleteModelAlias(db *gorm.DB, clientModel string) (int64, error) {
	clientModel = strings.TrimSpace(clientModel)
	if clientModel == "" {
		return 0, fmt.Errorf("client model is required")
	}
	var removed int64
	err := db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("client_model = ?", clientModel).Delete(&models.ModelRoute{})
		if res.Error != nil {
			return res.Error
		}
		removed = res.RowsAffected
		if tx.Migrator().HasTable(&models.ModelPolicy{}) {
			return tx.Where("client_model = ?", clientModel).Delete(&models.ModelPolicy{}).Error
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	notifyRoutesChanged(db)
	return removed, nil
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
		notifyRoutesChanged(db)
	}
	return stale, nil
}

// ResetModelRoutes clears all routes and re-seeds from YAML
func ResetModelRoutes(db *gorm.DB) error {
	if err := db.Where("role = ?", "member").Delete(&models.ModelRoute{}).Error; err != nil {
		return err
	}
	ensureModelRoutes(db)
	notifyRoutesChanged(db)
	return nil
}
