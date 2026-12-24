package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
)

// recordRequests turns on the ledger and the request log for srv.
func recordRequests(t *testing.T, srv *Server) {
	t.Helper()
	if err := srv.DB.AutoMigrate(&models.UsageRecord{}, &models.SpendCap{}, &models.ClientKey{}, &models.RequestLog{}); err != nil {
		t.Fatal(err)
	}
	srv.EnableUsageLedger(0)
	srv.Monitor = monitor.NewProxyMonitor(srv.DB)
	srv.Monitor.SetEnabled(true)
}

type requestDetail struct {
	Request struct {
		models.UsageRecord
		Cost *float64 `json:"cost_usd"`
	} `json:"request"`
	Log   *models.RequestLog `json:"log"`
	Reply json.RawMessage    `json:"reply"`
}

// requestByID reads the detail of the call rec answered, waiting for its log when wantLog is set.
func requestByID(t *testing.T, srv *Server, rec *httptest.ResponseRecorder, wantLog bool) requestDetail {
	t.Helper()
	id := rec.Header().Get("X-Nexus-Request-Id")
	router := chi.NewRouter()
	router.Get("/requests/{id}", srv.HandleGetRequest)
	var out requestDetail
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		got := httptest.NewRecorder()
		router.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/requests/"+id, nil))
		out = requestDetail{}
		if err := json.Unmarshal(got.Body.Bytes(), &out); err != nil || got.Code != 200 {
			t.Fatalf("detail of %q: %d %s", id, got.Code, got.Body)
		}
		if !wantLog || out.Log != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no log for %q", id)
		}
	}
	if id == "" || out.Request.RequestID != id || (out.Log != nil && out.Log.ID != id) {
		t.Fatalf("request ID %q, ledger %q", id, out.Request.RequestID)
	}
	return out
}

func TestRequestDetailShowsEveryAttempt(t *testing.T) {
	up := newConvUpstream(t)
	recordRequests(t, up.srv)
	const key = "sk-upstream-0123456789"
	p, _ := up.srv.Registry.Get("up-anthropic")
	p.Keys = provider.NewKeyRing(false, key)
	for i, proto := range []ir.Protocol{ir.ProtoAnthropic, ir.ProtoGemini, ir.ProtoOpenAIResp} {
		_ = routingtest.Member(up.srv.DB, &models.ModelRoute{ClientModel: "assistant", TargetProvider: "up-" + string(proto),
			TargetModel: convModels[proto], Priority: i, IsActive: true})
	}
	up.reply = func(proto ir.Protocol, _ bool) (int, map[string]string, string) {
		if proto == ir.ProtoAnthropic {
			return 500, nil, `{"type":"error","error":{"type":"api_error","message":"no capacity for ` + key + `"}}`
		}
		return 200, nil, convOK[proto]
	}
	// Gemini cannot take the hosted Responses tool, so it is passed over without a call.
	req := httptest.NewRequest(http.MethodPost, "/v1/responses",
		strings.NewReader(`{"model":"assistant","stream":true,"input":"hi","tools":[{"type":"code_interpreter","container":{"type":"auto"}}]}`))
	rec := httptest.NewRecorder()
	up.srv.HandleOpenAIResponses(rec, req)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Provider") != "up-openai-responses" {
		t.Fatalf("got %d from %q: %s", rec.Code, rec.Header().Get("X-Nexus-Provider"), rec.Body)
	}
	d := requestByID(t, up.srv, rec, true)
	if d.Request.Attempts != 1 || d.Request.Route != "passthrough" || len(d.Log.UpstreamTimings) != 3 || len(d.Log.Routing.Candidates) != 3 {
		t.Fatalf("ledger %+v\nattempts %+v\nrouting %+v", d.Request, d.Log.UpstreamTimings, d.Log.Routing)
	}
	for i, a := range d.Log.UpstreamTimings[:2] {
		if !a.Skipped || a.Error == "" || a.Model == "" {
			t.Fatalf("attempt %d should be a skipped candidate: %+v", i, a)
		}
	}

	// A plain request reaches Claude, fails there and moves on.
	rec = httptest.NewRecorder()
	up.srv.HandleOpenAIChat(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		strings.NewReader(`{"model":"assistant","stream":true,"seed":7,"verbosity":"low","messages":[{"role":"user","content":"hi"}]}`)))
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Provider") != "up-gemini" {
		t.Fatalf("got %d from %q: %s", rec.Code, rec.Header().Get("X-Nexus-Provider"), rec.Body)
	}
	d = requestByID(t, up.srv, rec, true)
	first, last := d.Log.UpstreamTimings[0], d.Log.UpstreamTimings[len(d.Log.UpstreamTimings)-1]
	if first.Status != 500 || first.Provider != "up-anthropic" || first.Proto != "anthropic" || first.Model != convModels[ir.ProtoAnthropic] ||
		!strings.Contains(first.Error, "no capacity") || strings.Contains(first.Error, key) || first.Key != "…6789" {
		t.Fatalf("first attempt: %+v", first)
	}
	if last.Status != 200 || last.Provider != "up-gemini" || last.Error != "" {
		t.Fatalf("last attempt: %+v", last)
	}
	if d.Request.Attempts != len(d.Log.UpstreamTimings) || d.Request.Converted != len(d.Log.Conversion) || d.Request.Converted == 0 {
		t.Fatalf("ledger %+v\nconversion %+v", d.Request, d.Log.Conversion)
	}
	for _, c := range d.Log.Conversion {
		if c.Field == "" || c.Action != "dropped" || c.Reason == "" {
			t.Fatalf("conversion: %+v", c)
		}
	}
	if !strings.Contains(d.Log.UpstreamBody, `"contents"`) || !strings.Contains(d.Log.RequestBody, `"messages"`) || !strings.Contains(d.Log.ResponseBody, "hello") {
		t.Fatalf("bodies: %s\n%s\n%s", d.Log.RequestBody, d.Log.UpstreamBody, d.Log.ResponseBody)
	}
}

