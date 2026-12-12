package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func catalogResponsesProvider(id, url string) *provider.Provider {
	return &provider.Provider{ID: id, Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIResponses: url},
		Native: []ir.Protocol{ir.ProtoOpenAIResp}, Prefer: ir.ProtoOpenAIResp}
}

func callCatalogResponse(srv *Server, ctx context.Context, caller *clientkey.Caller, model string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"`+model+`","input":"hello"}`))
	rec := httptest.NewRecorder()
	srv.HandleOpenAIResponses(rec, withCaller(req, caller))
	return rec
}

func TestResponsesDispatchDoesNotWaitForStaleCatalog(t *testing.T) {
	_, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	refreshStarted, release, dispatched := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	finish := func() { unblock.Do(func() { close(release) }) }
	var lists atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			if lists.Add(1) == 2 {
				close(refreshStarted)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
			fmt.Fprint(w, `{"data":[{"id":"snapshot-known"}]}`)
		case "/responses":
			close(dispatched)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"resp_snapshot","object":"response","status":"completed","output":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	defer finish()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p := catalogResponsesProvider("openai", upstream.URL)
	reg := provider.NewRegistryWithProviders(upstream.Client(), p)
	srv := New(reg, gdb, nil)
	srv.catalogWait = provider.DefaultCatalogWait
	if _, err := reg.Catalog().Refresh(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Catalog().ApplyProviderPatch(p, provider.RuntimePatchOptions{AddAPIKey: "test-key"}); err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- callCatalogResponse(srv, ctx, nil, "snapshot-known") }()
	select {
	case <-refreshStarted:
	case <-ctx.Done():
		t.Fatal("stale catalog did not start a background refresh")
	}
	select {
	case <-dispatched:
	case <-ctx.Done():
		t.Fatal("inference waited for the blocked catalog HTTP call")
	}
	select {
	case rec := <-done:
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	case <-ctx.Done():
		t.Fatal("inference did not finish before releasing catalog refresh")
	}
}

func TestColdCatalogResponsesAndLists(t *testing.T) {
	_, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	refreshStarted, release := make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	finish := func() { unblock.Do(func() { close(release) }) }
	var coldCalls, deniedCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cold/models":
			if coldCalls.Add(1) == 1 {
				close(refreshStarted)
			}
			select {
			case <-release:
				fmt.Fprint(w, `{"data":[{"id":"after-refresh"}]}`)
			case <-r.Context().Done():
			}
		case "/denied/models":
			deniedCalls.Add(1)
			fmt.Fprint(w, `{"data":[{"id":"denied-native"}]}`)
		case "/ready/models":
			fmt.Fprint(w, `{"data":[{"id":"already-listed"}]}`)
		case "/cold/responses":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"resp_cold","object":"response","status":"completed","output":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	defer finish()
	cold := catalogResponsesProvider("cold", upstream.URL+"/cold")
	ready := catalogResponsesProvider("ready", upstream.URL+"/ready")
	ready.ModelCapabilities = map[string][]string{"already-listed": {"chat"}}
	denied := catalogResponsesProvider("denied", upstream.URL+"/denied")
	reg := provider.NewRegistryWithProviders(upstream.Client(), cold, ready, denied)
	srv := New(reg, gdb, nil)
	srv.catalogWait = 100 * time.Millisecond
	coldOnly := &clientkey.Caller{AllowedProviders: []string{"cold"}}
	both := &clientkey.Caller{AllowedProviders: []string{"cold", "ready"}}
	deadline, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := reg.Catalog().Refresh(deadline, ready); err != nil {
		t.Fatal(err)
	}
	cancelCtx, stop := context.WithCancel(deadline)
	defer stop()
	canceled := make(chan *httptest.ResponseRecorder, 1)
	go func() { canceled <- callCatalogResponse(srv, cancelCtx, coldOnly, "after-refresh") }()
	select {
	case <-refreshStarted:
		stop()
	case <-deadline.Done():
		t.Fatal("no catalog refresh from cold request")
	}
	if rec := <-canceled; rec.Code != 499 {
		t.Fatalf("canceled request returned %d: %s", rec.Code, rec.Body.String())
	}
	if rec := callCatalogResponse(srv, deadline, coldOnly, "after-refresh"); rec.Code != http.StatusServiceUnavailable ||
		rec.Header().Get("Retry-After") != "2" || !strings.Contains(rec.Body.String(), "model_catalog_unavailable") {
		t.Fatalf("cold inference returned %d %v: %s", rec.Code, rec.Header(), rec.Body.String())
	}
	for _, endpoint := range []struct {
		path   string
		handle http.HandlerFunc
	}{
		{"/v1/models", srv.HandleOpenAIModelsList},
		{"/anthropic/v1/models", srv.HandleAnthropicModelsList},
		{"/v1beta/models", srv.HandleGeminiModelsList},
	} {
		for _, caller := range []*clientkey.Caller{coldOnly, both} {
			ctx, stop := context.WithTimeout(deadline, 15*time.Millisecond)
			rec := httptest.NewRecorder()
			endpoint.handle(rec, withCaller(httptest.NewRequestWithContext(ctx, http.MethodGet, endpoint.path, nil), caller))
			stop()
			if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Nexus-Catalog-Incomplete") != "cold" {
				t.Errorf("%s returned incorrect catalog headers: %v", endpoint.path, rec.Header())
			}
			if caller == coldOnly && (rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "2") {
				t.Errorf("%s returned %d instead of 503: %s", endpoint.path, rec.Code, rec.Body.String())
			}
			if caller == both && (rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "already-listed")) {
				t.Errorf("%s did not return the ready provider: %d %s", endpoint.path, rec.Code, rec.Body.String())
			}
		}
	}
	finish()
	if _, err := reg.Catalog().RefreshNow(deadline, cold, "cold"); err != nil {
		t.Fatalf("background refresh failed after caller cancellation: %v", err)
	}
	if rec := callCatalogResponse(srv, deadline, coldOnly, "after-refresh"); rec.Code != http.StatusOK {
		t.Fatalf("expected warmed request to succeed, got %d: %s", rec.Code, rec.Body.String())
	}
	if coldCalls.Load() != 1 || deniedCalls.Load() != 0 {
		t.Fatalf("expected one allowed catalog request and no denied requests, got cold=%d denied=%d", coldCalls.Load(), deniedCalls.Load())
	}
}

func TestResponsesWaitsToDisambiguateColdVendorNamespace(t *testing.T) {
	_, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	const model = "nvidia/nemotron-x"
	gate, release := context.WithCancel(t.Context())
	var nvidiaCalls, openRouterCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/nvidia/models":
			fmt.Fprint(w, `{"data":[{"id":"another-model"}]}`)
		case "/openrouter/models":
			select {
			case <-gate.Done():
				fmt.Fprintf(w, `{"data":[{"id":%q}]}`, model)
			case <-r.Context().Done():
			}
		case "/nvidia/responses":
			nvidiaCalls.Add(1)
			http.Error(w, "misrouted request", http.StatusBadRequest)
		case "/openrouter/responses":
			openRouterCalls.Add(1)
			var request struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != model {
				http.Error(w, "expected full vendor model ID", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"resp_namespaced","object":"response","status":"completed","output":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	defer release()
	nvidia := catalogResponsesProvider("nvidia", upstream.URL+"/nvidia")
	openRouter := catalogResponsesProvider("openrouter", upstream.URL+"/openrouter")
	reg := provider.NewRegistryWithProviders(upstream.Client(), nvidia, openRouter)
	srv := New(reg, gdb, nil)
	srv.catalogWait = 30 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := reg.Catalog().Refresh(ctx, nvidia); err != nil {
		t.Fatal(err)
	}
	rec := callCatalogResponse(srv, ctx, nil, model)
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "2" ||
		!strings.Contains(rec.Body.String(), "model_catalog_unavailable") || nvidiaCalls.Load()+openRouterCalls.Load() != 0 {
		t.Fatalf("expected 503 with no inference dispatch, got %d %v: %s", rec.Code, rec.Header(), rec.Body.String())
	}
	release()
	if _, err := reg.Catalog().RefreshNow(ctx, openRouter, "cold"); err != nil {
		t.Fatal(err)
	}
	rec = callCatalogResponse(srv, ctx, nil, model)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Nexus-Provider") != openRouter.ID ||
		nvidiaCalls.Load() != 0 || openRouterCalls.Load() != 1 {
		t.Fatalf("expected the full vendor model ID at OpenRouter, got %d %v: %s", rec.Code, rec.Header(), rec.Body.String())
	}
}

func TestReadOnlyViewsDoNotWarmColdCatalogs(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, fmt.Errorf("unexpected catalog request")
	})}
	p := catalogResponsesProvider("cold", "https://fixture.invalid")
	s := New(provider.NewRegistryWithProviders(client, p), nil, nil)
	for _, handle := range []http.HandlerFunc{s.HandleOpenAIModelsList, s.HandleAnthropicModelsList, s.HandleGeminiModelsList, s.HandleChatModelsList, s.HandleTextChatModelsList, s.HandleListGatewayModels, s.HandleGatewayTestPlan} {
		w := httptest.NewRecorder()
		handle(w, httptest.NewRequest("GET", "/?model=unknown", nil))
	}
	if calls.Load() != 0 || s.Registry.Catalog().State(p) != provider.CatalogCold {
		t.Fatal("read-only request triggered discovery")
	}
}
