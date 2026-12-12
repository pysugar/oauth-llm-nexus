package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/server"
	"gorm.io/gorm"
)

func TestLegacyKeyLifecycle(t *testing.T) {
	t.Setenv("NEXUS_ADMIN_PASSWORD", "fixture-admin-password")
	t.Setenv("NEXUS_MASK_SENSITIVE", "")
	t.Chdir(t.TempDir())
	reg := provider.NewRegistryWithProviders(http.DefaultClient)
	open := func() (*gorm.DB, http.Handler) {
		t.Helper()
		database, err := db.InitDB("nexus.db")
		if err != nil {
			t.Fatal(err)
		}
		conn, err := database.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return database, newHTTPHandler(server.New(reg, database, nil))
	}
	database, handler := open()
	call := func(method, path, key string, admin bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, nil)
		if admin {
			req.SetBasicAuth("admin", "fixture-admin-password")
		} else if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got status %d, want %d", method, path, rec.Code, want)
		}
		return rec
	}
	const list = "/v1/models"
	const legacy = "/api/config/apikey"
	old := db.GetAPIKey(database)
	call(http.MethodGet, list, old, false, http.StatusOK)
	call(http.MethodPost, legacy+"/regenerate", old, false, http.StatusUnauthorized)
	call(http.MethodDelete, legacy, old, false, http.StatusUnauthorized)
	rec := call(http.MethodPost, legacy+"/regenerate", "", true, http.StatusOK)
	var rotated struct {
		Key string `json:"api_key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rotated); err != nil || rotated.Key == "" || rotated.Key == old {
		t.Fatal("rotation did not issue a new key")
	}
	call(http.MethodGet, list, old, false, http.StatusUnauthorized)
	call(http.MethodGet, list, rotated.Key, false, http.StatusOK)
	call(http.MethodDelete, legacy, "", true, http.StatusNoContent)
	call(http.MethodDelete, legacy, "", true, http.StatusNoContent)
	call(http.MethodGet, list, rotated.Key, false, http.StatusUnauthorized)
	call(http.MethodGet, list, "", false, http.StatusUnauthorized)

	database, handler = open()
	call(http.MethodGet, list, rotated.Key, false, http.StatusUnauthorized)
	call(http.MethodGet, list, "", false, http.StatusUnauthorized)
	_, named, err := clientkey.Create(database, clientkey.Spec{Name: "fixture-client"})
	if err != nil {
		t.Fatal(err)
	}
	call(http.MethodGet, list, named, false, http.StatusOK)
}

func TestRegisteredProviderHTTPBoundary(t *testing.T) {
	t.Setenv("NEXUS_ADMIN_PASSWORD", "")
	t.Setenv("HOST", "127.0.0.1")
	t.Chdir(t.TempDir())
	if err := os.Mkdir("config", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("config/model_routes.yaml", []byte("routes:\n- {client: seeded, provider: gemini, target: sample}\n- {client: retired-seed, provider: google, target: sample}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var generations, auxiliary atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "mock-provider-key" || r.URL.Query().Has("key") {
			t.Error("unexpected upstream authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1beta/models":
			io.WriteString(w, `{"models":[{"name":"models/sample","supportedGenerationMethods":["generateContent"]},{"name":"models/embedding-sample","supportedGenerationMethods":["embedContent"]}]}`)
		case "/v1beta/models/sample:generateContent", "/v1beta/models/sample:streamGenerateContent":
			generations.Add(1)
			payload := `{"candidates":[{"content":{"role":"model","parts":[{"text":"registered reply"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":2}}`
			if strings.HasSuffix(r.URL.Path, ":streamGenerateContent") {
				w.Header().Set("Content-Type", "text/event-stream")
				payload = "data: " + payload + "\n\n"
			}
			io.WriteString(w, payload)
		case "/v1beta/models/sample:countTokens", "/v1beta/models/embedding-sample:embedContent", "/v1beta/models/embedding-sample":
			auxiliary.Add(1)
			io.WriteString(w, `{"totalTokens":3,"name":"models/embedding-sample"}`)
		default:
			t.Errorf("unexpected upstream path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer up.Close()
	gem := &provider.Provider{ID: "gemini", Enabled: true, Endpoints: provider.Endpoints{Gemini: up.URL + "/v1beta"}, Native: []ir.Protocol{ir.ProtoGemini}, Prefer: ir.ProtoGemini, AuthMode: "x-goog-api-key", Keys: provider.NewKeyRing(false, "mock-provider-key")}
	reg := provider.NewRegistryWithProviders(up.Client(), gem)
	db.SetProviderRegistry(reg)
	t.Cleanup(func() { db.SetProviderRegistry(nil) })

	fresh, err := db.InitDB("fresh.db")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := db.LoadRoutingConfig(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Migrator().HasTable(&models.Account{}) || len(cfg["retired-seed"].Candidates) > 0 || len(cfg["seeded"].Candidates) != 1 {
		t.Fatal("fresh installation seeded an account table or incorrect bindings")
	}

	path := filepath.Join(t.TempDir(), "previous.db")
	old, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}); err != nil {
		t.Fatal(err)
	}
	if err := old.Create(&models.Account{ID: "fixture", Provider: "google", IsActive: true}).Error; err != nil {
		t.Fatal(err)
	}
	for _, rt := range []models.ModelRoute{
		{ClientModel: "orphan", TargetProvider: "google", TargetModel: "retired", IsActive: true},
		{ClientModel: "mixed", TargetProvider: "codex", TargetModel: "retired", IsActive: true},
		{ClientModel: "mixed", TargetProvider: "gemini", TargetModel: "sample", Priority: 1, IsActive: true},
	} {
		if err := old.Create(&rt).Error; err != nil {
			t.Fatal(err)
		}
	}
	database, err := db.InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	gw := server.New(reg, database, nil)
	if _, err := reg.Catalog().Refresh(t.Context(), gem); err != nil {
		t.Fatal(err)
	}
	handler := newHTTPHandler(gw)
	key := db.GetAPIKey(database)
	call := func(method, path, body, forced string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "127.0.0.1"
		r.Header.Set("Authorization", "Bearer "+key)
		if method != http.MethodGet {
			r.Header.Set("Content-Type", "application/json")
		}
		if forced != "" {
			r.Header.Set("X-Nexus-Provider", forced)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d (%s)", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	checkLists := func(wantMixed bool) {
		t.Helper()
		for _, path := range []string{"/v1/models", "/anthropic/v1/models", "/v1beta/models", "/api/models"} {
			raw := call("GET", path, "", "", 200).Body.String()
			if strings.Contains(raw, "orphan") || strings.Contains(raw, "mixed") != wantMixed {
				t.Errorf("unexpected listing for %s: %s", path, raw)
			}
		}
	}

	if loc := call("GET", "/", "", "", 302).Header().Get("Location"); loc != "/ui" {
		t.Fatalf("console redirect: %s", loc)
	}
	for _, path := range []string{"/ui", "/ui/app.js"} {
		if call("HEAD", path, "", "", 200).Header().Get("ETag") == "" {
			t.Fatalf("HEAD %s has no ETag", path)
		}
	}
	for _, path := range []string{"/auth/google/login", "/auth/google/callback", "/genai/v1beta/models", "/api/accounts", "/api/discovery/scan", "/v1/codex/quota"} {
		call("GET", path, "", "", 404)
	}
	providers := call("GET", "/api/providers", "", "", 200).Body.String()
	if !strings.Contains(providers, `"id":"gemini"`) || !strings.Contains(providers, `"runtime_enabled":true`) || strings.Contains(providers, `"id":"google"`) {
		t.Fatal("unexpected provider discovery")
	}
	allowed := call("GET", "/api/providers/allowed?client_model=mixed", "", "", 200).Body.String()
	if !strings.Contains(allowed, `["gemini"]`) {
		t.Fatal("switch target differs from registry")
	}
	checkLists(true)
	view := call("GET", "/api/gateway/models/orphan", "", "", 200).Body.String()
	if !strings.Contains(view, `"unregistered":true`) || !strings.Contains(view, `"provider":"google"`) {
		t.Fatal("orphan binding missing from admin view")
	}
	call("GET", "/v1beta/models/orphan", "", "", 404)
	call("GET", "/v1beta/models/mixed", "", "", 200)
	call("POST", "/api/gateway/select", `{"client_model":"mixed","provider":"google","strategy":"pinned"}`, "", 404)
	call("POST", "/api/gateway/models/mixed/failover", `{"providers":["gemini","codex"],"strategy":"pinned"}`, "", 404)
	call("POST", "/api/gateway/models/orphan/failover", `{"providers":["gemini"],"strategy":"pinned"}`, "", 422)
	if gw.Compiler.Latest().Bindings("mixed").Strategy != models.StrategyFailover || gw.Compiler.Latest().Bindings("orphan").Strategy != models.StrategyFailover {
		t.Fatal("rejected selection changed routing policy")
	}

	for _, tc := range []struct{ path, body string }{
		{"/v1/chat/completions", `{"model":"%s","messages":[{"role":"user","content":"hello"}]}`},
		{"/v1/responses", `{"model":"%s","input":"hello"}`},
		{"/anthropic/v1/messages", `{"model":"%s","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`},
		{"/v1beta/models/%s:generateContent", `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`},
	} {
		post := func(model, forced string, want int) *httptest.ResponseRecorder {
			t.Helper()
			return call("POST", strings.ReplaceAll(tc.path, "%s", model), strings.ReplaceAll(tc.body, "%s", model), forced, want)
		}
		rec := post("mixed", "", 200)
		if rec.Header().Get("X-Nexus-Provider") != "gemini" || !strings.Contains(rec.Body.String(), "registered reply") {
			t.Fatalf("incorrect result via %s", tc.path)
		}
		post("mixed", "google", 404)
		post("absent", "", 404)
		post("orphan", "", 503)
		off, on := false, true
		if _, err := reg.Catalog().ApplyProviderPatch(gem, provider.RuntimePatchOptions{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		post("sample", "gemini", 503)
		if _, err := reg.Catalog().ApplyProviderPatch(gem, provider.RuntimePatchOptions{Enabled: &on}); err != nil {
			t.Fatal(err)
		}
	}
	if generations.Load() != 4 {
		t.Fatalf("unexpected generation count %d", generations.Load())
	}
	if err := db.SetModelPolicy(database, "mixed", models.StrategyPinned); err != nil {
		t.Fatal(err)
	}
	checkLists(false)
	call("POST", "/v1/chat/completions", `{"model":"mixed","messages":[{"role":"user","content":"hello"}]}`, "", 503)
	call("POST", "/api/gateway/select", `{"client_model":"mixed","provider":"gemini","strategy":"pinned","target_model":"sample"}`, "", 200)
	checkLists(true)
	if rows := gw.Compiler.Latest().Bindings("mixed").Candidates; len(rows) != 2 || rows[0].TargetProvider != "gemini" || rows[1].TargetProvider != "codex" {
		t.Fatalf("unexpected persisted bindings: %+v", rows)
	}
	call("POST", "/v1beta/models/sample:countTokens", "{}", "", 200)
	call("POST", "/v1beta/models/embedding-sample:embedContent", "{}", "", 200)
	call("GET", "/v1beta/models/embedding-sample", "", "", 200)
	call("PATCH", "/api/gateway/providers/gemini", `{"enabled":false}`, "", 200)
	if got := call("GET", "/api/providers", "", "", 200).Body.String(); !strings.Contains(got, `"runtime_enabled":false`) {
		t.Fatal("listing retained stale provider state")
	}
	checkLists(false)
	call("POST", "/v1beta/models/sample:countTokens", "{}", "", 503)
	call("POST", "/v1beta/models/embedding-sample:embedContent", "{}", "", 503)
	call("POST", "/api/gateway/select", `{"client_model":"mixed","provider":"gemini"}`, "", 503)
	call("POST", "/gemini/v1beta/models/sample:generateContent", "{}", "", 503)
	if auxiliary.Load() != 3 || generations.Load() != 4 {
		t.Fatal("unavailable routes contacted the upstream")
	}
}

func TestRoutingInputsAdminBoundary(t *testing.T) {
	p := &provider.Provider{ID: "sample", Enabled: true, Keys: provider.NewKeyRing(false, "private-value"), StaticHeaders: map[string]string{"sensitive": "private-value"}, Endpoints: provider.Endpoints{OpenAIChat: "https://private.invalid"}, StaticModels: []string{"example-model"}}
	database, err := db.InitDB(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := database.DB()
	defer conn.Close()
	srv := server.New(provider.NewRegistryWithProviders(nil, p), database, nil)
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("NEXUS_ADMIN_HOSTS", "")
	for _, tc := range []struct {
		password, host string
		auth           bool
		want           int
	}{
		{"", "127.0.0.1", false, http.StatusOK},
		{"", "untrusted.invalid", false, http.StatusForbidden},
		{"admin-test", "127.0.0.1", false, http.StatusUnauthorized},
		{"admin-test", "127.0.0.1", true, http.StatusOK},
	} {
		t.Setenv("NEXUS_ADMIN_PASSWORD", tc.password)
		r := httptest.NewRequest("GET", "http://"+tc.host+"/api/gateway/routing/inputs", nil)
		if tc.auth {
			r.SetBasicAuth("admin", tc.password)
		}
		w := httptest.NewRecorder()
		newHTTPHandler(srv).ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("host=%s protected=%t auth=%t: got %d, want %d", tc.host, tc.password != "", tc.auth, w.Code, tc.want)
		}
		if tc.want != http.StatusOK {
			continue
		}
		body := w.Body.String()
		if !strings.Contains(body, "example-model") || strings.Contains(body, "private") || strings.Contains(body, "sensitive") || strings.Contains(body, "://") {
			t.Fatal("unexpected diagnostic fields")
		}
	}
}
