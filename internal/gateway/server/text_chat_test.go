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
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/modelmeta"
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

func TestTextChatDirectoryDescribesModels(t *testing.T) {
	status := http.StatusOK
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodGet {
			_, _ = w.WriteString(`{"data":[{"id":"gpt-6.1-terra","type":"chat"},{"id":"glm-5.3:cloud","type":"chat"}]}`)
			return w.Result(), nil
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.WriteString(`{"error":{"message":"refused"}}`)
			return w.Result(), nil
		}
		_, _ = w.WriteString(`{"id":"test","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`)
		return w.Result(), nil
	})}
	official := &provider.Provider{ID: "openai", Enabled: true, NoKey: true, IncludeNonChat: true,
		Native: []ir.Protocol{ir.ProtoOpenAIChat}, Endpoints: provider.Endpoints{OpenAIChat: "https://api.openai.com/v1"}}
	registry := provider.NewRegistryWithProviders(client, official)
	db.SetProviderRegistry(registry)
	t.Cleanup(func() { db.SetProviderRegistry(nil) })
	database, err := db.InitDB(filepath.Join(t.TempDir(), "directory.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := routingtest.Member(database, &models.ModelRoute{
		ClientModel: "pkm-chat", TargetProvider: "openai", TargetModel: "gpt-6.1-terra", IsActive: true,
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(registry, database, nil)
	srv.Meta = modelmeta.New(modelmeta.Options{Disabled: true, Overrides: func(_, model string) (modelmeta.Meta, bool) {
		return modelmeta.Meta{Context: 1000000, MaxOutput: 64000, Reasoning: true, Inputs: []string{"text", "image"},
			HasPrice: true, Input: 1, Output: 5}, model == "gpt-6.1-terra"
	}})
	warmCatalog(t, srv)
	caller := &clientkey.Caller{Name: "fixture", FullChatCatalog: true, AllowedModels: []string{"pkm-chat"}}

	row := func(id string) chatDirectoryModel {
		t.Helper()
		w := httptest.NewRecorder()
		srv.HandleTextChatModelsList(w, withCaller(httptest.NewRequest(http.MethodGet, "/v1/policies/text-chat/models", nil), caller))
		var result struct{ Data []chatDirectoryModel }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		for _, model := range result.Data {
			if model.ID == id {
				return model
			}
		}
		t.Fatalf("%s is not listed: %s", id, w.Body.String())
		return chatDirectoryModel{}
	}
	alias := row("pkm-chat")
	if alias.UpstreamModel != "gpt-6.1-terra" || alias.Vendor != "OpenAI" || alias.Context != 1000000 || alias.MaxOutput != 64000 ||
		!alias.Reasoning || !slices.Contains(alias.InputModalities, "image") || alias.Price == nil || alias.Price.Output != 5 {
		t.Fatalf("alias row lacks the metadata of its backend model: %+v", alias)
	}
	bare := row("glm-5.3:cloud")
	if bare.UpstreamModel != "" || bare.Vendor != "Z.ai" || bare.Context != 0 || bare.Price != nil || bare.State != modelReady {
		t.Fatalf("unknown metadata must stay absent: %+v", bare)
	}

	if !alias.FirstPartyAPI || bare.FirstPartyAPI {
		t.Fatal("only models within the key's own allowlist can use the openai-api policy")
	}
	official.Endpoints.OpenAIChat = "https://mirror.invalid/v1"
	if row("pkm-chat").FirstPartyAPI {
		t.Fatal("a backend that is not the official OpenAI API must not be marked")
	}

	send := func(want int) {
		t.Helper()
		// Each step checks the model itself, so an earlier refusal must not leave the provider cooling.
		srv.Cooldown.Clear("openai")
		w := httptest.NewRecorder()
		body := `{"model":"glm-5.3:cloud","messages":[{"role":"user","content":"test"}]}`
		srv.HandleTextChat(w, withCaller(httptest.NewRequest(http.MethodPost, "/v1/policies/text-chat/chat/completions", strings.NewReader(body)), caller))
		if w.Code != want {
			t.Fatalf("got %d %s, want %d", w.Code, w.Body.String(), want)
		}
	}
	for _, step := range []struct {
		status int
		state  string
	}{{402, modelNoCredit}, {410, modelRetired}, {500, modelRetired}, {200, modelReady}, {404, modelRetired}} {
		status = step.status
		send(step.status)
		if got := row("glm-5.3:cloud").State; got != step.state {
			t.Fatalf("after HTTP %d the state is %q, want %q", step.status, got, step.state)
		}
		if got := row("pkm-chat").State; got != modelReady {
			t.Fatalf("a refusal of one model marked another: %q", got)
		}
	}
	srv.modelHealth.clear("openai")
	if got := row("glm-5.3:cloud").State; got != modelReady {
		t.Fatalf("clearing the provider kept state %q", got)
	}
}
