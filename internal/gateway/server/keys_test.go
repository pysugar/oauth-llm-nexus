package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/middleware"
)

func withCaller(req *http.Request, c *clientkey.Caller) *http.Request {
	return req.WithContext(clientkey.WithCaller(req.Context(), c))
}

func TestClientKeyProviderAllowlistAcrossProtocols(t *testing.T) {
	beh := &mockUpstreamBehavior{}
	srv, gdb := setupTestServer(t, beh)
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "r1", TargetProvider: "deepseek", TargetModel: "deepseek-reasoner", Priority: 0, IsActive: true,
	})
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "r1", TargetProvider: "amd", TargetModel: "amd/r1", Priority: 1, IsActive: true,
	})

	// Allowed subset: deepseek (priority 0) is filtered out, so amd serves the request.
	amdOnly := &clientkey.Caller{Name: "pkm-app", AllowedProviders: []string{"amd"}}
	req := withCaller(httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		strings.NewReader(`{"model":"r1","messages":[{"role":"user","content":"hi"}]}`)), amdOnly)
	rec := httptest.NewRecorder()
	srv.HandleOpenAIChat(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Nexus-Provider") != "amd" || beh.amdCalls.Load() != 1 {
		t.Fatalf("expected amd to serve filtered plan, got %d provider=%q body=%s",
			rec.Code, rec.Header().Get("X-Nexus-Provider"), rec.Body.String())
	}

	// Nothing permitted remains: protocol-correct 403 without contacting any upstream.
	openaiOnly := &clientkey.Caller{Name: "pkm-app", AllowedProviders: []string{"openai"}}
	anthReq := withCaller(httptest.NewRequest(http.MethodPost, "/anthropic/v1/messages",
		strings.NewReader(`{"model":"r1","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`)), openaiOnly)
	rec = httptest.NewRecorder()
	srv.HandleAnthropicMessages(rec, anthReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	var anthErr struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &anthErr); err != nil || anthErr.Type != "error" ||
		anthErr.Error.Type != "permission_error" || !strings.Contains(anthErr.Error.Message, "deepseek") {
		t.Fatalf("expected Anthropic permission_error envelope, got %s", rec.Body.String())
	}
	if beh.amdCalls.Load() != 1 {
		t.Fatalf("denied request must not reach upstream, amd calls=%d", beh.amdCalls.Load())
	}

	gemReq := withCaller(httptest.NewRequest(http.MethodPost, "/v1beta/models/r1:generateContent",
		strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)), openaiOnly)
	rec = httptest.NewRecorder()
	srv.HandleGeminiModels(rec, gemReq)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("expected Gemini PERMISSION_DENIED, got %d: %s", rec.Code, rec.Body.String())
	}

	// Explicit provider selection cannot escape the allowlist.
	hdrReq := withCaller(httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		strings.NewReader(`{"model":"r1","messages":[{"role":"user","content":"hi"}]}`)), amdOnly)
	hdrReq.Header.Set("X-Nexus-Provider", "deepseek")
	rec = httptest.NewRecorder()
	srv.HandleOpenAIChat(rec, hdrReq)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "forbidden_by_key_policy") {
		t.Fatalf("expected 403 for header-forced disallowed provider, got %d: %s", rec.Code, rec.Body.String())
	}

	// Non-generation Gemini actions always reach gemini and are gated too.
	countReq := withCaller(httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini-2.5-flash:countTokens",
		strings.NewReader(`{}`)), openaiOnly)
	rec = httptest.NewRecorder()
	srv.HandleGeminiModels(rec, countReq)
	if rec.Code != http.StatusForbidden || beh.geminiCalls.Load() != 0 {
		t.Fatalf("expected 403 before Gemini forwarding, got %d calls=%d: %s", rec.Code, beh.geminiCalls.Load(), rec.Body.String())
	}

	// Per-key counters: 1 success + 4 denials attributed to pkm-app.
	ks := srv.Metrics.KeySnapshot("pkm-app")
	if ks == nil || ks.Requests != 5 || ks.Success != 1 || ks.Errors != 4 || ks.LastStatus != http.StatusForbidden {
		t.Fatalf("unexpected key metrics %+v", ks)
	}
	if snap := srv.Metrics.Snapshot(); len(snap.Keys) != 1 || snap.Keys[0].Name != "pkm-app" {
		t.Fatalf("expected keys in stats snapshot, got %+v", snap.Keys)
	}
}

