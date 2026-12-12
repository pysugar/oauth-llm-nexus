package server

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

func shadowServer(t *testing.T, on bool) *Server {
	t.Helper()
	if on {
		t.Setenv("NEXUS_ROUTING_SHADOW", "1")
	} else {
		t.Setenv("NEXUS_ROUTING_SHADOW", "")
	}
	s := setupStreamServer(t, okScript, okScript, nil)
	sql, _ := s.DB.DB()
	t.Cleanup(func() { sql.Close() })
	s.Compiler.Rebuild()
	return s
}
func assertShadow(t *testing.T, s *Server, kind, result string, n int) {
	t.Helper()
	w := httptest.NewRecorder()
	s.PrometheusHandler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	want := fmt.Sprintf("nexus_route_shadow_total{kind=%q,result=%q} %d\n", kind, result, n)
	if !strings.Contains(w.Body.String(), want) {
		t.Fatalf("missing %s", want)
	}
}
func TestShadowPreservesExecution(t *testing.T) {
	type result struct {
		body  string
		hosts []string
		state map[string]router.CooldownInfo
	}
	var baseline result
	for _, on := range []bool{false, true} {
		t.Run(fmt.Sprint(on), func(t *testing.T) {
			s := shadowServer(t, on)
			if err := db.SetModelPolicy(s.DB, "m", "rotate"); err != nil {
				t.Fatal(err)
			}
			s.Compiler.Rebuild()
			now := time.Unix(100000, 0)
			cd := router.NewCooldownWithClock(func() time.Time { return now })
			s.Cooldown, s.Router.Cooldown = cd, cd
			var got result
			client := s.Registry.HTTPClient()
			base := client.Transport
			client.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
				got.hosts = append(got.hosts, r.URL.Host)
				return base.RoundTrip(r)
			})
			for range 2 {
				w := chatCall(s, true)
				if w.Code != 200 {
					t.Fatal(w.Code)
				}
				got.body += w.Body.String()
			}
			cd.MarkFailure("a", 403, "denied")
			w := chatCall(s, true)
			got.body += w.Body.String()
			got.state = cd.Snapshot()
			if w.Code != 200 || strings.Join(got.hosts, ",") != "a.test,b.test,b.test" {
				t.Fatal(got.hosts, w.Code)
			}
			if !on {
				baseline = got
				return
			}
			if got.body != baseline.body || !slices.Equal(got.hosts, baseline.hosts) || !maps.Equal(got.state, baseline.state) {
				t.Fatal("shadow altered execution")
			}
			assertShadow(t, s, "chat", "match", 3)
		})
	}
}
func TestShadowProbeQuota(t *testing.T) {
	s := shadowServer(t, true)
	now := time.Now()
	cd := router.NewCooldownWithClock(func() time.Time { return now })
	s.Cooldown, s.Router.Cooldown = cd, cd
	for _, id := range []string{"a", "b"} {
		cd.MarkFailure(id, 429, "busy")
	}
	now = now.Add(16 * time.Second)
	client := s.Registry.HTTPClient()
	base := client.Transport
	var hosts []string
	client.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		a, _ := cd.PeekProbe("a")
		b, _ := cd.PeekProbe("b")
		if a || !b {
			t.Errorf("unexpected probe slots a=%t b=%t", a, b)
		}
		return base.RoundTrip(r)
	})
	if w := chatCall(s, true); w.Code != 200 || strings.Join(hosts, ",") != "a.test" {
		t.Fatal(w.Code, hosts)
	}
	assertShadow(t, s, "chat", "match", 1)
}
func TestShadowSkipAndRecovery(t *testing.T) {
	s := shadowServer(t, true)
	r, ci := withCall(httptest.NewRequest("POST", "/", nil), "chat", ir.ProtoOpenAIChat)
	start := func(name string) *shadowCheck { return s.beginShadow(r, provider.Chat, name, nil, nil, "") }
	start("unknown").finish(r, nil, nil)
	ci.catalogWait = time.Millisecond
	start("m").finish(r, nil, nil)
	ci.catalogWait = 0
	assertShadow(t, s, "chat", "skipped_wait", 2)
	forced := r.WithContext(context.WithValue(r.Context(), probeTargetKey{}, &modelTestPlan{}))
	s.beginShadow(forced, provider.Chat, "m", nil, nil, "")
	assertShadow(t, s, "chat", "skipped_forced", 1)
	check := start("m")
	s.Registry.Catalog().SetStaticModels(s.Registry.List())
	check.finish(r, nil, nil)
	start("m")
	assertShadow(t, s, "chat", "skipped_stale_table", 2)
	s.Compiler.Rebuild()
	check = start("m")
	db.RefreshModelRouteCache(s.DB)
	check.finish(r, nil, nil)
	assertShadow(t, s, "chat", "skipped_stale_table", 3)
	s.Compiler.Rebuild()
	start("m").finish(r, nil, ir.NewError(400, "different", ""))
	assertShadow(t, s, "chat", "mismatch", 1)
	s.Compiler = nil
	if w := chatCall(s, true); w.Code != 200 {
		t.Fatal(w.Code)
	}
	assertShadow(t, s, "chat", "mismatch", 2)
	s.shadowEnabled = false
	if w := chatCall(s, true); w.Code != 200 {
		t.Fatal(w.Code)
	}
	assertShadow(t, s, "chat", "mismatch", 2)
}

func TestShadowRequestKinds(t *testing.T) {
	s := shadowServer(t, true)
	if err := s.DB.AutoMigrate(&models.ModelTag{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, body string
		handle     http.HandlerFunc
	}{
		{"/v1/chat/completions", plainBody, s.HandleOpenAIChat},
		{"/v1/responses", `{"model":"m","input":"hi"}`, s.HandleOpenAIResponses},
		{"/v1/messages", `{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"hello"}]}`, s.HandleAnthropicMessages},
		{"/v1beta/models/m:generateContent", `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, s.HandleGeminiModels},
		{"/v1/embeddings", `{"model":"m","input":"hi"}`, s.HandleOpenAIEmbeddings},
		{"/v1/rerank", `{"model":"m","query":"hi","documents":["test"]}`, s.HandleRerank},
		{"/v1/policies/text-chat/chat/completions", plainBody, s.HandleTextChat},
	} {
		req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		req = req.WithContext(clientkey.WithCaller(req.Context(), &clientkey.Caller{AllowedModels: []string{"other"}}))
		w := httptest.NewRecorder()
		tc.handle(w, req)
		if w.Code != 403 {
			t.Errorf("%s returned %d", tc.path, w.Code)
		}
	}
	assertShadow(t, s, "chat", "match", 4)
	for _, kind := range []string{"text_chat", "embedding", "rerank"} {
		assertShadow(t, s, kind, "match", 1)
	}
}
