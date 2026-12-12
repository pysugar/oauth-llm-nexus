package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestFullChatCatalogOnlyExtendsPublishedTextChat(t *testing.T) {
	var sent []string
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodGet {
			_, _ = w.WriteString(`{"data":[{"id":"shared","type":"chat"},{"id":"vector","type":"embedding"},{"id":"unknown-model"}]}`)
		} else {
			sent = append(sent, req.URL.Host)
			_, _ = w.WriteString(`{"id":"test","model":"shared","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`)
		}
		return w.Result(), nil
	})}
	first := &provider.Provider{ID: "first", Enabled: true, NoKey: true, IncludeNonChat: true,
		Native: []ir.Protocol{ir.ProtoOpenAIChat}, Endpoints: provider.Endpoints{OpenAIChat: "http://first/v1"}}
	second := &provider.Provider{ID: "second", Enabled: true, NoKey: true, IncludeNonChat: true,
		Native: []ir.Protocol{ir.ProtoOpenAIChat}, Endpoints: provider.Endpoints{OpenAIChat: "http://second/v1"}}
	registry := provider.NewRegistryWithProviders(client, first, second)
	db.SetProviderRegistry(registry)
	t.Cleanup(func() { db.SetProviderRegistry(nil) })
	database, err := db.InitDB(filepath.Join(t.TempDir(), "text-chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []models.ModelRoute{
		{ClientModel: "limited", TargetProvider: "first", TargetModel: "shared", IsActive: true},
		{ClientModel: "shared", TargetProvider: "second", TargetModel: "shared", IsActive: true},
		{ClientModel: "shared", TargetProvider: "first", TargetModel: "shared", Priority: 1, IsActive: true},
		{ClientModel: "mixed", TargetProvider: "first", TargetModel: "vector", IsActive: true},
		{ClientModel: "mixed", TargetProvider: "second", TargetModel: "shared", Priority: 1, IsActive: true},
		{ClientModel: "pinned-vector", TargetProvider: "first", TargetModel: "vector", IsActive: true},
		{ClientModel: "pinned-vector", TargetProvider: "second", TargetModel: "shared", Priority: 1, IsActive: true},
	} {
		if err := routingtest.Member(database, &row); err != nil {
			t.Fatal(err)
		}
	}
	for _, alias := range []string{"shared", "pinned-vector"} {
		if err := routingtest.Policy(database, alias, models.StrategyPinned); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(registry, database, nil)
	warmCatalog(t, srv)
	limited := &clientkey.Caller{Name: "fixture", AllowedModels: []string{"limited"}, AllowedProviders: []string{"first"}}
	full := *limited
	full.FullChatCatalog = true

	directory := func(handler http.HandlerFunc, path string, caller *clientkey.Caller) (string, []chatDirectoryModel) {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, withCaller(httptest.NewRequest(http.MethodGet, path, nil), caller))
		var result struct {
			Scope string
			Data  []chatDirectoryModel
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("unexpected directory: %d %s", w.Code, w.Body.String())
		}
		return result.Scope, result.Data
	}
	scope, rows := directory(srv.HandleTextChatModelsList, "/v1/policies/text-chat/models", limited)
	if scope != "restricted" || len(rows) != 1 || rows[0].ID != "limited" {
		t.Fatalf("limited directory: %s %+v", scope, rows)
	}
	scope, rows = directory(srv.HandleTextChatModelsList, "/v1/policies/text-chat/models", &full)
	if scope != "all" || len(rows) != 3 || rows[0].ID != "limited" || rows[1].ID != "mixed" ||
		rows[1].Provider != "second" || rows[2].ID != "shared" || rows[2].Provider != "second" || rows[2].Strategy != "pinned" {
		t.Fatalf("full directory: %s %+v", scope, rows)
	}
	_, rows = directory(srv.HandleChatModelsList, "/v1/models/chat", &full)
	if len(rows) != 1 || rows[0].ID != "limited" {
		t.Fatalf("legacy directory should keep its allowlists: %+v", rows)
	}
	_, rows = directory(srv.HandleTextChatModelsList, "/v1/policies/text-chat/models?id=first%2Fshared", &full)
	if len(rows) != 0 {
		t.Fatalf("a provider-qualified shorthand must not be published: %+v", rows)
	}

	send := func(handler http.HandlerFunc, model string, caller *clientkey.Caller) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": "test"}}})
		r := withCaller(httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body))), caller)
		r.Header.Set("X-Nexus-Provider", "first")
		handler(w, r)
		return w
	}
	for _, model := range []string{"shared", "mixed"} {
		w := send(srv.HandleTextChat, model, &full)
		if w.Code != 200 || w.Header().Get("X-Nexus-Provider") != "second" {
			t.Fatalf("%s: wanted second backend, got %d %s", model, w.Code, w.Body.String())
		}
	}
	for _, model := range []string{"pinned-vector", "vector", "unknown-model", "first/shared"} {
		if w := send(srv.HandleTextChat, model, &full); w.Code < 400 {
			t.Fatalf("%s is ineligible: %d %s", model, w.Code, w.Body.String())
		}
	}
	if w := send(srv.HandleTextChat, "shared", limited); w.Code != http.StatusForbidden {
		t.Fatalf("limited caller can use a disallowed route: %d %s", w.Code, w.Body.String())
	}
	for _, ordinary := range []http.HandlerFunc{srv.HandleOpenAIChat, srv.HandleFirstPartyOpenAIChat} {
		if w := send(ordinary, "shared", &full); w.Code != http.StatusForbidden {
			t.Fatalf("ordinary API did not apply its own allowlists: %d %s", w.Code, w.Body.String())
		}
	}
	if !slices.Equal(sent, []string{"second", "second"}) {
		t.Fatalf("unexpected upstream calls: %+v", sent)
	}
	if err := routingtest.Member(database, &models.ModelRoute{
		ClientModel: "new-chat", TargetProvider: "second", TargetModel: "shared", IsActive: true,
	}); err != nil {
		t.Fatal(err)
	}
	_, rows = directory(srv.HandleTextChatModelsList, "/v1/policies/text-chat/models", &full)
	if !slices.ContainsFunc(rows, func(row chatDirectoryModel) bool { return row.ID == "new-chat" && row.Provider == "second" }) {
		t.Fatalf("the existing grant must cover newly published chat routes: %+v", rows)
	}
}