func TestClientKeyModelAllowlist(t *testing.T) {
	beh := &mockUpstreamBehavior{}
	srv, gdb := setupTestServer(t, beh)
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "gpt-4o", TargetProvider: "openai", TargetModel: "gpt-4o", IsActive: true,
	})
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "r1", TargetProvider: "amd", TargetModel: "amd/r1", IsActive: true,
	})
	agent := &clientkey.Caller{Name: "agent", AllowedModels: []string{"gpt-*"}}

	post := func(model string) *httptest.ResponseRecorder {
		req := withCaller(httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
			strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"hi"}]}`)), agent)
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, req)
		return rec
	}
	if rec := post("gpt-4o"); rec.Code != http.StatusOK {
		t.Fatalf("expected allowed model, got %d: %s", rec.Code, rec.Body.String())
	}
	rec := post("r1")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "forbidden_by_key_policy") || beh.amdCalls.Load() != 0 {
		t.Fatalf("expected 403 for model outside allowlist, got %d calls=%d: %s", rec.Code, beh.amdCalls.Load(), rec.Body.String())
	}
}

func TestClientKeyCannotRestoreUnregisteredProvider(t *testing.T) {
	beh := &mockUpstreamBehavior{}
	srv, gdb := setupTestServer(t, beh)
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "oauth-only", TargetProvider: "google", TargetModel: "gemini-3-pro", IsActive: true,
	})
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "mixed", TargetProvider: "google", TargetModel: "gemini-3-pro", Priority: 0, IsActive: true,
	})
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "mixed", TargetProvider: "amd", TargetModel: "amd/r1", Priority: 1, IsActive: true,
	})

	post := func(model string, c *clientkey.Caller) *httptest.ResponseRecorder {
		req := withCaller(httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
			strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"hi"}]}`)), c)
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, req)
		return rec
	}

	amdOnly := &clientkey.Caller{Name: "pkm-app", AllowedProviders: []string{"amd"}}
	googleOnly := &clientkey.Caller{Name: "old-config", AllowedProviders: []string{"google"}}
	for _, tc := range []struct {
		caller  *clientkey.Caller
		visible bool
	}{{amdOnly, true}, {googleOnly, false}, {&clientkey.Caller{AllowedModels: []string{"other"}}, false}} {
		rec := httptest.NewRecorder()
		srv.HandleOpenAIModelsList(rec, withCaller(httptest.NewRequest(http.MethodGet, "/v1/models", nil), tc.caller))
		if got := strings.Contains(rec.Body.String(), `"id":"mixed"`); got != tc.visible || strings.Contains(rec.Body.String(), "oauth-only") {
			t.Fatalf("unexpected catalog visibility: %s", rec.Body.String())
		}
	}
	if rec := post("oauth-only", googleOnly); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unregistered route: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("mixed", googleOnly); rec.Code != http.StatusForbidden || beh.amdCalls.Load() != 0 {
		t.Fatalf("unregistered permission allowed a request: %d", rec.Code)
	}
	if rec := post("mixed", amdOnly); rec.Code != http.StatusOK || rec.Header().Get("X-Nexus-Provider") != "amd" {
		t.Fatalf("registered failover: %d %s", rec.Code, rec.Body.String())
	}
}

