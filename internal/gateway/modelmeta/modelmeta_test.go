package modelmeta

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

func TestLookupFetchCacheAndOverrides(t *testing.T) {
	fixture, _ := os.ReadFile("testdata/api.json")
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()
	cache := filepath.Join(t.TempDir(), "models.dev.json")

	r := New(Options{CachePath: cache, URL: srv.URL})
	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	m, ok := r.Lookup("openai", "openai", "gpt-5")
	if !ok || m.Input != 1.25 || m.Context != 400000 || m.Vision == nil || !*m.Vision {
		t.Fatalf("unexpected exact lookup %+v %v", m, ok)
	}
	if exact, ok := r.ExactModel("openai", "openai", "gpt-5"); !ok || !slices.Contains(exact.Inputs, "image") || !exact.Reasoning {
		t.Fatalf("missing first-party catalog facts: %+v", exact)
	}
	if _, ok := r.ExactModel("nvidia", "nvidia", "deepseek-ai/deepseek-reasoner"); ok {
		t.Fatal("cross-provider pricing fallbacks must not declare another backend's capabilities")
	}
	// A relay without its own entry falls back to the canonical first-party listing.
	if m, ok := r.Lookup("nvidia", "nvidia", "deepseek-ai/deepseek-reasoner"); !ok || m.Input != 0.28 {
		t.Fatalf("expected canonical deepseek price, got %+v %v", m, ok)
	}
	if m, _ := r.Lookup("openrouter", "openrouter", "openai/gpt-5"); m.Input != 1.3 {
		t.Fatalf("provider listing must win over canonical, got %+v", m)
	}
	if m, ok := r.Lookup("ollama", "ollama", "qwen3"); !ok || !m.HasPrice || m.Input != 0 {
		t.Fatalf("ollama is free, got %+v", m)
	}

	// Cost: 1000 uncached in, 500 cached, 100 out at gpt-5 prices.
	cost := m0(r).Cost(ir.Usage{InputTokens: 1500, CacheReadTokens: 500, OutputTokens: 100})
	want := (1000*1.25 + 500*0.125 + 100*10) / 1e6
	if math.Abs(cost-want) > 1e-12 {
		t.Fatalf("cost %v want %v", cost, want)
	}

	// Cache file is reused without network; overrides win.
	r2 := New(Options{CachePath: cache, Disabled: true, Overrides: func(p, model string) (Meta, bool) {
		if model == "gpt-5" {
			return Meta{Input: 9, HasPrice: true, Source: "override"}, true
		}
		return Meta{}, false
	}})
	if m, _ := r2.Lookup("openai", "openai", "gpt-5"); m.Input != 9 {
		t.Fatalf("override must win, got %+v", m)
	}
	if m, ok := r2.Lookup("deepseek", "deepseek", "deepseek-reasoner"); !ok || m.Output != 0.42 {
		t.Fatalf("expected cached entry without network, got %+v", m)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected one fetch, got %d", hits.Load())
	}
	if err := r2.Refresh(context.Background()); err == nil {
		t.Fatal("disabled registry must not fetch")
	}
}

func m0(r *Registry) Meta {
	m, _ := r.Lookup("openai", "openai", "gpt-5")
	return m
}

func TestEmbeddingPriceMergeAndCache(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if fail.Load() {
			if req.URL.Path == "/v1" {
				w.WriteHeader(503)
			} else {
				w.Write([]byte(`{}`))
			}
			return
		}
		if req.URL.Path == "/v1" {
			w.Write([]byte(`{"openai":{"models":{"v1":{"cost":{"input":0.02}},"v2":{"limit":{"context":8192}},"free":{"cost":{"input":0}}}}}`))
			return
		}
		w.Write([]byte(`{"openai":{"models":{
 "v1":{"type":"embedding","cost":{"text":{"input":{"price":3}}}},
 "v2":{"type":"embedding","cost":{"text":{"input":{"price":0.1,"unit":"token"}}}},
 "only":{"type":"embedding","cost":{"text":{"input":{"price":0.2}}}},
 "free":{"type":"embedding","cost":{"text":{"input":{"price":4}}}},
 "chars":{"type":"embedding","cost":{"text":{"input":{"price":1,"unit":"character"}}}}
 }}}`))
	}))
	defer srv.Close()
	opts := Options{URL: srv.URL + "/v1", EmbeddingURL: srv.URL + "/v2", CachePath: filepath.Join(t.TempDir(), "prices")}
	r := New(opts)
	if err := r.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	check := func(r *Registry) {
		for name, want := range map[string]float64{"v1": 0.02, "v2": 0.1, "only": 0.2, "free": 0} {
			m, ok := r.Lookup("openai", "openai", name)
			if !ok || !m.HasPrice || m.Input != want || name == "v2" && m.Context != 8192 {
				t.Fatalf("%s: %+v", name, m)
			}
		}
		if m, _ := r.Lookup("openai", "openai", "chars"); m.HasPrice {
			t.Fatal("character price billed as tokens")
		}
	}
	check(r)
	fail.Store(true)
	if err := r.Refresh(context.Background()); err == nil {
		t.Fatal("expected refresh failure")
	}
	check(r)
	check(New(opts))
}
