package router

import (
	"context"
	"fmt"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestDiscoveryColdExactTakesPrecedenceOverCanonical(t *testing.T) {
	newRouterTestDB(t)
	var deniedCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/canonical/models":
			fmt.Fprint(w, `{"data":[{"id":"nvidia/shared"}]}`)
		case "/exact/models":
			fmt.Fprint(w, `{"data":[{"id":"shared"}]}`)
		case "/denied/models":
			deniedCalls.Add(1)
			fmt.Fprint(w, `{"data":[{"id":"shared"}]}`)
		}
	}))
	defer upstream.Close()
	backend := func(id string) *provider.Provider {
		return &provider.Provider{ID: id, Enabled: true, NoKey: true,
			Endpoints: provider.Endpoints{OpenAIChat: upstream.URL + "/" + id}, Native: []ir.Protocol{ir.ProtoOpenAIChat}}
	}
	canonical, exact, denied := backend("canonical"), backend("exact"), backend("denied")
	reg := provider.NewRegistryWithProviders(upstream.Client(), canonical, exact, denied)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := reg.Catalog().Refresh(ctx, canonical); err != nil {
		t.Fatal(err)
	}
	r := routing.Planner{Compiler: routing.NewCompiler(reg)}
	plan, ge := r.Plan(ctx, routing.Request{Name: "shared", Wait: time.Second, AllowsProvider: func(id string) bool { return id != "denied" }})
	if ge != nil || len(plan.Candidates) != 1 || plan.Candidates[0].Provider.ID != "exact" {
		t.Fatalf("expected the cold provider's exact match, got %+v %v", plan, ge)
	}
	if deniedCalls.Load() != 0 {
		t.Fatal("discovery fetched a catalog outside the caller's allowlist")
	}
}

func TestProviderPrefixWaitsForColdVendorNamespace(t *testing.T) {
	newRouterTestDB(t)
	const model = "nvidia/nemotron-x"
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	openRouterResponse, releaseOpenRouter := context.WithCancel(ctx)
	defer releaseOpenRouter()
	var openRouterCalls, deniedCalls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		switch req.URL.Host {
		case "mock.nvidia":
			fmt.Fprint(rec, `{"data":[{"id":"native-model"}]}`)
		case "mock.openrouter":
			openRouterCalls.Add(1)
			select {
			case <-openRouterResponse.Done():
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
			fmt.Fprint(rec, `{"data":[{"id":"nvidia/nemotron-x"}]}`)
		case "mock.denied":
			deniedCalls.Add(1)
			fmt.Fprint(rec, `{"data":[{"id":"nvidia/nemotron-x"}]}`)
		default:
			http.NotFound(rec, req)
		}
		return rec.Result(), nil
	})}
	backend := func(id string) *provider.Provider {
		return &provider.Provider{ID: id, Enabled: true, NoKey: true,
			Endpoints: provider.Endpoints{OpenAIChat: "http://mock." + id + "/v1"}, Native: []ir.Protocol{ir.ProtoOpenAIChat}}
	}
	nvidia := backend("nvidia")
	reg := provider.NewRegistryWithProviders(client, nvidia, backend("openrouter"), backend("denied"))
	if _, err := reg.Catalog().Refresh(ctx, nvidia); err != nil {
		t.Fatal(err)
	}
	r := (&routing.Planner{Compiler: routing.NewCompiler(reg)})
	scope := routing.Request{Wait: time.Second, AllowsProvider: func(id string) bool { return id != "denied" }}
	scope.Name = "nvidia/native-model"
	plan, ge := r.Plan(ctx, scope)
	if ge != nil || plan == nil || len(plan.Candidates) != 1 || plan.Candidates[0].Source != "prefix" || openRouterCalls.Load() != 0 {
		t.Fatalf("expected the known prefix without discovery, got %+v %v", plan, ge)
	}

	scope.Wait = 20 * time.Millisecond
	scope.Name = model
	plan, ge = r.Plan(ctx, scope)
	if len(plan.Candidates) != 0 || ge == nil || ge.HTTPStatus != http.StatusServiceUnavailable || ge.Code != "model_catalog_unavailable" {
		t.Fatalf("expected 503 while the allowed catalog is cold, got %+v %v", plan, ge)
	}

	releaseOpenRouter()
	scope.Wait = time.Second
	scope.Name = model
	plan, ge = r.Plan(ctx, scope)
	if ge != nil || plan == nil || len(plan.Candidates) != 1 {
		t.Fatalf("expected the discovered model, got %+v %v", plan, ge)
	}
	got := plan.Candidates[0]
	if got.Provider.ID != "openrouter" || got.Source != "catalog" || got.UpstreamModel != model {
		t.Fatalf("expected the full vendor ID on OpenRouter, got %+v", got)
	}
	if openRouterCalls.Load() != 1 || deniedCalls.Load() != 0 {
		t.Fatalf("unexpected catalog fetches: openrouter=%d denied=%d", openRouterCalls.Load(), deniedCalls.Load())
	}
}

func TestProviderHeaderOnlyWaitsForItsPrefixedCatalog(t *testing.T) {
	newRouterTestDB(t)
	for _, advertised := range []string{"x", "nvidia/x"} {
		t.Run(advertised, func(t *testing.T) {
			var nvidiaCalls, openRouterCalls atomic.Int32
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				rec := httptest.NewRecorder()
				if req.URL.Host == "mock.nvidia" {
					nvidiaCalls.Add(1)
					fmt.Fprintf(rec, `{"data":[{"id":%q}]}`, advertised)
				} else {
					openRouterCalls.Add(1)
					fmt.Fprint(rec, `{"data":[{"id":"nvidia/x"}]}`)
				}
				return rec.Result(), nil
			})}
			nvidia := &provider.Provider{ID: "nvidia", Enabled: true, NoKey: true,
				Endpoints: provider.Endpoints{OpenAIChat: "http://mock.nvidia/v1"}}
			openRouter := &provider.Provider{ID: "openrouter", Enabled: true, NoKey: true,
				Endpoints: provider.Endpoints{OpenAIChat: "http://mock.openrouter/v1"}}
			reg := provider.NewRegistryWithProviders(client, nvidia, openRouter)
			var waits []provider.WaitEvent
			scope := routing.Request{Name: "nvidia/x", ProviderOverride: "nvidia", Wait: time.Second, OnWait: func(event provider.WaitEvent) { waits = append(waits, event) }}
			plan, ge := (&routing.Planner{Compiler: routing.NewCompiler(reg)}).Plan(t.Context(), scope)
			if ge != nil || plan == nil || !plan.Forced || len(plan.Candidates) != 1 {
				t.Fatalf("expected a forced header plan, got %+v %v", plan, ge)
			}
			if got := plan.Candidates[0]; got.Provider != nvidia || got.Source != "header" || got.UpstreamModel != advertised {
				t.Fatalf("expected NVIDIA header routing with model %q, got %+v", advertised, got)
			}
			if nvidiaCalls.Load() != 1 || openRouterCalls.Load() != 0 ||
				reg.Catalog().State(openRouter) != provider.CatalogCold || len(waits) != 1 ||
				waits[0].Reason != "cold" || waits[0].Outcome != "completed" {
				t.Fatalf("expected to wait only for NVIDIA, got nvidia=%d openrouter=%d waits=%+v",
					nvidiaCalls.Load(), openRouterCalls.Load(), waits)
			}
		})
	}
}
