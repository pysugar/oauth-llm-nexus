package routing

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

func TestCompileOrigins(t *testing.T) {
	p := &provider.Provider{ID: "a", StaticModels: []string{"x", "stale", "pinned", "policy", "alias"}, ModelAliases: map[string]string{"x": "mapped"}}
	views, _ := provider.NewRegistryWithProviders(nil, p).RoutingViews()
	stale := []models.ModelRoute{{ID: 1, TargetProvider: "gone"}}
	table := compile(views, map[string]db.ModelRouting{
		"stale": {Members: stale}, "pinned": {Members: stale, Strategy: models.StrategyPinned},
		"policy": {Strategy: models.StrategyRotate}, "alias": {Members: []models.ModelRoute{{TargetProvider: "a", TargetModel: "manual"}}},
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
	if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "manual", TargetProvider: "gone", TargetModel: "x", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if !c.Current(c.Load()) || c.Load().names["manual"] == nil || before.names["manual"] != nil {
		t.Fatal("route write returned with stale table")
	}
	other := NewCompiler(provider.NewRegistryWithProviders(nil), routeDB(t))
	if err := routingtest.Policy(database.WithContext(t.Context()), "manual", models.StrategyPinned); err != nil {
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

func TestDiscoveryModesAndExclusions(t *testing.T) {
	auto, manual := Auto, Manual
	a, b, c := backend("a", "x", "empty", "manual", "mix", "a/x"), backend("b", "vendor/X", "empty", "mix"), backend("c", "mix")
	configs := map[string]db.ModelRouting{
		"mix":    {Discovery: &auto, Members: []models.ModelRoute{{TargetProvider: "b", TargetModel: "mix"}, {TargetProvider: "a", TargetModel: "custom"}}},
		"x":      {Excludes: map[string]bool{"a": true}},
		"a/x":    {Discovery: &auto, Excludes: map[string]bool{"a": true}},
		"empty":  {Discovery: &manual},
		"manual": {Discovery: &manual, Members: []models.ModelRoute{{TargetProvider: "a", TargetModel: "manual"}}, Excludes: map[string]bool{"a": true}},
	}
	build := func(ps ...*provider.Provider) *Compiler {
		reg := provider.NewRegistryWithProviders(nil, ps...)
		compiler := NewCompiler(reg, nil)
		compiler.publishLocked(configs, 1)
		return compiler
	}
	old, _ := build(a, b).Load().Lookup("mix")
	if len(old.Targets) != 3 || old.Targets[0].Provider != "b" || old.Targets[2].Upstream != "mix" {
		t.Fatal(old)
	}
	planner := Planner{Compiler: build(a, b, c)}
	table := planner.Compiler.Load()
	e, _ := table.Lookup("mix")
	if e.Mode != Auto || !e.Explicit || len(e.Targets) != 4 || e.Targets[3].Provider != "c" {
		t.Fatal(e)
	}
	for _, name := range []string{"empty", "x", "a/x"} {
		if slices.Contains(table.Names(), name) {
			t.Fatal("listed", name)
		}
		for _, kind := range []provider.ModelKind{provider.Chat, provider.Embedding, provider.Rerank} {
			plan, ge := planner.Plan(t.Context(), Request{Name: name, Kind: kind, DryRun: true})
			if ge == nil || ge.HTTPStatus != 404 || ge.Code != "model_not_found" || (name != "empty" && plan.Trace[0].Reason != "excluded") {
				t.Fatalf("%s: %+v %+v", name, plan, ge)
			}
		}
	}
	e, _ = table.Lookup("manual")
	if e.Mode != Manual || len(e.Targets) != 1 || !e.Excludes["a"] {
		t.Fatal(e)
	}
	delete(e.Excludes, "a")
	if !table.names["manual"].Excludes["a"] {
		t.Fatal("mutable entry")
	}
	configs["manual"] = db.ModelRouting{Discovery: &auto, Excludes: configs["manual"].Excludes}
	if e, _ := build(a, b).Load().Lookup("manual"); len(e.Targets) != 0 {
		t.Fatal(e)
	}
	for _, mode := range []*string{&auto, &manual} {
		cfg := configs["mix"]
		cfg.Discovery = mode
		cfg.Strategy = models.StrategyPinned
		configs["mix"] = cfg
		p := Planner{Compiler: build(a, b, c)}
		plan, ge := p.Plan(t.Context(), Request{Name: "mix", DryRun: true})
		if ge != nil || !plan.Forced || len(plan.Candidates) != 1 || plan.Candidates[0].Provider.ID != "b" {
			t.Fatal(plan, ge)
		}
	}
}

// A model listed by several backends is one entry under all its names.
func TestSharedModel(t *testing.T) {
	auto, manual := Auto, Manual
	a, b := backend("a", "z-ai/glm-5.3-flash", "glm-5.1"), backend("b", "GLM-5.3-Flash", "GLM-5.3-Flash:free", "glm-5.1:free", "z-ai/GLM-5.1")
	c := backend("c")
	for _, p := range []*provider.Provider{a, b, c} {
		p.StaticModels = append(p.StaticModels, map[string]string{"a": "qwen/qwen3-embedding-8b", "b": "Qwen3-Embedding-8B", "c": "qwen3-embedding-8b"}[p.ID])
		p.Endpoints.OpenAIChat = "https://example.invalid"
	}
	configs := map[string]db.ModelRouting{}
	planner := func() Planner {
		compiler := NewCompiler(provider.NewRegistryWithProviders(nil, a, b, c), nil)
		compiler.publishLocked(configs, 1)
		return Planner{Compiler: compiler}
	}
	check := func(kind provider.ModelKind, names []string, want string) {
		t.Helper()
		p := planner()
		for _, name := range names {
			plan, ge := p.Plan(t.Context(), Request{Name: name, Kind: kind, DryRun: true})
			got := ""
			for _, x := range plan.Candidates {
				got += x.Provider.ID + "=" + x.UpstreamModel + " "
			}
			if got != want {
				t.Fatalf("%s: got %q, want %q (%v)", name, got, want, ge)
			}
		}
	}
	flash := []string{"glm-5.3-flash", "z-ai/glm-5.3-flash", "GLM-5.3-Flash", "GLM-5.3-FLASH"}
	check(provider.Chat, flash, "a=z-ai/glm-5.3-flash b=GLM-5.3-Flash ")
	check(provider.Chat, []string{"glm-5.1"}, "a=glm-5.1 b=z-ai/GLM-5.1 ")
	// A backend's free variant stays apart, and naming a backend goes only there.
	check(provider.Chat, []string{"GLM-5.3-Flash:free"}, "b=GLM-5.3-Flash:free ")
	check(provider.Chat, []string{"b/glm-5.3-flash"}, "b=GLM-5.3-Flash ")
	p := planner()
	if plan, ge := p.Plan(t.Context(), Request{Name: "glm-5.3-flash", ProviderOverride: "b"}); ge != nil || plan.Candidates[0].UpstreamModel != "GLM-5.3-Flash" {
		t.Fatal(plan, ge)
	}
	names := p.Compiler.Load().Names()
	if !slices.Contains(names, "glm-5.3-flash") || slices.Contains(names, "GLM-5.3-Flash") || slices.Contains(p.Compiler.Load().AllNames(), "z-ai/glm-5.3-flash") {
		t.Fatal(names)
	}

	// One choice covers every name, and a backend turned off is never used.
	pick := func(id, model string) []models.ModelRoute {
		return []models.ModelRoute{{TargetProvider: id, TargetModel: model}}
	}
	configs["glm-5.3-flash"] = db.ModelRouting{Discovery: &auto, Members: pick("b", "GLM-5.3-Flash")}
	check(provider.Chat, flash, "b=GLM-5.3-Flash a=z-ai/glm-5.3-flash ")
	configs["glm-5.3-flash"] = db.ModelRouting{Discovery: &auto, Members: pick("b", "GLM-5.3-Flash"), Excludes: map[string]bool{"a": true}}
	check(provider.Chat, flash, "b=GLM-5.3-Flash ")
	// So does one saved before the names were joined.
	delete(configs, "glm-5.3-flash")
	configs["z-ai/glm-5.3-flash"] = db.ModelRouting{Members: pick("b", "GLM-5.3-Flash")}
	check(provider.Chat, flash, "b=GLM-5.3-Flash ")
	if doc := planner().Compiler.Load().Doc("glm-5.3-flash"); doc != "z-ai/glm-5.3-flash" {
		t.Fatal(doc)
	}

	// An embedding model keeps to one backend until someone chooses another.
	embed := []string{"qwen3-embedding-8b", "Qwen3-Embedding-8B", "qwen/qwen3-embedding-8b"}
	check(provider.Embedding, embed, "c=qwen3-embedding-8b ")
	check(provider.Chat, embed, "")
	configs["qwen3-embedding-8b"] = db.ModelRouting{Discovery: &manual, Members: pick("a", "qwen/qwen3-embedding-8b")}
	check(provider.Embedding, embed, "a=qwen/qwen3-embedding-8b ")

	// A key allowed one of the names may use the model.
	table := planner().Compiler.Load()
	only := func(name string) bool { return name == "GLM-5.3-Flash" }
	if !table.Allows(only, "glm-5.3-flash") || table.Allows(only, "glm-5.1") {
		t.Fatal("allowlist")
	}
}
