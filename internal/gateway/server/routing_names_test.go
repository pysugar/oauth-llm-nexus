package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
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
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Config.Members) != 2 || len(got.Config.Excludes) != 1 || len(got.Trace) != 2 || got.Trace[0].StageName == "" || got.Rev != rev[1:17] || len(got.Plan.Candidates) != 2 || got.Plan.Candidates[0].Effort != "low" {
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
	if err := db.SetModelPolicy(g, "alias/y", "rotate"); err != nil {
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
