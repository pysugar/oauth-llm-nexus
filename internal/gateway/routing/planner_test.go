package routing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func backend(id string, names ...string) *provider.Provider {
	return &provider.Provider{ID: id, StaticModels: names, Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "https://example.invalid"}}
}

func TestPlannerTiersAndErrors(t *testing.T) {
	a, b := backend("a", "x"), backend("b", "openai/X")
	a.Enabled = false
	p := Planner{Compiler: NewCompiler(provider.NewRegistryWithProviders(nil, a, b))}
	for _, tc := range []struct {
		r    Request
		code string
	}{
		{Request{Name: "x"}, ""},
		{Request{Name: "x", Mode: Published}, "model_catalog_unavailable"},
		{Request{Name: "x", AllowsProvider: func(string) bool { return false }}, "forbidden_by_key_policy"},
		{Request{Name: "x", ProviderOverride: "bad"}, "unknown_provider"},
		{Request{Name: "x", ProviderOverride: "a"}, "provider_unavailable"},
		{Request{Name: "openai/X", TextChat: func(Candidate) string { return "pattern" }}, "chat_catalog_hidden"},
		{Request{Name: "openai/X", TextChat: func(Candidate) string { return "capability" }}, "text_chat_not_supported"},
		{Request{Name: "openai/X", Input: &ir.Request{WebSearch: &ir.WebSearchConfig{Engine: "native"}}}, "web_search_not_supported"},
		{Request{AllowsModel: func(string) bool { return false }}, "forbidden_by_key_policy"},
		{Request{}, "missing_model"},
	} {
		tc.r.DryRun = true
		plan, ge := p.Plan(t.Context(), tc.r)
		if tc.code == "" {
			if ge != nil || len(plan.Candidates) != 1 || plan.Candidates[0].UpstreamModel != "openai/X" {
				t.Fatal(plan, ge)
			}
		} else if ge == nil || ge.Code != tc.code || len(plan.Trace) == 0 {
			t.Fatalf("%+v: %v, want %s", tc.r, ge, tc.code)
		}
	}
}

func TestPlannerPrefixWait(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"a/x"}]}`))
	}))
	defer srv.Close()
	a, b := backend("a"), backend("b")
	b.Endpoints.OpenAIChat = srv.URL
	a.NoChat = true
	a.StaticModels = []string{"embed-a"}
	p := Planner{Compiler: NewCompiler(provider.NewRegistryWithProviders(srv.Client(), a, b))}
	r := Request{Name: "a/x", DryRun: true}
	plan, ge := p.Plan(t.Context(), r)
	if ge == nil || ge.HTTPStatus != 503 || !plan.NeedsWait {
		t.Fatal(plan, ge)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ge = p.Plan(ctx, r); ge == nil || ge.HTTPStatus != 499 {
		t.Fatal(ge)
	}
	r.Wait = time.Second
	plan, ge = p.Plan(t.Context(), r)
	if ge != nil || plan.Forced || plan.Candidates[0].Provider != b {
		t.Fatal(plan, ge)
	}
}

func BenchmarkPlan(b *testing.B) {
	p := Planner{Compiler: benchmarkCompiler(b)}
	names := []string{"model-12-431", "alias53", "MODEL-0-20", "unknown"}
	samples := make([]time.Duration, 65536)
	n := 0
	ctx := b.Context()
	for b.Loop() {
		start := time.Now()
		_, ge := p.Plan(ctx, Request{Name: names[n%4], DryRun: true})
		samples[n%len(samples)] = time.Since(start)
		if n%4 != 3 && ge != nil {
			b.Fatal(ge)
		}
		n++
	}
	samples = samples[:min(n, len(samples))]
	slices.Sort(samples)
	b.ReportMetric(float64(samples[len(samples)*99/100].Nanoseconds()), "ns/p99")
}
