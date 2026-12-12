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

func TestGlobMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern, value string
		want           bool
	}{
		{"*:free", "nvidia/nemotron-3-nano:free", true},
		{"*:free", "nvidia/nemotron-3-nano", false},
		{"nvidia/*", "nvidia/a/b", true},
		{"GPT-4*", "gpt-4o-mini", true},
		{"*-preview*", "gemini-3-flash-preview:latest", true},
		{"ab*b", "ab", false},
		{"a*b*c", "a-c-b", false},
		{"exact", "exact", true},
		{"exact", "exactly", false},
		{"*", "", true},
	} {
		if got := globMatch(tc.pattern, tc.value); got != tc.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", tc.pattern, tc.value, got, tc.want)
		}
	}
}

func TestChatCatalogRulesCurateOnlyTheTextChatPolicy(t *testing.T) {
	var sent []string
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method != http.MethodGet:
			sent = append(sent, req.URL.Host)
			_, _ = w.WriteString(`{"id":"test","model":"shared","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`)
		case req.URL.Host == "first":
			_, _ = w.WriteString(`{"data":[{"id":"shared","type":"chat"},{"id":"solo:free","type":"chat"},{"id":"vector","type":"embedding"}]}`)
		default:
			_, _ = w.WriteString(`{"data":[{"id":"shared","type":"chat"},{"id":"vendor/other","type":"chat"}]}`)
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
	path := filepath.Join(t.TempDir(), "chat-catalog.db")
	database, err := db.InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, target := range []string{"first", "second"} {
		if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "daily", TargetProvider: target,
			TargetModel: "shared", Priority: i, IsActive: true}); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range registry.List() {
		if _, err := registry.Catalog().Refresh(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(registry, database, nil)
	full := &clientkey.Caller{Name: "pkm", AllowedModels: []string{"daily"}, FullChatCatalog: true}

	type directory struct {
		Hidden int
		Data   []chatDirectoryModel
	}
	list := func() (directory, map[string]string) {
		t.Helper()
		w := httptest.NewRecorder()
		srv.HandleTextChatModelsList(w, withCaller(httptest.NewRequest(http.MethodGet, "/v1/policies/text-chat/models", nil), full))
		var result directory
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("directory: %d %s", w.Code, w.Body.String())
		}
		primary := map[string]string{}
		for _, row := range result.Data {
			primary[row.ID] = row.Provider
		}
		return result, primary
	}
	send := func(handler http.HandlerFunc, model string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": "test"}}})
		w := httptest.NewRecorder()
		handler(w, withCaller(httptest.NewRequest(http.MethodPost, "/v1/policies/text-chat/chat/completions", strings.NewReader(string(body))), full))
		return w
	}
	admin := func(method, target, body string, want int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		switch {
		case method == http.MethodGet:
			srv.HandleChatCatalog(w, r)
		case method == http.MethodPut:
			srv.HandlePutChatCatalogRules(w, r)
		case method == http.MethodDelete:
			srv.HandleResetChatCatalogRules(w, r)
		default:
			srv.HandleModelCatalogTags(w, r)
		}
		var out map[string]any
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%s %s: HTTP %d, want %d: %s", method, target, w.Code, want, w.Body.String())
		}
		return out
	}

	// The default rule hides free endpoints from listing and sending.
	result, primary := list()
	if result.Hidden != 1 || primary["solo:free"] != "" || primary["shared"] != "first" || primary["daily"] != "first" || primary["vendor/other"] != "second" {
		t.Fatalf("default rules: %+v", result)
	}
	if w := send(srv.HandleTextChat, "solo:free"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "chat_catalog_hidden") {
		t.Fatalf("a hidden model was accepted: %d %s", w.Code, w.Body.String())
	}

	// Hiding one backend row moves a shared name, and an alias, to the other backend in chat only.
	admin(http.MethodPatch, "/api/gateway/model-catalog/tags", `{"models":[{"provider_id":"first","id":"shared"}],"add":["Chat-Hidden"]}`, http.StatusOK)
	if _, primary = list(); primary["shared"] != "second" || primary["daily"] != "second" {
		t.Fatalf("row hide did not move the primary: %+v", primary)
	}
	for _, model := range []string{"shared", "daily"} {
		if w := send(srv.HandleTextChat, model); w.Code != http.StatusOK || w.Header().Get("X-Nexus-Provider") != "second" {
			t.Fatalf("%s: want second, got %d %s", model, w.Code, w.Body.String())
		}
	}
	if w := send(srv.HandleOpenAIChat, "daily"); w.Code != http.StatusOK || w.Header().Get("X-Nexus-Provider") != "first" {
		t.Fatalf("ordinary chat must ignore chat catalog rules: %d %s", w.Code, w.Body.String())
	}

	// Turning a provider off removes names left with no route; a provider-scoped pattern spares other backends.
	admin(http.MethodPut, "/api/gateway/chat-catalog/rules", `{"disabled_providers":["SECOND"],"hide":[{"pattern":"*:free"},{"pattern":"vendor/*","provider":"first"}]}`, http.StatusOK)
	result, primary = list()
	if len(result.Data) != 0 || result.Hidden != 4 {
		t.Fatalf("disabled provider: %+v", result)
	}
	if w := send(srv.HandleTextChat, "daily"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "chat_catalog_hidden") {
		t.Fatalf("all routes hidden: %d %s", w.Code, w.Body.String())
	}
	admin(http.MethodPut, "/api/gateway/chat-catalog/rules", `{"disabled_providers":[]}`, http.StatusOK)
	if _, primary = list(); primary["vendor/other"] != "second" || primary["solo:free"] != "" {
		t.Fatalf("partial update or provider-scoped pattern: %+v", primary)
	}

	preview := admin(http.MethodGet, "/api/gateway/chat-catalog", "", http.StatusOK)
	if preview["customized"] != true || preview["listed"] != float64(3) || preview["hidden"] != float64(1) {
		t.Fatalf("preview counts: %+v", preview)
	}
	reasons := map[string]string{}
	for _, raw := range preview["models"].([]any) {
		row := raw.(map[string]any)
		for _, route := range row["routes"].([]any) {
			route := route.(map[string]any)
			reason, _ := route["reason"].(string)
			reasons[row["id"].(string)+"@"+route["provider"].(string)] = reason
		}
	}
	if reasons["shared@first"] != "model" || reasons["shared@second"] != "" || reasons["solo:free@first"] != "pattern" {
		t.Fatalf("preview reasons: %+v", reasons)
	}
	if _, ok := reasons["vector@first"]; ok {
		t.Fatalf("models without a text-chat route belong outside the preview: %+v", reasons)
	}

	admin(http.MethodPut, "/api/gateway/chat-catalog/rules", `{"disabled_providers":["missing"]}`, http.StatusBadRequest)
	admin(http.MethodPut, "/api/gateway/chat-catalog/rules", `{"hide":[{"pattern":"  "}]}`, http.StatusBadRequest)
	admin(http.MethodPut, "/api/gateway/chat-catalog/rules", `{"hide":[],"extra":1}`, http.StatusBadRequest)

	// Saved rules survive a restart, and a reset restores the defaults.
	reopened := New(registry, database, nil)
	if rules := reopened.chatRulesState(); !rules.saved || !slices.Contains(rules.rules.Hide, chatHideRule{Pattern: "vendor/*", Provider: "first"}) {
		t.Fatalf("saved rules not reloaded: %+v", rules)
	}
	reset := admin(http.MethodDelete, "/api/gateway/chat-catalog/rules", "", http.StatusOK)
	if reset["customized"] != false || New(registry, database, nil).chatRulesState().saved {
		t.Fatalf("reset: %+v", reset)
	}
	if !slices.Equal(sent, []string{"second", "second", "first"}) {
		t.Fatalf("unexpected upstream calls: %+v", sent)
	}
}

