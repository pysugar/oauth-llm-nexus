package db

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	if err := db.AutoMigrate(&models.ModelRoute{}, &models.ModelPolicy{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestResolveModelWithProvider_DeterministicOrder(t *testing.T) {
	db := newTestDB(t)

	SetProviderRegistry(provider.NewRegistryWithProviders(nil, &provider.Provider{ID: "gemini"}, &provider.Provider{ID: "openai"}))
	t.Cleanup(func() { SetProviderRegistry(nil) })

	// First active row (id ASC) should win for duplicated client_model.
	if err := db.Create(&models.ModelRoute{
		ClientModel:    "gpt-4",
		TargetProvider: "gemini",
		TargetModel:    "gemini-3-flash",
		IsActive:       true,
	}).Error; err != nil {
		t.Fatalf("create route 1: %v", err)
	}
	if err := db.Create(&models.ModelRoute{
		ClientModel:    "gpt-4",
		TargetProvider: "openai",
		TargetModel:    "gpt-5.2",
		IsActive:       true,
	}).Error; err != nil {
		t.Fatalf("create route 2: %v", err)
	}

	loadModelRouteCache(db)

	target, provider := ResolveModelWithProvider("gpt-4")
	if provider != "gemini" || target != "gemini-3-flash" {
		t.Fatalf("expected first-row gemini mapping, got provider=%s target=%s", provider, target)
	}
}

func TestResolveModelWithProviderForProtocol_RejectsUnregisteredProvider(t *testing.T) {
	db := newTestDB(t)
	if err := db.Create(&models.ModelRoute{
		ClientModel:    "gemini-3-flash-preview",
		TargetProvider: "vertex",
		TargetModel:    "gemini-3-flash-preview",
		IsActive:       true,
	}).Error; err != nil {
		t.Fatalf("create route: %v", err)
	}

	loadModelRouteCache(db)

	if _, _, err := ResolveModelWithProviderForProtocol("gemini-3-flash-preview", string(ProtocolOpenAI)); err == nil {
		t.Fatal("expected openai protocol to reject vertex provider")
	}
}

func TestMultiBackendPriorityAndPolicySwitch(t *testing.T) {
	db := newTestDB(t)

	_ = db.Create(&models.ModelRoute{
		ClientModel:    "deepseek-r1",
		TargetProvider: "deepseek",
		TargetModel:    "deepseek-reasoner",
		Priority:       10,
		IsActive:       true,
	}).Error
	_ = db.Create(&models.ModelRoute{
		ClientModel:    "deepseek-r1",
		TargetProvider: "nvidia",
		TargetModel:    "deepseek-ai/deepseek-r1",
		Priority:       1,
		IsActive:       true,
	}).Error
	loadModelRouteCache(db)

	cands := GetModelCandidates("deepseek-r1")
	if len(cands) != 2 || cands[0].TargetProvider != "nvidia" || cands[1].TargetProvider != "deepseek" {
		t.Fatalf("expected nvidia (priority 1) before deepseek (priority 10), got %+v", cands)
	}

	if err := SelectModelProvider(db, "deepseek-r1", "deepseek", "", ""); err != nil {
		t.Fatalf("SelectModelProvider failed: %v", err)
	}
	cands = GetModelCandidates("deepseek-r1")
	if cands[0].TargetProvider != "deepseek" || cands[0].Priority != 0 || cands[1].TargetProvider != "nvidia" {
		t.Fatalf("expected deepseek promoted to priority 0, got %+v", cands)
	}

	if err := SelectModelProvider(db, "deepseek-r1", "amd", "amd/deepseek-r1", ""); err != nil {
		t.Fatalf("SelectModelProvider insert failed: %v", err)
	}
	cands = GetModelCandidates("deepseek-r1")
	if len(cands) != 3 || cands[0].TargetProvider != "amd" || cands[0].TargetModel != "amd/deepseek-r1" {
		t.Fatalf("expected amd inserted at priority 0, got %+v", cands)
	}

	if err := SetModelPolicy(db, "deepseek-r1", models.StrategyPinned); err != nil {
		t.Fatalf("SetModelPolicy failed: %v", err)
	}
	if got := GetModelPolicy("deepseek-r1"); got != models.StrategyPinned {
		t.Fatalf("expected pinned strategy, got %q", got)
	}
}

func TestMigrateSameProviderModelRoutes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nexus.db")
	legacy, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.AutoMigrate(&models.ModelRoute{}, &models.ModelPolicy{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"DROP INDEX idx_model_route_target",
		"CREATE UNIQUE INDEX idx_model_provider ON model_routes (client_model, target_provider)",
		"ALTER TABLE model_routes DROP COLUMN reasoning_effort",
	} {
		if err := legacy.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	const client = "translation"
	terra := models.ModelRoute{ClientModel: client, TargetProvider: "openai", TargetModel: "gpt-6.1-terra", IsActive: true}
	gemma := models.ModelRoute{ClientModel: client, TargetProvider: "ollama", TargetModel: "gemma4:e2b", Priority: 7, IsActive: true}
	for _, row := range []*models.ModelRoute{&terra, &gemma} {
		if err := legacy.Omit("ReasoningEffort").Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := saveModelPolicy(legacy, client, models.StrategyPinned); err != nil {
		t.Fatal(err)
	}

	database, err := InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	if database.Migrator().HasIndex(&models.ModelRoute{}, "idx_model_provider") {
		t.Fatal("legacy provider-only unique index is still present")
	}
	routing := GetModelRouting(client)
	if routing.Strategy != models.StrategyPinned || len(routing.Candidates) != 2 {
		t.Fatalf("migration changed the existing bindings or strategy: %+v", routing)
	}
	for i, want := range []models.ModelRoute{terra, gemma} {
		got := routing.Candidates[i]
		if got.ID != want.ID || got.TargetProvider != want.TargetProvider || got.TargetModel != want.TargetModel || got.Priority != want.Priority {
			t.Fatalf("migration changed route %+v to %+v", want, got)
		}
	}

	const luna = "gpt-6-luna"
	if err := SelectModelProvider(database, client, "openai", luna, ""); err != nil {
		t.Fatal(err)
	}
	lunaID := GetModelCandidates(client)[0].ID
	for _, target := range []string{terra.TargetModel, "", luna, luna} {
		if err := SelectModelProvider(database, client, "openai", target, ""); err != nil {
			t.Fatal(err)
		}
		routes := GetModelCandidates(client)
		want := target
		if want == "" {
			want = terra.TargetModel
		}
		if len(routes) != 3 || routes[0].TargetModel != want || GetModelRoute(client, "openai") != want || routes[2].ID != gemma.ID {
			t.Fatalf("promotion lost a candidate or chose the wrong target: %+v", routes)
		}
	}
	duplicate := models.ModelRoute{ClientModel: client, TargetProvider: "openai", TargetModel: luna, IsActive: true}
	if err := CreateModelRoute(database, &duplicate); err == nil {
		t.Fatal("duplicate provider/model candidate was accepted")
	}
	if err := SetModelRouteReasoning(database, GetModelCandidates(client)[0], "none"); err != nil {
		t.Fatal(err)
	}
	database, err = InitDB(path)
	if err != nil {
		t.Fatalf("reopening a migrated database with multiple provider candidates failed: %v", err)
	}
	routing = GetModelRouting(client)
	if routing.Strategy != models.StrategyPinned || len(routing.Candidates) != 3 ||
		routing.Candidates[0].ID != lunaID || routing.Candidates[1].ID != terra.ID || routing.Candidates[2].ID != gemma.ID {
		t.Fatalf("candidate identities or policy changed after reopening: %+v", routing)
	}
	lunaRoute := routing.Candidates[0]
	if lunaRoute.ReasoningEffort != "none" || routing.Candidates[1].ReasoningEffort != "" {
		t.Fatalf("candidate reasoning did not survive reopening or leaked to Terra: %+v", routing)
	}
	edit := lunaRoute
	edit.ReasoningEffort, edit.Priority = "", 2
	if err := UpdateModelRoute(database, &edit); err != nil || edit.ReasoningEffort != "none" {
		t.Fatalf("a route priority edit discarded the reasoning setting: %+v, %v", edit, err)
	}
	edit.TargetModel = "gpt-6.2-sol"
	if err := UpdateModelRoute(database, &edit); err != nil || edit.ReasoningEffort != "" {
		t.Fatalf("rebinding inherited an unrelated candidate's reasoning setting: %+v, %v", edit, err)
	}
	if err := SetModelRouteReasoning(database, lunaRoute, "low"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("editing the former Luna candidate after rebinding returned %v", err)
	}
}