func TestRequestDetailShowsWhatTheGatewayAdded(t *testing.T) {
	up := newConvUpstream(t)
	recordRequests(t, up.srv)
	p, _ := up.srv.Registry.Get("up-openai-chat")
	p.Preset = "openai"
	up.reply = func(proto ir.Protocol, _ bool) (int, map[string]string, string) { return 200, nil, convOK[proto] }
	send := func(body string) requestDetail {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("X-Nexus-Provider", "up-openai-chat")
		rec := httptest.NewRecorder()
		up.srv.HandleOpenAIChat(rec, req)
		if rec.Code != 200 {
			t.Fatalf("got %d: %s", rec.Code, rec.Body)
		}
		return requestByID(t, up.srv, rec, true)
	}

	d := send(`{"model":"gpt-6.1-terra","stream":true,"max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`)
	got := map[string]string{}
	for _, c := range d.Log.Conversion {
		if c.Action != ir.ConversionAdded || c.Reason == "" {
			t.Fatalf("conversion: %+v", c)
		}
		got[c.Field] = c.Value
	}
	if got["reasoning.effort"] != up.srv.familyEffort("terra") || !strings.Contains(d.Log.UpstreamBody, `:`+got["max_tokens"]) || len(got) != 2 {
		t.Fatalf("added %v to %s", got, d.Log.UpstreamBody)
	}
	if d.Request.Converted != 0 || d.Request.Route != "passthrough" {
		t.Fatalf("a setting the gateway added is not a loss: %+v", d.Request)
	}

	d = send(`{"model":"gpt-6.1-terra","stream":true,"reasoning_effort":"low","messages":[{"role":"user","content":"hi"}]}`)
	if len(d.Log.Conversion) != 0 {
		t.Fatalf("nothing was added: %+v", d.Log.Conversion)
	}
}