func TestChatHiddenCacheInvalidatesOnTagChanges(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	if err := g.AutoMigrate(&models.ModelTag{}); err != nil {
		t.Fatal(err)
	}
	if err := routingtest.Member(g, &models.ModelRoute{ClientModel: "chat-test", TargetProvider: "openai", TargetModel: "gpt-6-luna"}); err != nil {
		t.Fatal(err)
	}
	if err := s.WarmChatCatalog(t.Context()); err != nil {
		t.Fatal(err)
	}
	get := func() *chatCatalogView {
		v, err := s.chatCatalogView(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	original := get()
	key := catalogKey{"openai", "gpt-6-luna"}
	for _, op := range []string{"add", "remove"} {
		body := `{"models":[{"provider_id":"openai","id":"gpt-6-luna"}],"` + op + `":["chat-hidden"]}`
		w := httptest.NewRecorder()
		s.HandleModelCatalogTags(w, httptest.NewRequest("PATCH", "/", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		view := get()
		if view == original || view != get() || view.hiddenRows[key] != (op == "add") || original.hiddenRows[key] {
			t.Fatal("invalid snapshot after", op)
		}
	}
	if err := g.Migrator().DropTable(&models.ModelTag{}); err != nil {
		t.Fatal(err)
	}
	if get().hiddenRows[key] {
		t.Fatal("cached tag survived removal")
	}
	s.invalidateChatTags()
	if _, err := s.chatCatalogView(t.Context()); err == nil {
		t.Fatal("failed to reject unavailable tags")
	}
}
