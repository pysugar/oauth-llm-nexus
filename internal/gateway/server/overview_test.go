package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

type overviewAnswer struct {
	Issues []issue `json:"issues"`
	Days   struct {
		Total struct{ Requests, Errors int64 }
		Rows  []struct{ Requests int64 }
	} `json:"days"`
	Models   []struct{ Key string } `json:"models"`
	Backends []overviewBackend      `json:"backends"`
	Off      []overviewBackend      `json:"off"`
}

// overviewServer has two backends that list models and one without a key. alpha answers old-* with
// 410, busy with 429 and everything else normally.
func overviewServer(t *testing.T) *Server {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file:"+strings.ReplaceAll(t.Name(), "/", "_")+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{}, &models.ModelTag{}); err != nil {
		t.Fatal(err)
	}
	lists := map[string]string{
		"alpha.test": `{"data":[{"id":"old-1"},{"id":"old-2"},{"id":"new-3"},{"id":"busy"}]}`,
		"beta.test":  `{"data":[{"id":"b-1"}]}`,
	}
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		status, body := 200, lists[req.URL.Host]
		if req.Method == http.MethodPost {
			sent, _ := io.ReadAll(req.Body)
			body = `{"id":"c","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`
			switch {
			case strings.Contains(string(sent), `"old-`):
				status, body = 410, `{"error":"this model was retired on July 15, 2026. Try new-3. (ref: 1)"}`
			case strings.Contains(string(sent), `"busy"`):
				status, body = 429, `{"error":{"message":"slow down"}}`
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	var ps []*provider.Provider
	for _, id := range []string{"alpha", "beta", "spare"} {
		p := &provider.Provider{ID: id, Enabled: true, Timeout: 5 * time.Second, Native: []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
			Keys: provider.NewKeyRing(false, "sk-"+id+"-0123456789"), Endpoints: provider.Endpoints{OpenAIChat: "http://" + id + ".test/v1"}}
		if id == "spare" {
			p.Keys = provider.NewKeyRing(false)
		}
		ps = append(ps, p)
	}
	srv := New(provider.NewRegistryWithProviders(client, ps...), gdb, nil)
	recordRequests(t, srv)
	for _, p := range ps[:2] {
		if _, err := srv.Registry.Catalog().Refresh(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	return srv
}

func overview(t *testing.T, srv *Server) overviewAnswer {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.HandleOverview(rec, httptest.NewRequest(http.MethodGet, "/api/gateway/overview?tz=Asia/Shanghai", nil))
	var out overviewAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return out
}

// kinds sums up issues as "level kind subject".
func kinds(issues []issue) string {
	var out []string
	for _, is := range issues {
		subject := is.Provider + is.Name
		if is.Status != 0 {
			subject += fmt.Sprintf(" %d", is.Status)
		}
		if is.Problem != "" {
			subject += " " + is.Problem
		}
		if is.Cap != nil {
			subject = is.Cap.Subject
		}
		out = append(out, strings.TrimSpace(is.Level+" "+is.Kind+" "+subject))
	}
	return strings.Join(out, "; ")
}

func TestOverviewListsRetiredModelsAndCooldowns(t *testing.T) {
	srv := overviewServer(t)
	if got := overview(t, srv); len(got.Issues) != 0 || got.Issues == nil || len(got.Backends) != 2 || len(got.Off) != 1 || got.Off[0].State != "no_credentials" {
		t.Fatalf("a healthy gateway has no issues: %+v", got)
	}

	ask := func(model string) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
			strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"hi"}]}`)))
		srv.Cooldown.Clear("alpha")
	}
	ask("old-1")
	ask("old-1")
	if got := overview(t, srv); len(got.Issues) != 0 {
		t.Fatalf("two failures are not worth attention yet: %s", kinds(got.Issues))
	}
	ask("old-2") // one cause, counted over the backend's models
	srv.Cooldown.MarkFailure("beta", 503, "upstream is down")
	got := overview(t, srv)
	if kinds(got.Issues) != "err failures alpha 410; warn cooling beta" {
		t.Fatalf("issues: %s", kinds(got.Issues))
	}
	gone, cooling := got.Issues[0], got.Issues[1]
	if gone.Requests != 3 || len(gone.Models) != 2 || gone.Models[0].Model != "old-1" || gone.Models[0].Requests != 2 ||
		gone.Models[0].Replace != "new-3" || !gone.Models[0].Listed || !strings.HasPrefix(gone.Models[0].RequestID, "req_") {
		t.Fatalf("retired: %+v", gone)
	}
	if cooling.Detail != "upstream is down" || cooling.Seconds <= 0 || got.Backends[1].State != "cooling" {
		t.Fatalf("cooling: %+v %+v", cooling, got.Backends)
	}
	if got.Days.Total.Requests != 3 || got.Days.Total.Errors != 3 || len(got.Days.Rows) < 7 || len(got.Models) != 2 || got.Backends[0].Errors != 3 {
		t.Fatalf("week: %+v %+v %+v", got.Days, got.Models, got.Backends)
	}

	// Rerouting one name and hiding the other model settles it.
	if err := routingtest.Member(srv.DB, &models.ModelRoute{ClientModel: "old-1", TargetProvider: "alpha", TargetModel: "new-3", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	srv.DB.Create(&models.ModelTag{ProviderID: "alpha", ModelID: "old-2", Tag: chatHiddenTag})
	srv.invalidateChatTags()
	srv.Cooldown.Clear("beta")
	if got := overview(t, srv); len(got.Issues) != 0 {
		t.Fatalf("still listed: %s", kinds(got.Issues))
	}
}

func TestOverviewRules(t *testing.T) {
	now := time.Now().UnixMilli()
	fail := func(model string, status int, message string) models.UsageRecord {
		return models.UsageRecord{ClientModel: model, UpstreamModel: model, Provider: "alpha", Status: status, Error: message, TS: now}
	}
	times := func(n int, r models.UsageRecord) (out []models.UsageRecord) {
		for range n {
			out = append(out, r)
		}
		return out
	}
	ok := models.UsageRecord{ClientModel: "busy", UpstreamModel: "busy", Provider: "alpha", Status: 200, TS: now}
	old := fail("busy", 429, "slow down")
	old.TS -= (25 * time.Hour).Milliseconds()
	probe := fail("busy", 429, "slow down")
	probe.Test = true
	hide := func(s *Server) {
		rec := httptest.NewRecorder()
		s.HandlePutChatCatalogRules(rec, httptest.NewRequest(http.MethodPut, "/api/gateway/chat-catalog/rules", strings.NewReader(`{"hide":[{"pattern":"*","provider":"alpha"}]}`)))
		if rec.Code != 200 {
			t.Fatal(rec.Body)
		}
	}
	for name, c := range map[string]struct {
		calls []models.UsageRecord
		logs  func(i int) *models.RequestLog // of call i
		setup func(*Server)
		want  string
		check func([]issue) bool
	}{
		"failing now":           {calls: times(3, fail("busy", 429, "slow down")), want: "err failures alpha 429"},
		"answered since":        {calls: append(times(3, fail("busy", 429, "slow down")), ok), want: "warn failures alpha 429"},
		"paid for since":        {calls: append(times(3, fail("busy", 402, "no credit")), ok)},
		"long ago":              {calls: times(5, old)},
		"health checks":         {calls: times(5, probe)},
		"client left":           {calls: times(5, fail("busy", 499, "client canceled request"))},
		"statuses are separate": {calls: append(times(2, fail("busy", 429, "")), times(2, fail("busy", 500, "boom"))...)},
		"replacement fails too": {
			calls: append(times(2, fail("old-1", 410, "Use new-3 instead")), append(times(2, fail("old-2", 410, "Try new-3.")), times(3, fail("new-3", 402, "no credit"))...)...),
			want:  "err failures alpha 402; err failures alpha 410",
			check: func(is []issue) bool { return is[1].Models[0].Replace == "" }},
		"listed but not served to the account": {
			calls: append(times(3, fail("old-1", 404, "Function 'f-1': Not found for account 'a-1'")), fail("old-2", 404, "The model `old-2` does not exist")),
			want:  "err failures alpha 404",
			check: func(is []issue) bool { return is[0].Models[0].NoAccess && !is[0].Models[1].NoAccess }},
		"hidden by a chat catalog rule": {
			calls: append(times(3, fail("old-1", 410, "retired")), times(3, fail("busy", 429, "slow down"))...),
			setup: hide,
			want:  "err failures alpha 429",
			check: func(is []issue) bool { return !is[0].Models[0].Listed }},
		"an alias goes to a hidden model": {
			calls: times(3, models.UsageRecord{ClientModel: "assistant", UpstreamModel: "old-1", Provider: "alpha", Status: 410, TS: now}),
			setup: func(s *Server) {
				hide(s)
				if err := routingtest.Member(s.DB, &models.ModelRoute{ClientModel: "assistant", TargetProvider: "alpha", TargetModel: "old-1", IsActive: true}); err != nil {
					t.Fatal(err)
				}
			},
			want: "err failures alpha 410"},
		"another backend answered": {
			calls: times(3, models.UsageRecord{ClientModel: "assistant", UpstreamModel: "b-1", Provider: "beta", Status: 200, Attempts: 2, TS: now}),
			logs: func(int) *models.RequestLog {
				return &models.RequestLog{UpstreamTimings: []models.UpstreamTiming{{Provider: "alpha", Model: "busy", Status: 429, Error: "slow down"}, {Provider: "beta", Model: "b-1", Status: 200}}}
			},
			want: "warn failures alpha 429",
			check: func(is []issue) bool {
				return is[0].Recovered == 3 && is[0].Requests == 0 && is[0].Models[0].ClientModel == "assistant" && is[0].Models[0].RequestID != ""
			}},
		"content was lost": {
			calls: times(2, models.UsageRecord{ClientModel: "b-1", UpstreamModel: "b-1", Provider: "beta", Status: 200, Converted: 2, TS: now}),
			logs: func(i int) *models.RequestLog {
				changes := []models.Conversion{{Field: "verbosity", Action: "dropped", Reason: "r"}, {Field: "tools.tool_search", Action: "dropped", Reason: "r"}}
				if i == 1 {
					changes = append(changes, models.Conversion{Field: "messages.file", Action: "dropped", Reason: "r"})
				}
				return &models.RequestLog{Conversion: changes}
			},
			want:  "warn lost",
			check: func(is []issue) bool { return is[0].Requests == 1 && is[0].Losses[0].RequestID == "req_1" }},
		"every key refused": {
			setup: func(s *Server) { p, _ := s.Registry.Get("beta"); p.Keys.MarkFailure("sk-beta-0123456789", 401) },
			want:  "err keys beta"},
		"no model list": {
			setup: func(s *Server) {
				p, _ := s.Registry.Get("spare")
				p.Keys = provider.NewKeyRing(false, "sk-spare")
				_, _ = s.Registry.Catalog().Refresh(context.Background(), p) // answers no JSON
			},
			want: "warn catalog spare"},
		"routing": {
			setup: func(s *Server) {
				for i, m := range []models.ModelRoute{{ClientModel: "fine", TargetProvider: "alpha", TargetModel: "new-3"}, {ClientModel: "typo", TargetProvider: "alpha", TargetModel: "new-33"},
					{ClientModel: "typo-later", TargetProvider: "beta", TargetModel: "b-1"}, {ClientModel: "typo-later", TargetProvider: "alpha", TargetModel: "nope", Priority: 1},
					{ClientModel: "nowhere", TargetProvider: "spare", TargetModel: "x"}} {
					m.IsActive = true
					if err := routingtest.Member(s.DB, &m); err != nil {
						t.Fatal(i, err)
					}
				}
			},
			want: "err route nowhere unavailable; err route typo unlisted_target; warn route typo-later unlisted_target"},
		"spend caps": {
			calls: times(2, models.UsageRecord{CallerName: "app", Provider: "beta", ClientModel: "b-1", Status: 200, InputTokens: 450, TS: now}),
			setup: func(s *Server) {
				s.DB.Create(&[]models.SpendCap{{Subject: "caller:app", Period: "day", Tokens: 1000}, {Subject: "caller:app", Period: "month", Tokens: 900}, {Subject: "key:beta#x", Period: "day", Tokens: 1000}})
			},
			want: "err cap caller:app; warn cap caller:app"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := overviewServer(t)
			for i, r := range c.calls {
				r.RequestID = fmt.Sprintf("req_%d", i)
				srv.Ledger.Record(r)
				if c.logs != nil {
					l := c.logs(i)
					l.ID = r.RequestID
					srv.DB.Create(l)
				}
			}
			if c.setup != nil {
				c.setup(srv)
			}
			got := overview(t, srv).Issues
			if kinds(got) != c.want || c.check != nil && !c.check(got) {
				t.Fatalf("got %q, want %q\n%+v", kinds(got), c.want, got)
			}
		})
	}
}
