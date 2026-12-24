package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/usage"
	"gorm.io/gorm"
)

func makeGenericRequest(method, path, provider string, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("provider", provider)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestGenericCompatProxyUsesLiveRegistry(t *testing.T) {
	var calls int
	var wantPath, wantKey string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != wantPath || r.Header.Get("Authorization") != "Bearer "+wantKey ||
			r.Header.Get("X-Api-Key") != "" || r.Header.Get("X-Goog-Api-Key") != "" ||
			r.URL.Query().Has("key") || r.URL.Query().Get("mode") != "test" {
			t.Error("upstream path, credentials or query did not match the registered configuration")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer up.Close()
	p := &provider.Provider{ID: "custom", Enabled: true, Endpoints: provider.Endpoints{OpenAIChat: up.URL + "/api/v1"}, Keys: provider.NewKeyRing(false, "mock-first")}
	reg := provider.NewRegistryWithProviders(up.Client(), p)
	handler := GenericCompatProxyHandlerWithMonitor(reg, nil, nil)
	request := func(id, path string, want int) {
		t.Helper()
		req := makeGenericRequest(http.MethodPost, "/"+id+path+"?key=gateway-test&mode=test", id, "{}")
		req.Header.Set("X-Api-Key", "gateway-test")
		req.Header.Set("X-Goog-Api-Key", "gateway-test")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s %s: got %d want %d", id, path, rec.Code, want)
		}
	}
	wantPath, wantKey = "/api/v1/chat/completions", "mock-first"
	request("custom", "/v1/chat/completions", 200)
	off := false
	if _, err := p.ApplyRuntimePatch(&off, nil, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	request("custom", "/v1/messages", 503)
	request("google", "/v1/messages", 404)
	on := true
	p.Keys.RemoveByMasked(p.Keys.MaskedKeys()[0])
	if _, err := p.ApplyRuntimePatch(&on, nil, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	request("custom", "/v1/messages", 503)
	if _, err := p.ApplyRuntimePatch(nil, nil, nil, nil, "mock-second"); err != nil {
		t.Fatal(err)
	}
	wantPath, wantKey = "/api/v1/messages", "mock-second"
	request("custom", "/v1/messages", 200)
	if calls != 2 {
		t.Errorf("got %d upstream requests", calls)
	}
}

func TestWorkersAIRequiresCatalogCheckedRoutes(t *testing.T) {
	p := &provider.Provider{ID: "custom-workers", Preset: "cloudflare"}
	handler := GenericCompatProxyHandler(provider.NewRegistryWithProviders(nil, p))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, makeGenericRequest("POST", "/custom-workers/v1/chat/completions", p.ID, "{}"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unexpected raw account proxy status: %d", rec.Code)
	}
}

func TestRegisteredVertexPublisher(t *testing.T) {
	var calls int
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/publishers/google/models/sample:countTokens" || r.Header.Get("x-goog-api-key") != "vertex-fixture" || r.URL.Query().Has("key") {
			t.Error("unexpected Vertex forwarding configuration")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer up.Close()
	p := &provider.Provider{ID: "vertex", Enabled: true, Endpoints: provider.Endpoints{Gemini: up.URL + "/v1/publishers/google"}, AuthMode: "x-goog-api-key", Keys: provider.NewKeyRing(false, "vertex-fixture")}
	handler := VertexPublisherProxyHandler(provider.NewRegistryWithProviders(up.Client(), p))
	call := func(want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/publishers/google/models/sample:countTokens?key=gateway-test", strings.NewReader("{}")))
		if rec.Code != want {
			t.Fatalf("got %d want %d", rec.Code, want)
		}
	}
	call(200)
	off := false
	if _, err := p.ApplyRuntimePatch(&off, nil, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	call(503)
	if calls != 1 {
		t.Fatal("disabled provider received a request")
	}
}

func TestCompatProxyCallsReachTheLedger(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"slow down"}}`))
	}))
	defer up.Close()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.UsageRecord{}); err != nil {
		t.Fatal(err)
	}
	ledger := usage.NewLedger(db, 0)
	defer ledger.Close(context.Background())
	p := &provider.Provider{ID: "custom", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: up.URL + "/v1"}}
	handler := GenericCompatProxyHandlerWithMonitor(provider.NewRegistryWithProviders(up.Client(), p), nil, ledger)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, makeGenericRequest(http.MethodPost, "/custom/v1/chat/completions", "custom", `{"model":"m1"}`))
	ledger.Flush()
	var row models.UsageRecord
	if err := db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.RequestID == "" || row.RequestID != rec.Header().Get("X-Nexus-Request-Id") || row.Kind != "proxy" || row.Provider != "custom" ||
		row.ClientModel != "m1" || row.Status != 429 || row.Error != "slow down" || row.Attempts != 1 {
		t.Fatalf("ledger row %+v", row)
	}
}
