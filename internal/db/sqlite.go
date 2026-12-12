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

var (
	orderedRoutesCache  = make(map[string][]models.ModelRoute)
	modelPolicyCache    = make(map[string]string)
	modelRouteCacheLock sync.RWMutex
	routeVersion        uint64
	routeHooks          = make(map[*func()]struct{})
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
	db.Model(&models.ModelRoute{}).Count(&count)

	if count > 0 {
		// Already has data, just load cache
		loadModelRouteCache(db)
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
		loadModelRouteCache(db)
		return
	}

	var config YAMLConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		log.Printf("❌ Failed to parse model_routes.yaml: %v", err)
		loadModelRouteCache(db)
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

	loadModelRouteCache(db)
}

// RefreshModelRouteCache reloads active routes and model policies into memory.
func RefreshModelRouteCache(db *gorm.DB) {
	loadModelRouteCache(db)
}

func loadModelRouteCache(db *gorm.DB) {
	modelRouteCacheLock.Lock()
	var hooks []func()
	defer func() {
		modelRouteCacheLock.Unlock()
		for _, hook := range hooks {
			hook()
		}
	}()
	var routes []models.ModelRoute
	policies := make(map[string]string)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("is_active = ?", true).Order("priority asc, id asc").Find(&routes).Error; err != nil {
			return err
		}
		if !tx.Migrator().HasTable(&models.ModelPolicy{}) {
			return nil
		}
		var policyRows []models.ModelPolicy
		if err := tx.Find(&policyRows).Error; err != nil {
			return err
		}
		for _, p := range policyRows {
			policies[p.ClientModel] = normalizePolicyStrategy(p.Strategy)
		}
		return nil
	}); err != nil {
		log.Printf("Cannot reload model routes: %v", err)
		return
	}

	routeVersion++
	for hook := range routeHooks {
		hooks = append(hooks, *hook)
	}
	orderedRoutesCache = make(map[string][]models.ModelRoute)
	modelPolicyCache = policies

	for _, r := range routes {
		r.TargetProvider = NormalizeProvider(r.TargetProvider)
		orderedRoutesCache[r.ClientModel] = append(orderedRoutesCache[r.ClientModel], r)
		log.Printf("  - %s -> %s (%s, priority=%d)", r.ClientModel, r.TargetModel, r.TargetProvider, r.Priority)
	}
	log.Printf("📋 Loaded %d model routes into cache", len(routes))
}

func normalizePolicyStrategy(s string) string {
	if norm := strings.ToLower(strings.TrimSpace(s)); models.ValidStrategy(norm) {
		return norm
	}
	return models.StrategyFailover
}

// GetModelRoute returns the first active target for a client model and provider.
func GetModelRoute(clientModel, targetProvider string) string {
	return GetProviderModelRoute(clientModel, targetProvider).TargetModel
}

// GetProviderModelRoute returns the first active binding for a client model and provider.
func GetProviderModelRoute(clientModel, targetProvider string) models.ModelRoute {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	targetProvider = NormalizeProvider(targetProvider)
	for _, route := range orderedRoutesCache[clientModel] {
		if route.TargetProvider == targetProvider {
			return route
		}
	}
	return models.ModelRoute{}
}

// ResolveModel returns the target model for a given client model and target provider
// If no mapping exists, returns the client model as-is (passthrough)
func ResolveModel(clientModel, targetProvider string) string {
	target := GetModelRoute(clientModel, targetProvider)
	if target != "" {
		log.Printf("🗺️ Model mapping: %s -> %s (provider: %s)", clientModel, target, targetProvider)
		return target
	}
	// Passthrough: no mapping found, use client model directly
	return clientModel
}

// ResolveModelWithProvider returns (targetModel, provider) for a given client model.
// Deprecated: prefer ResolveModelWithProviderForProtocol to enforce protocol/provider compatibility.
// This helper is retained for compatibility with tests and probe endpoints.
// An invalid binding has no target provider.
func ResolveModelWithProvider(clientModel string) (targetModel, provider string) {
	targetModel, provider, err := ResolveModelWithProviderForProtocol(clientModel, "")
	if err != nil {
		log.Printf("⚠️ Model routing invalid for %s: %v", clientModel, err)
		return clientModel, ""
	}
	return targetModel, provider
}

// ResolveModelWithProviderForProtocol resolves the first active route by priority and ID,
// then validates model-prefix policy and protocol/provider compatibility.
func ResolveModelWithProviderForProtocol(clientModel string, protocol string) (targetModel, provider string, err error) {
	clientModel = strings.TrimSpace(clientModel)
	if clientModel == "" {
		return "", "", fmt.Errorf("client model is required")
	}

	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()

	targetModel = clientModel

	if routes := orderedRoutesCache[clientModel]; len(routes) > 0 {
		provider, targetModel = routes[0].TargetProvider, routes[0].TargetModel
	}

	if err := ValidateRouteProvider(clientModel, provider); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(protocol) != "" {
		if err := ValidateProviderForProtocol(provider, protocol); err != nil {
			return "", "", err
		}
	}

	log.Printf("🗺️ Model routing: %s -> %s (provider: %s, protocol: %s)", clientModel, targetModel, provider, normalizeProtocolForLog(protocol))
	return targetModel, provider, nil
}

func normalizeProtocolForLog(protocol string) string {
	p := strings.TrimSpace(strings.ToLower(protocol))
	if p == "" {
		return "any"
	}
	return p
}