func TestClientKeyEmbeddingsAllowlist(t *testing.T) {
	capt := &embedCapture{}
	srv, gdb := setupEmbeddingServer(t, capt)
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "kb-embed", TargetProvider: "openai", TargetModel: "text-embedding-3-small", Priority: 0, IsActive: true,
	})
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "kb-embed", TargetProvider: "nvidia", TargetModel: "nvidia/nv-embedqa-e5-v5", Priority: 1, IsActive: true,
	})

	post := func(c *clientkey.Caller) *httptest.ResponseRecorder {
		req := withCaller(httptest.NewRequest(http.MethodPost, "/v1/embeddings",
			strings.NewReader(`{"model":"kb-embed","input":"private note"}`)), c)
		rec := httptest.NewRecorder()
		srv.HandleOpenAIEmbeddings(rec, req)
		return rec
	}
	rec := post(&clientkey.Caller{Name: "pkm-app", AllowedProviders: []string{"nvidia"}})
	if rec.Code != http.StatusOK || rec.Header().Get("X-Nexus-Provider") != "nvidia" || len(capt.openaiBody) != 0 {
		t.Fatalf("expected nvidia only, got %d provider=%q openai calls=%d", rec.Code, rec.Header().Get("X-Nexus-Provider"), len(capt.openaiBody))
	}
	rec = post(&clientkey.Caller{Name: "pkm-app", AllowedProviders: []string{"gemini"}})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "permission_error") || len(capt.nvidiaBody) != 1 {
		t.Fatalf("expected OpenAI-format 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if ks := srv.Metrics.KeySnapshot("pkm-app"); ks == nil || ks.Requests != 2 || ks.Errors != 1 || ks.InputTokens != 5 || ks.LastProvider != "nvidia" {
		t.Fatalf("unexpected key metrics %+v", ks)
	}
}

