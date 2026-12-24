package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"gorm.io/gorm"
)

func TestRoutingGoldenSynthetic(t *testing.T) {
	mk := func(id string, names ...string) inputProvider {
		v := inputProvider{ID: id, Available: true, Embedding: true, Rerank: true, State: provider.CatalogFresh}
		for _, n := range names {
			v.Models = append(v.Models, inputModel{ID: n})
		}
		return v
	}
	a := mk("nvidia", "shared", "x", "nvidia/full", "nvidia/nv-embed-v1", "embed-a", "rerank-x", "stale", "policy", "pinned", "mapped")
	a.Aliases = map[string]string{"mapped": "upstream-mapped"}
	b := mk("openrouter", "shared", "nvidia/nemotron-x", "deepseek-ai/DeepSeek-R1:free", "google/X", "policy", "openai/embed-a", "openai/rerank-x")
	c := mk("third", "shared", "DEEPSEEK-R1", "other")
	c.Embedding, c.Rerank = false, false
	d := mk("disabled", "deepseek-r1")
	d.Available = false
	checkGolden(t, "synthetic", routingInputs{Providers: []inputProvider{a, b, c, d},
		Policies: map[string]string{"policy": "rotate", "pinned": "pinned", "dead-pin": "pinned", "alias": "fastest", "stale": "usage"},
		Bindings: []inputBinding{
			{1, "alias", "third", "unlisted", "low", 1}, {2, "alias", "nvidia", "x", "high", 0},
			{3, "pinned", "third", "other", "", 0}, {4, "pinned", "nvidia", "x", "", 1},
			{5, "dead-pin", "gone", "x", "", 0}, {6, "stale", "gone", "stale", "", 0}, {7, "orphan", "gone", "orphan", "", 0},
			{8, "nvidia/override", "third", "other", "", 0}, {9, "off", "disabled", "x", "", 0},
		}})
}

func TestRoutingGoldenLocal(t *testing.T) {
	data, err := os.ReadFile("../routing/testdata/local/pn51.json")
	if os.IsNotExist(err) {
		t.Skip("no local pn51 export")
	}
	if err != nil {
		t.Fatal(err)
	}
	var in routingInputs
	if err = json.Unmarshal(data, &in); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "local/pn51", in)
}

// Store a dictionary of ordered results and an index per matrix cell.
// Replay execution so rotate advances as it did when recording the legacy plans.
// Rows follow the loop order below. Columns follow sorted model names.
type goldenSnapshot struct {
	Names   []string
	Results []string
	Rows    [][]int
}