// GetAllModelRoutes returns all routes from database ordered by client_model and priority.
func GetAllModelRoutes(db *gorm.DB) []models.ModelRoute {
	var routes []models.ModelRoute
	db.Order("client_model, priority asc, id asc").Find(&routes)
	return routes
}

// GetModelCandidates returns ordered active candidate routes for clientModel.
func GetModelCandidates(clientModel string) []models.ModelRoute {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	return slices.Clone(orderedRoutesCache[clientModel])
}

type ModelRouting struct {
	Candidates []models.ModelRoute
	Strategy   string
}

// GetModelRouting returns the candidates and policy from the same cache snapshot.
func GetModelRouting(clientModel string) ModelRouting {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	return modelRoutingLocked(clientModel)
}

// GetAllModelRouting returns snapshots for all aliases with active candidates or policies.
func GetAllModelRouting() map[string]ModelRouting {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	return allRoutingLocked()
}

func ObserveRouting(hook func()) func() {
	modelRouteCacheLock.Lock()
	routeHooks[&hook] = struct{}{}
	modelRouteCacheLock.Unlock()
	return func() { modelRouteCacheLock.Lock(); delete(routeHooks, &hook); modelRouteCacheLock.Unlock() }
}

func RoutingVersion() uint64 {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	return routeVersion
}

func RoutingSnapshot() (map[string]ModelRouting, uint64) {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	return allRoutingLocked(), routeVersion
}

func allRoutingLocked() map[string]ModelRouting {
	out := make(map[string]ModelRouting, len(orderedRoutesCache)+len(modelPolicyCache))
	for model := range orderedRoutesCache {
		out[model] = modelRoutingLocked(model)
	}
	for model, strategy := range modelPolicyCache {
		if _, exists := out[model]; !exists {
			out[model] = ModelRouting{Strategy: strategy}
		}
	}
	return out
}

func modelRoutingLocked(clientModel string) ModelRouting {
	return ModelRouting{Candidates: slices.Clone(orderedRoutesCache[clientModel]), Strategy: modelPolicyLocked(clientModel)}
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
		if err := tx.Where("client_model = ?", clientModel).Order("priority asc, id asc").Find(&existing).Error; err != nil {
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
	loadModelRouteCache(db)
	return nil
}

// GetModelPolicy returns the routing strategy ("failover" or "pinned") for clientModel.
func GetModelPolicy(clientModel string) string {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	return modelPolicyLocked(clientModel)
}

func modelPolicyLocked(clientModel string) string {
	if s, ok := modelPolicyCache[clientModel]; ok && s != "" {
		return s
	}
	return models.StrategyFailover
}

// GetAllModelPolicies returns all configured per-model strategies.
func GetAllModelPolicies() map[string]string {
	modelRouteCacheLock.RLock()
	defer modelRouteCacheLock.RUnlock()
	out := make(map[string]string, len(modelPolicyCache))
	for k, v := range modelPolicyCache {
		out[k] = v
	}
	return out
}

// SetModelPolicy persists the routing strategy for clientModel and updates the cache.
func SetModelPolicy(db *gorm.DB, clientModel, strategy string) error {
	if err := saveModelPolicy(db, clientModel, strategy); err != nil {
		return err
	}
	loadModelRouteCache(db)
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
		if err := tx.Model(&models.ModelRoute{}).Where("client_model = ?", client).
			Select("COALESCE(MAX(priority), 0)").Scan(&last).Error; err != nil {
			return err
		}
		for _, row := range routes {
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
		loadModelRouteCache(db)
	}
	return err
}

// CreateModelRoute creates a new route and refreshes cache
func CreateModelRoute(db *gorm.DB, route *models.ModelRoute) error {
	route.TargetProvider = NormalizeProvider(route.TargetProvider)
	if err := db.Create(route).Error; err != nil {
		return err
	}
	loadModelRouteCache(db)
	return nil
}

// UpdateModelRoute updates a route and refreshes cache
func UpdateModelRoute(db *gorm.DB, route *models.ModelRoute) error {
	route.TargetProvider = NormalizeProvider(route.TargetProvider)
	if err := db.Transaction(func(tx *gorm.DB) error {
		var current models.ModelRoute
		err := tx.Where("id = ?", route.ID).First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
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
	loadModelRouteCache(db)
	return nil
}

// SetModelRouteReasoning updates only the candidate the caller inspected.
func SetModelRouteReasoning(db *gorm.DB, route models.ModelRoute, effort string) error {
	result := db.Model(&models.ModelRoute{}).
		Where("id = ? AND client_model = ? AND target_provider = ? AND target_model = ?",
			route.ID, route.ClientModel, route.TargetProvider, route.TargetModel).
		Update("reasoning_effort", effort)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	loadModelRouteCache(db)
	return nil
}

// DeleteModelRoute deletes a route and refreshes cache
func DeleteModelRoute(db *gorm.DB, id uint) error {
	if err := db.Delete(&models.ModelRoute{}, id).Error; err != nil {
		return err
	}
	loadModelRouteCache(db)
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
		if err := tx.Where("client_model = ?", clientModel).Order("priority asc, id asc").Find(&rows).Error; err != nil {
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
	loadModelRouteCache(db)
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
	loadModelRouteCache(db)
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
		loadModelRouteCache(db)
	}
	return stale, nil
}

// ResetModelRoutes clears all routes and re-seeds from YAML
func ResetModelRoutes(db *gorm.DB) error {
	if err := db.Where("1 = 1").Delete(&models.ModelRoute{}).Error; err != nil {
		return err
	}
	ensureModelRoutes(db)
	return nil
}