func TestFailedRequestKeepsUpstreamMessage(t *testing.T) {
	up := newConvUpstream(t)
	recordRequests(t, up.srv)
	up.reply = func(ir.Protocol, bool) (int, map[string]string, string) {
		return 400, nil, `{"error":{"message":"this model does not take images","type":"invalid_request_error"}}`
	}
	d := requestByID(t, up.srv, up.call(ir.ProtoOpenAIChat, ir.ProtoOpenAIChat, false, convHello[ir.ProtoOpenAIChat]), true)
	if a := d.Log.UpstreamTimings; len(a) != 1 || a[0].Status != 400 || a[0].Error != "this model does not take images" ||
		d.Request.Status != 400 || d.Request.UpstreamModel == "" || d.Request.KeyFP == "" || d.Log.UpstreamBody != "" {
		t.Fatalf("ledger %+v\nlog %+v", d.Request, d.Log)
	}

	// A stream that breaks off after its 200 is a failure too, with the upstream's own words.
	up.reply = func(ir.Protocol, bool) (int, map[string]string, string) {
		return 200, nil, chatContent + sseEvents(`{"error":{"message":"backend went away","code":"overloaded"}}`)
	}
	d = requestByID(t, up.srv, up.call(ir.ProtoOpenAIChat, ir.ProtoOpenAIChat, true, convHello[ir.ProtoOpenAIChat]), true)
	if d.Request.Status != 200 || !strings.Contains(d.Request.Error, "backend went away") || !strings.Contains(d.Log.Error, "backend went away") {
		t.Fatalf("ledger %+v\nlog %+v", d.Request, d.Log)
	}
	if !strings.Contains(string(d.Reply), "hello") {
		t.Fatalf("a passed-through stream should read as one reply: %s", d.Reply)
	}
}

func TestRequestLogStaysMasked(t *testing.T) {
	up := &upstreamCapture{reply: func(string) (string, []string) {
		return "text/event-stream", []string{chatChunk(map[string]any{"content": "you are jo@qu"}), chatChunk(map[string]any{"content": "ill.dev"}), chatFinish, chatDone}
	}}
	srv := setupMaskServer(t, up, func(p *provider.Provider) { p.Unredacted = true })
	recordRequests(t, srv)
	for _, path := range []string{"/v1/chat/completions", "/v1/messages"} {
		rec := post(srv, path, `{"model":"m","max_tokens":64,"stream":true,`+userMsg+`}`)
		if rec.Code != 200 || !strings.Contains(up.last(), privEmail) {
			t.Fatalf("%s: %d, upstream %s", path, rec.Code, up.last())
		}
		d := requestByID(t, srv, rec, true)
		for name, body := range map[string]string{"request": d.Log.RequestBody, "upstream": d.Log.UpstreamBody, "reply": d.Log.ResponseBody} {
			if strings.Contains(body, privEmail) || strings.Contains(body, privKey) {
				t.Errorf("%s: the log holds the %s unmasked: %s", path, name, body)
			}
		}
		if !strings.Contains(d.Log.ResponseBody, "{{EMAIL_") {
			t.Errorf("%s: reply %s", path, d.Log.ResponseBody)
		}
	}
}

func TestFirstPartyRequestHasNoLog(t *testing.T) {
	up := newConvUpstream(t)
	recordRequests(t, up.srv)
	rec := httptest.NewRecorder()
	up.srv.HandleFirstPartyOpenAIChat(rec, httptest.NewRequest(http.MethodPost, "/v1/policies/openai-api/chat/completions",
		strings.NewReader(`{"model":"assistant","messages":[{"role":"user","content":"SECRET"}]}`)))
	time.Sleep(20 * time.Millisecond) // the log is written in the background
	if d := requestByID(t, up.srv, rec, false); d.Log != nil || strings.Contains(d.Request.Error, "SECRET") {
		t.Fatalf("private request was logged: %+v", d)
	}
}

