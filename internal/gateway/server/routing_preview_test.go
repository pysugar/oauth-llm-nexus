package server

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

func TestRoutingPreviewIsReadOnly(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	if err := g.AutoMigrate(&models.ClientKey{}, &models.ModelTag{}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"openai", "amd"} {
		if err := routingtest.Member(g, &models.ModelRoute{ClientModel: "example", TargetModel: "gpt-6-luna", TargetProvider: id, Priority: i}); err != nil {
			t.Fatal(err)
		}
	}
	if err := routingtest.Policy(g, "example", "rotate"); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	s.Cooldown = router.NewCooldownWithClock(func() time.Time { return now })
	s.observeRouting("session", "example", "amd", ir.Usage{CacheReadTokens: 2000})
	saved := maps.Clone(s.routing.affinity.entries)
	rotate := s.orderDependencies().Rotate
	rotate("example", false)
	count := rotate("example", true)
	preview := func(extra string) string {
		w := httptest.NewRecorder()
		s.HandleRoutingPreview(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"example"`+extra+"}")))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if res := preview(`,"protocol":"responses","key_id":null,"stream":true,"tools":true,"images":true,"input_tokens":1000`); !strings.Contains(res, `"stage_name"`) || strings.Contains(res, "https://") || strings.Contains(res, "key-bad") {
		t.Fatal(res)
	}
	for _, full := range []bool{false, true} {
		row, _, err := clientkey.Create(g, clientkey.Spec{Name: fmt.Sprint("preview-", full), AllowedModels: []string{"other"}, FullChatCatalog: full})
		if err != nil {
			t.Fatal(err)
		}
		key := fmt.Sprintf(`,"key_id":%d`, row.ID)
		if !strings.Contains(preview(key), "forbidden_by_key_policy") {
			t.Fatal("model grant ignored")
		}
		if got := preview(key + `,"text_chat":true`); strings.Contains(got, "forbidden_by_key_policy") == full {
			t.Fatal(got)
		}
	}
	for _, id := range []string{"openai", "amd"} {
		s.Cooldown.MarkFailure(id, 429, "retry")
	}
	now = now.Add(16 * time.Second)
	before := s.Cooldown.Snapshot()
	if res := preview(""); !strings.Contains(res, `"reason":"probe"`) {
		t.Fatal(res)
	}
	for _, id := range []string{"openai", "amd"} {
		if ok, _ := s.Cooldown.PeekProbe(id); !ok {
			t.Fatal("probe spent", id)
		}
	}
	if !maps.Equal(before, s.Cooldown.Snapshot()) || count != rotate("example", true) || !maps.Equal(saved, s.routing.affinity.entries) {
		t.Fatal("preview mutated routing state")
	}
}

func TestRoutingCatalogRedactsUpstreamFailures(t *testing.T) {
	client := &http.Client{Transport: rtFunc(func(*http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.WriteHeader(401)
		w.WriteString("https://upstream.invalid/secret?key=fake-secret")
		return w.Result(), nil
	})}
	p := &provider.Provider{ID: "test", Enabled: true, Keys: provider.NewKeyRing(false, "fake-secret"), Endpoints: provider.Endpoints{OpenAIChat: "https://upstream.invalid/v1"}}
	reg := provider.NewRegistryWithProviders(client, p)
	s := New(reg, nil, nil)
	if _, err := reg.Catalog().RefreshNow(t.Context(), p, "admin"); err == nil {
		t.Fatal("expected failure")
	}
	w := httptest.NewRecorder()
	s.HandleRoutingCatalog(w, httptest.NewRequest("GET", "/", nil))
	body := w.Body.String()
	if strings.Contains(body, "secret") || strings.Contains(body, "upstream.invalid") || strings.Contains(body, "://") || !strings.Contains(body, `"failures":1`) || !strings.Contains(body, `"state":"unavailable"`) || !strings.Contains(body, "HTTP 401") || strings.Contains(body, `"next_retry_at":null`) {
		t.Fatal(body)
	}
}