func outcome(p *routing.Plan, ge *ir.GatewayError) string {
	if ge != nil {
		return fmt.Sprintf("%d/%s", ge.HTTPStatus, ge.Code)
	}
	out := fmt.Sprintf("%s/%t", p.Strategy, p.Forced)
	for _, c := range p.Candidates {
		out += fmt.Sprintf(" %q/%q/%q/%q", c.Provider.ID, c.UpstreamModel, c.Source, c.ReasoningEffort)
	}
	return out
}
func checkGolden(t *testing.T, path string, in routingInputs) {
	if len(in.Providers) < 2 {
		t.Fatal("expected multiple providers")
	}
	g, err := gorm.Open(sqlite.Open(t.TempDir() + "/golden.db"))
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := g.DB()
	defer sql.Close()
	if err = g.AutoMigrate(&models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{}); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{"unknown-golden-model": true}
	for _, b := range in.Bindings {
		names[b.Name] = true
		if err = g.Create(&models.ModelRoute{ID: b.ID, ClientModel: b.Name, TargetProvider: b.Provider, TargetModel: b.Upstream, Priority: b.Priority, ReasoningEffort: b.Effort, IsActive: true}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for name, strategy := range in.Policies {
		names[name] = true
		if err = g.Create(&models.ModelPolicy{ClientModel: name, Strategy: strategy}).Error; err != nil {
			t.Fatal(err)
		}
	}
	var ps []*provider.Provider
	for _, v := range in.Providers {
		p := &provider.Provider{ID: v.ID, Enabled: v.Available, NoKey: true, NoChat: v.NoChat, IncludeNonChat: v.IncludeNonChat, ModelAliases: v.Aliases, ModelCapabilities: map[string][]string{}}
		switch {
		case v.Rerank:
			p.Endpoints.OpenAIChat = "https://fixture.invalid"
		case v.Embedding:
			p.Endpoints.Gemini = "https://fixture.invalid"
		default:
			p.Endpoints.Anthropic = "https://fixture.invalid"
		}
		for _, m := range v.Models {
			p.StaticModels = append(p.StaticModels, m.ID)
			names[m.ID] = true
			names[p.ID+"/"+m.ID] = true
			for _, op := range m.Operations {
				p.ModelCapabilities[m.ID] = append(p.ModelCapabilities[m.ID], string(op))
			}
		}
		ps = append(ps, p)
	}
	// No real endpoints or keys are needed to replay catalog eligibility.
	reg := provider.NewRegistryWithProviders(&http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		fmt.Fprint(w, `{"data":[],"models":[]}`)
		return w.Result(), nil
	})}, ps...)
	for i, p := range ps {
		if in.Providers[i].State != provider.CatalogCold && p.Available() {
			if _, err = reg.Catalog().Refresh(t.Context(), p); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := New(reg, g, nil)
	count := 0
	file := "../routing/testdata/" + path + ".golden.json"
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var snap goldenSnapshot
	if err = json.Unmarshal(data, &snap); err != nil {
		t.Fatal(err)
	}
	for name := range names {
		if !slices.Contains(snap.Names, name) {
			t.Fatal("golden input names changed: ", name)
		}
	}
	// The rows were recorded when every spelling of a model was routed on its own. Models that
	// several backends serve are now one entry: see TestSharedModel in package routing.
	shared := map[string]bool{}
	for _, name := range snap.Names {
		e, _ := s.Compiler.Latest().Lookup(name)
		_, bare, _ := strings.Cut(name, "/")
		inner, _ := s.Compiler.Latest().Lookup(bare)
		shared[name] = e.Shared() || inner.Shared()
	}
	t.Logf("%d of %d names stand for a shared model", len(slices.DeleteFunc(slices.Clone(snap.Names), func(n string) bool { return !shared[n] })), len(snap.Names))
	changes := map[string]int{}
	first, second := fmt.Sprintf(" %q/", ps[0].ID), fmt.Sprintf(" %q/", ps[1].ID)
	rowID := 0
	for _, allowed := range [][]string{nil, {ps[0].ID, ps[1].ID}, {ps[1].ID}} {
		caller := &clientkey.Caller{AllowedProviders: allowed}
		base := rowID
		for _, cool := range []int{0, 1, len(ps)} {
			start := rowID
			cd := router.NewCooldown()
			for _, p := range ps[:cool] {
				cd.MarkFailure(p.ID, 403, "fixture")
			}
			deps := s.orderDependencies()
			deps.Cooldown = cd
			planner := routing.Planner{Compiler: s.Compiler, Dependencies: deps}
			for _, proto := range []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic, ir.ProtoGemini} {
				for _, kind := range []provider.ModelKind{provider.Chat, provider.Embedding, provider.Rerank} {
					for _, mode := range []routing.LookupMode{routing.Full, routing.Published} {
						for _, header := range []string{"", ps[0].ID} {
							row := snap.Rows[rowID]
							rowID++

							for col, name := range snap.Names {
								if shared[name] {
									continue
								}
								req := routing.Request{Name: name, Kind: kind, Protocol: proto, Mode: mode, ProviderOverride: header, AllowsModel: caller.AllowsModel, AllowsProvider: caller.AllowsProvider, DryRun: false, Input: &ir.Request{Model: name}}
								plan, ge := planner.Plan(t.Context(), req)
								want := snap.Results[row[col]]
								// Derive the two policy-first corrections from the frozen
								// legacy rows, independently of the planner's actual result.
								const forbidden = "403/forbidden_by_key_policy"
								const cooling = "503/all_backends_cooling_down"
								normal := snap.Results[snap.Rows[base+rowID-start-1][col]]
								if cool > 0 && len(allowed) > 0 && want == cooling && normal == forbidden {
									want = forbidden
									changes["denied"]++
								} else if cool == 1 && len(allowed) == 2 && strings.Contains(want, "/false ") && strings.Contains(want, first) && !strings.Contains(want, second) {
									want = cooling
									changes["only_allowed_target_cooling"]++
								}
								if got := outcome(plan, ge); got != want {
									t.Fatalf("name=%q allowed=%v cool=%d proto=%s kind=%s mode=%d header=%s old=%s new=%s", name, allowed, cool, proto, kind, mode, header, want, got)
								}
								count++
							}
						}
					}
				}
			}
		}
	}
	if rowID != len(snap.Rows) {
		t.Fatal("unused golden rows")
	}
	t.Logf("policy-first corrections: %v", changes)
	t.Logf("%d names x %d combinations = %d comparisons", len(names), count/len(names), count)
}