func TestClientKeysAdminAPIEndToEnd(t *testing.T) {
	beh := &mockUpstreamBehavior{}
	srv, gdb := setupTestServer(t, beh)
	if err := gdb.AutoMigrate(&models.ClientKey{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "r1", TargetProvider: "deepseek", TargetModel: "deepseek-reasoner", Priority: 0, IsActive: true,
	})
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "r1", TargetProvider: "amd", TargetModel: "amd/r1", Priority: 1, IsActive: true,
	})

	rtr := chi.NewRouter()
	rtr.Get("/api/gateway/keys", srv.HandleListClientKeys)
	rtr.Post("/api/gateway/keys", srv.HandleCreateClientKey)
	rtr.Patch("/api/gateway/keys/{id}", srv.HandleUpdateClientKey)
	rtr.Delete("/api/gateway/keys/{id}", srv.HandleDeleteClientKey)
	rtr.With(middleware.APIKeyAuth(gdb)).Post("/v1/chat/completions", srv.HandleOpenAIChat)
	do := func(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		rtr.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodPost, "/api/gateway/keys", `{"name":"pkm-app","allowed_providers":["AMD"," amd "],"allowed_models":["r1"],"full_chat_catalog":true}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Key    adminClientKeyDTO `json:"key"`
		APIKey string            `json:"api_key"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if !strings.HasPrefix(created.APIKey, clientkey.KeyPrefix) || created.Key.MaskedKey == created.APIKey ||
		strings.Join(created.Key.AllowedProviders, ",") != "amd" || !created.Key.Restricted || !created.Key.FullChatCatalog {
		t.Fatalf("unexpected create response %s", rec.Body.String())
	}
	var row models.ClientKey
	gdb.First(&row, created.Key.ID)
	if row.KeyHash != clientkey.Hash(created.APIKey) {
		t.Fatal("stored hash does not match issued key")
	}

	for _, c := range []struct {
		body string
		want int
	}{
		{`{"name":"pkm-app"}`, http.StatusConflict},
		{`{"name":"other","allowed_providers":["no-such-provider"]}`, http.StatusBadRequest},
		{`{"name":"legacy"}`, http.StatusBadRequest},
		{`{"name":""}`, http.StatusBadRequest},
	} {
		if rec := do(http.MethodPost, "/api/gateway/keys", c.body, nil); rec.Code != c.want {
			t.Fatalf("body %s: expected %d, got %d: %s", c.body, c.want, rec.Code, rec.Body.String())
		}
	}

	// The issued key authenticates and is restricted to amd: deepseek (priority 0) is skipped.
	auth := map[string]string{"Authorization": "Bearer " + created.APIKey}
	rec = do(http.MethodPost, "/v1/chat/completions", `{"model":"r1","messages":[{"role":"user","content":"hi"}]}`, auth)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Nexus-Provider") != "amd" {
		t.Fatalf("expected amd via client key, got %d provider=%q: %s", rec.Code, rec.Header().Get("X-Nexus-Provider"), rec.Body.String())
	}
	if rec := do(http.MethodPost, "/v1/chat/completions", `{"model":"r1","messages":[]}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without key once client keys exist, got %d", rec.Code)
	}

	rec = do(http.MethodGet, "/api/gateway/keys", "", nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), created.APIKey) {
		t.Fatalf("list must not leak plaintext: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Keys []adminClientKeyDTO `json:"keys"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Keys) != 1 || listed.Keys[0].Stats == nil || listed.Keys[0].Stats.Success != 1 || listed.Keys[0].LastUsedAt == "" {
		t.Fatalf("expected one key with stats and last_used_at, got %s", rec.Body.String())
	}

	// PATCH by name: clear the provider allowlist, keep models; PATCH by id: disable.
	rec = do(http.MethodPatch, "/api/gateway/keys/pkm-app", `{"allowed_providers":[]}`, nil)
	var patched adminClientKeyDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &patched)
	if rec.Code != http.StatusOK || len(patched.AllowedProviders) != 0 || strings.Join(patched.AllowedModels, ",") != "r1" || !patched.FullChatCatalog {
		t.Fatalf("unexpected patch result %d: %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPatch, "/api/gateway/keys/pkm-app", `{"full_chat_catalog":false}`, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &patched)
	if rec.Code != http.StatusOK || patched.FullChatCatalog || strings.Join(patched.AllowedModels, ",") != "r1" {
		t.Fatalf("revoking the catalog grant must keep the existing allowlist: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/v1/chat/completions", `{"model":"r1","messages":[{"role":"user","content":"hi"}]}`, auth)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Nexus-Provider") != "deepseek" {
		t.Fatalf("expected deepseek after clearing allowlist, got %d provider=%q", rec.Code, rec.Header().Get("X-Nexus-Provider"))
	}
	idPath := "/api/gateway/keys/" + strconv.FormatUint(uint64(created.Key.ID), 10)
	if rec := do(http.MethodPatch, idPath, `{"disabled":true}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("disable failed %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/v1/chat/completions", `{"model":"r1","messages":[]}`, auth); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected disabled key rejected, got %d", rec.Code)
	}
	if rec := do(http.MethodPatch, idPath, `{"name":"renamed"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected rename rejected, got %d", rec.Code)
	}
	if rec := do(http.MethodPatch, "/api/gateway/keys/legacy", `{"disabled":true}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected legacy patch rejected, got %d", rec.Code)
	}

	if rec := do(http.MethodDelete, idPath, "", nil); rec.Code != http.StatusOK {
		t.Fatalf("delete failed %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, idPath, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second delete, got %d", rec.Code)
	}
	rec = do(http.MethodGet, "/api/gateway/keys", "", nil)
	if strings.Contains(rec.Body.String(), "pkm-app") {
		t.Fatalf("deleted key still listed: %s", rec.Body.String())
	}
}

func TestRotateClientKeyAndLedgerUsage(t *testing.T) {
	beh := &mockUpstreamBehavior{}
	srv, gdb := setupTestServer(t, beh)
	if err := gdb.AutoMigrate(&models.ClientKey{}, &models.UsageRecord{}, &models.SpendCap{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_ = routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "r1", TargetProvider: "amd", TargetModel: "amd/r1", Priority: 0, IsActive: true,
	})
	rtr := chi.NewRouter()
	rtr.Get("/api/gateway/keys", srv.HandleListClientKeys)
	rtr.Post("/api/gateway/keys", srv.HandleCreateClientKey)
	rtr.Post("/api/gateway/keys/{id}/rotate", srv.HandleRotateClientKey)
	rtr.Delete("/api/gateway/keys/{id}", srv.HandleDeleteClientKey)
	rtr.With(middleware.APIKeyAuth(gdb)).Post("/v1/chat/completions", srv.HandleOpenAIChat)
	do := func(method, path, body, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		rtr.ServeHTTP(rec, req)
		return rec
	}
	type issued struct {
		Key    adminClientKeyDTO `json:"key"`
		APIKey string            `json:"api_key"`
	}

	rec := do(http.MethodPost, "/api/gateway/keys", `{"name":"pkm-app","allowed_models":["r1"]}`, "")
	var created issued
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &created) != nil {
		t.Fatalf("create failed %d: %s", rec.Code, rec.Body.String())
	}
	_ = do(http.MethodPost, "/api/gateway/keys", `{"name":"idle"}`, "")

	// Ledger rows: two calls by pkm-app inside the window (one failed), one older than seven days.
	now := time.Now()
	gdb.Create(&[]models.UsageRecord{
		{TS: now.Add(-time.Hour).UnixMilli(), CallerName: "pkm-app", Status: 200, InputTokens: 10, OutputTokens: 5},
		{TS: now.Add(-2 * time.Hour).UnixMilli(), CallerName: "pkm-app", Status: 502, Error: "upstream"},
		{TS: now.Add(-8 * 24 * time.Hour).UnixMilli(), CallerName: "pkm-app", Status: 200},
	})
	rec = do(http.MethodGet, "/api/gateway/keys", "", "")
	var listed struct {
		Keys []adminClientKeyDTO `json:"keys"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	byName := map[string]adminClientKeyDTO{}
	for _, k := range listed.Keys {
		byName[k.Name] = k
	}
	pkm, idle := byName["pkm-app"], byName["idle"]
	if pkm.Usage == nil || pkm.Usage.Calls != 2 || pkm.Usage.Errors != 1 || pkm.Usage.Tokens != 15 || pkm.LastUsedAt == "" {
		t.Fatalf("expected seven-day ledger usage for pkm-app, got %s", rec.Body.String())
	}
	if idle.Usage == nil || idle.Usage.Calls != 0 || idle.LastUsedAt != "" {
		t.Fatalf("expected an unused key to report no calls and no last use, got %+v", idle)
	}

	// Rotate: same id, name and allowlist; the old secret stops working, the new one works.
	rec = do(http.MethodPost, "/api/gateway/keys/pkm-app/rotate", "", "")
	var rotated issued
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rotated) != nil {
		t.Fatalf("rotate failed %d: %s", rec.Code, rec.Body.String())
	}
	if rotated.APIKey == created.APIKey || !strings.HasPrefix(rotated.APIKey, clientkey.KeyPrefix) ||
		rotated.Key.ID != created.Key.ID || strings.Join(rotated.Key.AllowedModels, ",") != "r1" ||
		rotated.Key.MaskedKey == created.Key.MaskedKey {
		t.Fatalf("unexpected rotate response %s", rec.Body.String())
	}
	chat := `{"model":"r1","messages":[{"role":"user","content":"hi"}]}`
	if rec := do(http.MethodPost, "/v1/chat/completions", chat, created.APIKey); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old secret must stop working after rotate, got %d", rec.Code)
	}
	if rec := do(http.MethodPost, "/v1/chat/completions", chat, rotated.APIKey); rec.Code != http.StatusOK {
		t.Fatalf("new secret must work, got %d: %s", rec.Code, rec.Body.String())
	}
	for _, ref := range []string{"legacy", "0", "missing"} {
		want := http.StatusBadRequest
		if ref == "missing" {
			want = http.StatusNotFound
		}
		if rec := do(http.MethodPost, "/api/gateway/keys/"+ref+"/rotate", "", ""); rec.Code != want {
			t.Fatalf("rotate %s: expected %d, got %d", ref, want, rec.Code)
		}
	}

	// Deleting a key drops its spend caps so a later key with the same name starts uncapped.
	gdb.Create(&models.SpendCap{Subject: "caller:pkm-app", Period: "day", USD: 1})
	gdb.Create(&models.SpendCap{Subject: "caller:idle", Period: "day", USD: 1})
	if rec := do(http.MethodDelete, "/api/gateway/keys/pkm-app", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("delete failed %d: %s", rec.Code, rec.Body.String())
	}
	var caps []models.SpendCap
	gdb.Order("subject").Find(&caps)
	if len(caps) != 1 || caps[0].Subject != "caller:idle" {
		t.Fatalf("expected only the idle key's cap to remain, got %+v", caps)
	}
}
