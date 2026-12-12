package routing

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

func TestCompileOrigins(t *testing.T) {
	p := &provider.Provider{ID: "a", StaticModels: []string{"x", "stale", "pinned", "policy", "alias"}, ModelAliases: map[string]string{"x": "mapped"}}
	views, _ := provider.NewRegistryWithProviders(nil, p).RoutingViews()
	stale := []models.ModelRoute{{ID: 1, TargetProvider: "gone"}}
	table := compile(views, map[string]db.ModelRouting{
		"stale": {Candidates: stale}, "pinned": {Candidates: stale, Strategy: models.StrategyPinned},
		"policy": {Strategy: models.StrategyRotate}, "alias": {Candidates: []models.ModelRoute{{TargetProvider: "a", TargetModel: "manual"}}},
	}, InputStamp{})
	for name, want := range map[string]Origin{"x": Discovered, "stale": StaleFallback, "policy": PolicyOnly, "pinned": Alias, "alias": Alias} {
		e, ok := table.Lookup(name)
		if !ok || e.Origin != want || len(e.Targets) != 1 {
			t.Fatalf("%s: %+v", name, e)
		}
		e.Targets[0].Upstream = "changed"
	}
	if table.names["x"].Targets[0].Upstream != "mapped" || table.names["alias"].Targets[0].Upstream != "manual" || table.names["pinned"].Targets[0].Provider != "gone" {
		t.Fatal(table.Names())
	}
}

func TestCompilerPublication(t *testing.T) {
	p := &provider.Provider{ID: "a", StaticModels: []string{"embed-text"}}
	reg := provider.NewRegistryWithProviders(nil, p)
	c := NewCompiler(reg, nil)
	c.Start(t.Context())
	before := c.Load()
	yes := true
	if _, err := reg.Catalog().ApplyProviderPatch(p, provider.RuntimePatchOptions{IncludeNonChat: &yes}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !c.Current(c.Load()) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if c.Current(before) || !c.Current(c.Load()) || c.Load().Version <= before.Version || before.names["embed-text"] != nil || c.Load().names["embed-text"] == nil {
		t.Fatal(before.Names(), c.Load().Names())
	}
}

func TestRouteWriteRebuildsSynchronously(t *testing.T) {
	database := routeDB(t)
	c := NewCompiler(provider.NewRegistryWithProviders(nil), database)
	c.Start(t.Context())
	before := c.Load()
	if err := db.CreateModelRoute(database, &models.ModelRoute{ClientModel: "manual", TargetProvider: "gone", TargetModel: "x", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if !c.Current(c.Load()) || c.Load().names["manual"] == nil || before.names["manual"] != nil {
		t.Fatal("route write returned with stale table")
	}
	other := NewCompiler(provider.NewRegistryWithProviders(nil), routeDB(t))
	if err := db.SetModelPolicy(database.WithContext(t.Context()), "manual", models.StrategyPinned); err != nil {
		t.Fatal(err)
	}
	if other.Load().names["manual"] != nil || c.Load().names["manual"].Strategy != models.StrategyPinned {
		t.Fatal("database routing isolation failed")
	}
}

func benchmarkCompiler(b *testing.B) *Compiler {
	var ps []*provider.Provider
	for i := range 15 {
		p := &provider.Provider{ID: fmt.Sprint("p", i), Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "https://example.invalid"}}
		for j := range 500 {
			p.StaticModels = append(p.StaticModels, fmt.Sprintf("model-%d-%d", i, j))
		}
		ps = append(ps, p)
	}
	database := routeDB(b)
	var rows []models.ModelRoute
	for i := range 100 {
		rows = append(rows, models.ModelRoute{ClientModel: fmt.Sprint("alias", i), TargetProvider: "p0", TargetModel: "x", IsActive: true})
	}
	if err := database.Create(&rows).Error; err != nil {
		b.Fatal(err)
	}
	return NewCompiler(provider.NewRegistryWithProviders(nil, ps...), database)
}

func BenchmarkRebuild(b *testing.B) {
	c := benchmarkCompiler(b)
	for b.Loop() {
		c.Rebuild()
	}
}

func routeDB(b testing.TB) *gorm.DB {
	database, err := gorm.Open(sqlite.Open(b.TempDir() + "/bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	sql, _ := database.DB()
	b.Cleanup(func() { sql.Close() })
	if err = database.AutoMigrate(&models.ModelRoute{}, &models.ModelPolicy{}); err != nil {
		b.Fatal(err)
	}
	return database
}
