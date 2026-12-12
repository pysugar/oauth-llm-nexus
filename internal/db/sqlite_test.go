package db

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"gorm.io/gorm"
)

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
	if err := legacy.Create(&models.ModelPolicy{ClientModel: client, Strategy: models.StrategyPinned}).Error; err != nil {
		t.Fatal(err)
	}

	for _, stmt := range []string{"ALTER TABLE model_routes DROP COLUMN role", "ALTER TABLE model_policies DROP COLUMN discovery"} {
		if err := legacy.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	database, err := InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	if database.Migrator().HasIndex(&models.ModelRoute{}, "idx_model_provider") {
		t.Fatal("legacy provider-only unique index is still present")
	}
	routing := testRouting(t, database, client)
	if routing.Discovery != nil || routing.Strategy != models.StrategyPinned || len(routing.Members) != 2 {
		t.Fatalf("migration changed the existing bindings or strategy: %+v", routing)
	}
	for i, want := range []models.ModelRoute{terra, gemma} {
		got := routing.Members[i]
		if got.Role != "member" || got.ID != want.ID || got.TargetProvider != want.TargetProvider || got.TargetModel != want.TargetModel || got.Priority != want.Priority {
			t.Fatalf("migration changed route %+v to %+v", want, got)
		}
	}

	const luna = "gpt-6-luna"
	row := models.ModelRoute{ClientModel: client, TargetProvider: "openai", TargetModel: luna, Priority: -1, IsActive: true, ReasoningEffort: "none"}
	if err := database.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	lunaID := row.ID
	duplicate := models.ModelRoute{ClientModel: client, TargetProvider: "openai", TargetModel: luna, IsActive: true}
	if err := database.Create(&duplicate).Error; err == nil {
		t.Fatal("duplicate provider/model candidate was accepted")
	}
	database, err = InitDB(path)
	if err != nil {
		t.Fatalf("reopening a migrated database with multiple provider candidates failed: %v", err)
	}
	routing = testRouting(t, database, client)
	if routing.Strategy != models.StrategyPinned || len(routing.Members) != 3 ||
		routing.Members[0].ID != lunaID || routing.Members[1].ID != terra.ID || routing.Members[2].ID != gemma.ID {
		t.Fatalf("candidate identities or policy changed after reopening: %+v", routing)
	}
	lunaRoute := routing.Members[0]
	if lunaRoute.ReasoningEffort != "none" || routing.Members[1].ReasoningEffort != "" {
		t.Fatalf("candidate reasoning did not survive reopening or leaked to Terra: %+v", routing)
	}
}

func testRouting(t *testing.T, database *gorm.DB, name string) ModelRouting {
	t.Helper()
	cfg, err := LoadRoutingConfig(database)
	if err != nil {
		t.Fatal(err)
	}
	return cfg[name]
}
