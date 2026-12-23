package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func nameRouter(s *Server) http.Handler {
	h := chi.NewRouter()
	h.Get("/routing/names", s.HandleRoutingNames)
	h.HandleFunc("/routing/names/*", s.HandleRoutingName)
	return h
}
func nameCall(t *testing.T, h http.Handler, method, path, etag, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/routing/names"+path, strings.NewReader(body))
	if etag != "" {
		req.Header.Set("If-Match", etag)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s %s: want %d got %d %s", method, path, status, w.Code, w.Body.String())
	}
	return w
}

func TestRoutingNameRevisionAndSlashes(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	h := nameRouter(s)
	const path = "/alias%2Fy"
	const doc = `{"strategy":"failover","discovery":"auto","members":[{"provider":"openai","model":"gpt-6-luna","reasoning_effort":"low"},{"provider":"amd","model":"demo"}],"excludes":["deepseek"]}`
	empty := nameCall(t, h, "GET", path, "", "", 404).Header().Get("ETag")
	if len(empty) != 18 {
		t.Fatal(empty)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		nameCall(t, h, method, path, "", doc, 428)
	}
	w := nameCall(t, h, "PUT", path, empty, doc, 200)
	rev := w.Header().Get("ETag")
	if rev == empty || len(rev) != 18 {
		t.Fatal(rev)
	}
	var got struct {
		Config nameConfig
		Rev    string
		Trace  []struct {
			StageName string `json:"stage_name"`
		}
		Plan struct {
			Candidates []struct{ Provider, Effort string }
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Config.Members) != 2 || len(got.Config.Excludes) != 1 || len(got.Trace) != 4 || got.Trace[0].StageName != "health" || got.Trace[2].StageName != "strategy" || got.Rev != rev[1:17] || len(got.Plan.Candidates) != 2 || got.Plan.Candidates[0].Effort != "low" {
		t.Fatal(w.Body.String())
	}
	if raw := nameCall(t, h, "GET", "/alias/y", "", "", 200); raw.Header().Get("ETag") != rev {
		t.Fatal("slash mismatch")
	}
	for _, method := range []string{"PUT", "DELETE"} {
		nameCall(t, h, method, path, empty, doc, 412)
	}
	for _, view := range []string{"", "auto", "multi", "aliases", "problems"} {
		res := nameCall(t, h, "GET", "?view="+view+"&q=ALIAS%2Fy", "", "", 200)
		if strings.Contains(res.Body.String(), "alias/y") != (view != "aliases" && view != "problems") {
			t.Fatal(view, res.Body.String())
		}
	}
	if err := routingtest.Policy(g, "alias/y", "rotate"); err != nil {
		t.Fatal(err)
	}
	nameCall(t, h, "DELETE", path, rev, "", 412)
	rev = nameCall(t, h, "GET", path, "", "", 200).Header().Get("ETag")
	if cfg := s.Compiler.Latest().Bindings("alias/y"); cfg.Discovery == nil || *cfg.Discovery != "auto" {
		t.Fatal("policy write lost discovery")
	}
	w = nameCall(t, h, "PUT", path, rev, `{"strategy":"failover","discovery":"manual","members":[]}`, 200)
	if !strings.Contains(nameCall(t, h, "GET", "?view=problems", "", "", 200).Body.String(), "empty_manual") {
		t.Fatal("missing problem")
	}
	nameCall(t, h, "DELETE", path, w.Header().Get("ETag"), "", 204)
	if nameCall(t, h, "GET", path, "", "", 404).Header().Get("ETag") != empty {
		t.Fatal("wrong empty revision")
	}
	var n int64
	for _, model := range []any{&models.ModelRoute{}, &models.ModelPolicy{}} {
		if err := g.Model(model).Where("client_model = ?", "alias/y").Count(&n).Error; err != nil || n != 0 {
			t.Fatal(n, err)
		}
	}
}

func TestRoutingNameValidation(t *testing.T) {
	s, _ := setupTestServer(t, &mockUpstreamBehavior{})
	h := nameRouter(s)
	etag := nameCall(t, h, "GET", "/new", "", "", 404).Header().Get("ETag")
	for _, field := range []string{
		`"discovery":"invalid"`, `"members":[{"provider":"missing","model":"x"}]`, `"members":[{"provider":"amd","model":" "}]`,
		`"members":[{"provider":"amd","model":"x"},{"provider":"AMD","model":"x"}]`,
		`"excludes":["amd","amd"]`, `"excludes":["missing"]`,
		`"members":[{"provider":"openai","model":"gpt-6-luna","reasoning_effort":"bogus"}]`,
		`"members":[{"provider":"amd","model":"other","reasoning_effort":"low"}]`,
	} {
		nameCall(t, h, "PUT", "/new", etag, fmt.Sprintf(`{"strategy":"rotate",%s}`, field), 422)
	}
	nameCall(t, h, "PUT", "/new", etag, `{"strategy":"invalid"}`, 422)
	nameCall(t, h, "PUT", "/new", etag, `{"strategy":"rotate","unexpected":1}`, 400)
	nameCall(t, h, "GET", "/new", "", "", 404)
}

func TestRoutingNameConcurrentIfMatch(t *testing.T) {
	s, _ := setupTestServer(t, &mockUpstreamBehavior{})
	h := nameRouter(s)
	tag := nameCall(t, h, "GET", "/concurrent", "", "", 404).Header().Get("ETag")
	results := make(chan int, 2)
	for _, strategy := range []string{"rotate", "pinned"} {
		go func() {
			req := httptest.NewRequest("PUT", "/routing/names/concurrent", strings.NewReader(fmt.Sprintf(`{"strategy":%q}`, strategy)))
			req.Header.Set("If-Match", tag)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			results <- w.Code
		}()
	}
	a, b := <-results, <-results
	if min(a, b) != 200 || max(a, b) != 412 {
		t.Fatal(a, b)
	}
}

func TestRoutingSimilarAndAllSearch(t *testing.T) {
	_, g := setupTestServer(t, &mockUpstreamBehavior{})
	names := []string{"x", "openai/X", "vendor/x:free"}
	for i := range 60 {
		names = append(names, fmt.Sprintf("demo-%02d", i))
	}
	a := &provider.Provider{ID: "one", Enabled: true, NoKey: true, StaticModels: names, Endpoints: provider.Endpoints{OpenAIChat: "https://fixture.invalid"}}
	b := &provider.Provider{ID: "two", Enabled: false, StaticModels: []string{"x"}}
	s := New(provider.NewRegistryWithProviders(nil, a, b), g, nil)
	h := nameRouter(s)
	// The full list is never cut short, and a search matches the name or its provider.
	for q, want := range map[string]int{"": 63, "DEMO": 60, "x": 3, "ONE": 63, "two": 1} {
		w := nameCall(t, h, "GET", "?view=all&q="+q, "", "", 200)
		var list struct{ Names []nameSummary }
		if json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Names) != want {
			t.Fatal(q, len(list.Names), w.Body.String())
		}
		for _, row := range list.Names {
			if want := map[bool]string{true: "one,two", false: "one"}[row.Name == "x"]; strings.Join(row.Providers, ",") != want {
				t.Fatal(row.Name, row.Providers)
			}
		}
	}
	w := nameCall(t, h, "GET", "/x", "", "", 200)
	var doc struct {
		Similar []struct{ Provider, Upstream string }
	}
	if json.Unmarshal(w.Body.Bytes(), &doc) != nil || len(doc.Similar) != 1 || doc.Similar[0].Upstream != "openai/X" || doc.Similar[0].Provider != "one" {
		t.Fatal(w.Body.String())
	}
}
func TestRoutingMemberExclusionConflict(t *testing.T) {
	s, _ := setupTestServer(t, &mockUpstreamBehavior{})
	h := nameRouter(s)
	tag := nameCall(t, h, "GET", "/sample", "", "", 404).Header().Get("ETag")
	nameCall(t, h, "PUT", "/sample", tag, `{"strategy":"rotate","members":[{"provider":"amd","model":"x"}],"excludes":["AMD"]}`, 422)
}
func TestRoutingCleanupRemovesStaleRoles(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	for _, row := range []models.ModelRoute{{ClientModel: "a", TargetProvider: "gone", TargetModel: "x"}, {ClientModel: "a", TargetProvider: "gone", Role: "exclude"}, {ClientModel: "a", TargetProvider: "amd", Role: "exclude"}} {
		if err := g.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	var result struct {
		Deleted int
		Names   map[string]int
	}
	w := httptest.NewRecorder()
	s.HandleCleanupRoutes(w, httptest.NewRequest("POST", "/api/gateway/routing/cleanup", nil))
	if code := w.Code; code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Deleted != 2 || result.Names["a"] != 2 || !s.Compiler.Latest().Bindings("a").Excludes["amd"] {
		t.Fatal(code, result)
	}
}