func TestListRequests(t *testing.T) {
	up := newConvUpstream(t)
	recordRequests(t, up.srv)
	probe := models.ClientKey{Name: "healthcheck", KeyHash: "h1", Probe: true}
	if err := up.srv.DB.Create(&probe).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	add := func(id string, r models.UsageRecord, body string) {
		r.RequestID = id
		r.TS = now - 1000
		up.srv.Ledger.Record(r)
		if body != "" {
			up.srv.DB.Create(&models.RequestLog{ID: id, Timestamp: now, RequestBody: body})
		}
	}
	add("req_a", models.UsageRecord{ClientModel: "alpha", Provider: "p1", CallerName: "app", CallerID: 90, Status: 200}, `{"messages":"\u4f60\u597d 100%"}`)
	add("req_b", models.UsageRecord{ClientModel: "alpha", Provider: "p2", CallerName: "app", CallerID: 90, Status: 429, Error: "slow down"}, "")
	add("req_c", models.UsageRecord{ClientModel: "beta", Provider: "p1", CallerName: "cli", CallerID: 91, Status: 200, Converted: 2}, `{"messages":"你好"}`)
	add("req_d", models.UsageRecord{ClientModel: "beta", Provider: "p1", CallerName: "cli", CallerID: 91, Status: 200, Error: "cut off"}, "")
	add("req_e", models.UsageRecord{ClientModel: "beta", Provider: "p1", Status: 200, Test: true}, "")
	add("req_f", models.UsageRecord{ClientModel: "beta", Provider: "p1", CallerName: probe.Name, CallerID: probe.ID, Status: 200}, "")

	type page struct {
		More     bool                 `json:"more"`
		Requests []models.UsageRecord `json:"requests"`
		Facets   *struct {
			Models, Providers, Callers, Statuses []struct {
				Value    string
				Requests int
			}
			Tests int
		} `json:"facets"`
	}
	list := func(query string) (page, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		up.srv.HandleListRequests(rec, httptest.NewRequest(http.MethodGet, "/api/gateway/requests?from=1h&"+query, nil))
		var out page
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		ids := ""
		for _, r := range out.Requests {
			ids += strings.TrimPrefix(r.RequestID, "req_")
		}
		return out, ids
	}
	for query, want := range map[string]string{
		"": "dcba", "tests=1": "fedcba", "status=ok": "ca", "status=err": "db", "status=429": "b",
		"model=alpha": "ba", "provider=p2": "b", "caller=cli": "dc", "converted=1": "c", "caller=cli&status=err": "d",
		"q=slow": "b", "q=req_c": "c", "q=你好": "ca", "q=100%25": "a", "q=0_%25": "", "q=你好&model=beta": "c",
	} {
		if _, got := list(query); got != want {
			t.Errorf("%q: got %q, want %q", query, got, want)
		}
	}
	first, ids := list("limit=3&model=alpha&tests=")
	if ids != "ba" || first.More || first.Facets == nil || first.Facets.Tests != 2 || len(first.Facets.Models) != 2 || len(first.Facets.Callers) != 2 {
		t.Fatalf("facets cover the whole time range: %+v", first)
	}
	first, ids = list("limit=3")
	if ids != "dcb" || !first.More {
		t.Fatalf("first page %q %v", ids, first.More)
	}
	last, _ := json.Marshal(first.Requests[2].ID)
	if second, ids := list("limit=3&before=" + string(last)); ids != "a" || second.More || second.Facets != nil {
		t.Fatalf("second page %q %+v", ids, second)
	}
}

func TestFirstTokenTimeCountsTheWaitForHeaders(t *testing.T) {
	up := newConvUpstream(t)
	recordRequests(t, up.srv)
	up.reply = func(proto ir.Protocol, _ bool) (int, map[string]string, string) {
		time.Sleep(30 * time.Millisecond)
		return 200, nil, convOK[proto]
	}
	for _, target := range []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoAnthropic} {
		d := requestByID(t, up.srv, up.call(ir.ProtoOpenAIChat, target, true, convHello[ir.ProtoOpenAIChat]), false)
		if d.Request.TTFTMS < 30 || d.Request.TTFTMS > d.Request.LatencyMS {
			t.Fatalf("%s: first token after %d ms of %d", target, d.Request.TTFTMS, d.Request.LatencyMS)
		}
	}
}
