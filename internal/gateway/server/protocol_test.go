package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

func previewChat(t *testing.T, srv *Server, model string, client ir.Protocol, tools bool) previewCandidate {
	t.Helper()
	w := httptest.NewRecorder()
	payload, _ := json.Marshal(previewRequest{Name: model, Protocol: string(client), Tools: tools, Stream: true, Kind: "chat"})
	srv.HandleRoutingPreview(w, httptest.NewRequest("POST", "/", strings.NewReader(string(payload))))
	var result struct {
		Plan struct{ Candidates []previewCandidate }
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Plan.Candidates) == 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	return result.Plan.Candidates[0]
}

func TestPreviewMatchesForwardingMatrix(t *testing.T) {
	up := newConvUpstream(t)
	for _, client := range convProtocols {
		for _, target := range convProtocols {
			up.sent = nil
			row := previewChat(t, up.srv, convModels[target], client, true)
			if up.sent != nil || row.UpstreamProtocol != target || row.Chat != "supported" || row.Route != attemptRoute(client == target, target) {
				t.Fatalf("preview %s to %s: %+v", client, target, row)
			}
			request := &ir.Request{
				Messages: []ir.Message{{Role: ir.RoleUser, Parts: []ir.Part{{Kind: ir.KindText, Text: "OK"}}}},
				Tools:    []ir.Tool{{Name: "weather", Schema: json.RawMessage(`{"type":"object"}`)}},
			}
			path, body, err := chatTestPayload(client, request, convModels[target], true)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			handler := map[ir.Protocol]http.HandlerFunc{
				ir.ProtoOpenAIChat: up.srv.HandleOpenAIChat, ir.ProtoOpenAIResp: up.srv.HandleOpenAIResponses,
				ir.ProtoAnthropic: up.srv.HandleAnthropicMessages, ir.ProtoGemini: up.srv.HandleGeminiModels,
			}[client]
			handler(w, httptest.NewRequest("POST", path, strings.NewReader(string(body))))
			if w.Code != 200 || w.Header().Get("X-Nexus-Route") != row.Route || w.Header().Get("X-Nexus-Provider") != row.Provider {
				t.Fatalf("%s to %s: %+v, actual %d %v %s", client, target, row, w.Code, w.Header(), w.Body.String())
			}
		}
	}
}

func TestConnectModelsUseNamedKeyGrants(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	if err := g.AutoMigrate(&models.ClientKey{}); err != nil {
		t.Fatal(err)
	}
	for i, m := range [][3]string{
		{"app-write", "openai", "gpt-4o"}, {"app-write", "amd", "deepseek-reasoner"},
		{"app-other", "openai", "gpt-4o"}, {"private", "amd", "deepseek-chat"},
		{"app-embed", "amd", "text-embedding-3-large"}, {"app-rank", "amd", "bge-reranker-v2-m3"},
		{"app-pinned", "openai", "gpt-4o"}, {"app-pinned", "amd", "deepseek-chat"},
		{"app-opaque", "amd", "custom-deployment"},
	} {
		if err := routingtest.Member(g, &models.ModelRoute{ClientModel: m[0], TargetProvider: m[1], TargetModel: m[2], Priority: i, IsActive: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := routingtest.Policy(g, "app-pinned", models.StrategyPinned); err != nil {
		t.Fatal(err)
	}
	key, secret, err := clientkey.Create(g, clientkey.Spec{Name: "client", AllowedModels: []string{"app-*"}, AllowedProviders: []string{"amd"}, FullChatCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	s.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request to %v", r.URL)
		return nil, nil
	})
	mux := chi.NewRouter()
	mux.Get("/keys/{id}/models", s.HandleClientKeyModels)
	list := func(id string, status int) string {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/keys/"+id+"/models", nil))
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), secret) {
			t.Fatalf("status %d or invalid cache/redaction", w.Code)
		}
		return w.Body.String()
	}
	body := list(fmt.Sprint(key.ID), 200)
	var got struct {
		Models []struct {
			ID    string
			Alias bool
			Chat  string
		}
	}
	if json.Unmarshal([]byte(body), &got) != nil || len(got.Models) != 2 {
		t.Fatal(body)
	}
	want := map[string]string{"app-write": "supported", "app-opaque": "unknown"}
	for _, m := range got.Models {
		if !m.Alias || m.Chat == "" || m.Chat != want[m.ID] {
			t.Fatal(body)
		}
		delete(want, m.ID)
	}
	list("missing", 404)
	disabled := true
	if _, err := clientkey.Update(g, key.ID, clientkey.Patch{Disabled: &disabled}); err != nil {
		t.Fatal(err)
	}
	if body = list("client", 200); !strings.Contains(body, `"models":[]`) || !strings.Contains(body, `"disabled":true`) {
		t.Fatal(body)
	}
	w := httptest.NewRecorder()
	s.HandleRoutingPreview(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"key_id":%d,"name":"app-write"}`, key.ID))))
	if !strings.Contains(w.Body.String(), "key_disabled") || !strings.Contains(w.Body.String(), `"candidates":[]`) {
		t.Fatal(w.Body.String())
	}
}

func TestMessagesEndpointRefusalFallsBackToChat(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	p, _ := s.Registry.Get("openai")
	p.Endpoints.Anthropic = "http://mock.openai"
	p.Native = append(p.Native, ir.ProtoAnthropic)
	if err := routingtest.Member(g, &models.ModelRoute{ClientModel: "agent", TargetProvider: p.ID, TargetModel: "glm-5.3", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	var paths []string
	failChat := true
	s.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		w := httptest.NewRecorder()
		switch r.URL.Path {
		case "/v1/messages":
			w.WriteHeader(403)
			w.WriteString(`{"error":{"type":"endpoint_not_supported","message":"当前模型不支持 /v1/messages，请改用 /v1/chat/completions"}}`)
		case "/v1/chat/completions":
			req, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(req), "weather") || !strings.Contains(string(req), "glm-5.3") {
				t.Fatal(string(req))
			}
			if failChat {
				w.WriteHeader(400)
				w.WriteString(chatToolRefusal)
				break
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteString(convOK[ir.ProtoOpenAIChat])
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		return w.Result(), nil
	})
	post := func(stream bool, want int, expected ...string) {
		t.Helper()
		paths = nil
		rec := httptest.NewRecorder()
		s.HandleAnthropicMessages(rec, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(fmt.Sprintf(`{"model":"agent","stream":%t,"max_tokens":512,"tools":[{"name":"weather","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"hi"}]}`, stream))))
		if !slices.Equal(paths, expected) || rec.Code != want || p.Keys.HealthyCount() != 2 {
			t.Fatalf("got %v, status %d, healthy keys %d: %s", paths, rec.Code, p.Keys.HealthyCount(), rec.Body.String())
		}
		if want == 200 && (rec.Header().Get("X-Nexus-Route") != "translated:openai-chat" || stream && !strings.Contains(rec.Body.String(), "message_stop")) {
			t.Fatal(rec.Header(), rec.Body.String())
		}
	}
	// A refused retry must not create a hint or reverse the retry to Responses.
	post(false, 400, "/v1/messages", "/v1/chat/completions")
	failChat = false
	post(true, 200, "/v1/messages", "/v1/chat/completions")
	row := previewChat(t, s, "agent", ir.ProtoAnthropic, true)
	if row.UpstreamProtocol != ir.ProtoOpenAIChat || row.ProtocolReason != "chat_fallback" || row.State != modelReady {
		t.Fatal(row)
	}
	post(false, 200, "/v1/chat/completions")
	for _, tc := range []struct {
		proto ir.Protocol
		model string
		input ir.Request
	}{
		{ir.ProtoOpenAIResp, "glm-5.3", ir.Request{}},
		{ir.ProtoAnthropic, "other-model", ir.Request{}},
		{ir.ProtoAnthropic, "glm-5.3", ir.Request{NativeTools: []ir.NativeTool{{}}}},
	} {
		d, ge := s.chooseProtocol(routing.Candidate{Provider: p, UpstreamModel: tc.model}, tc.proto, &tc.input, false)
		if ge != nil || !d.passthrough || d.target != tc.proto {
			t.Fatal(tc, d, ge)
		}
	}
	s.HandleClearCooldown(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(`{"provider":"openai"}`)))
	post(false, 200, "/v1/messages", "/v1/chat/completions")
	s.protocolHints.Store(protocolHint{p.ID, "glm-5.3", ir.ProtoAnthropic}, time.Now().Add(-time.Hour))
	if row := previewChat(t, s, "agent", ir.ProtoAnthropic, true); row.Route != "passthrough" {
		t.Fatal(row)
	}
}

func TestProtocolRefusalBoundaries(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		ge := codec.ParseStreamError([]byte(fmt.Sprintf(`{"error":{"code":%d,"type":"endpoint_not_supported","message":"Please use /v1/chat/completions"}}`, status)))
		if ge.HTTPStatus != status || suggestsChat(ge) {
			t.Fatalf("endpoint tag overrode status %d: %+v", status, ge)
		}
	}
	for _, tc := range []struct {
		code, message string
		status        int
		chat, rotate  bool
	}{
		{"endpoint_not_supported", "Please use /v1/chat/completions", 403, true, false},
		{"endpoint_not_supported", "use /v1/responses", 403, false, false},
		{"endpoint_not_supported", "Cannot use /v1/chat/completions", 403, false, false},
		{"model_not_in_group", "Please use /v1/chat/completions", 403, false, true},
		{"endpoint_not_supported", "use /v1/chat/completions", 401, false, true},
		{"invalid_request_error", "use /v1/chat/completions", 400, false, false},
	} {
		ge := ir.NewError(tc.status, tc.code, tc.message)
		action, _ := router.ClassifyGatewayError(ge)
		if suggestsChat(ge) != tc.chat || action.RotateKey != tc.rotate || action.Cooldown != tc.rotate {
			t.Fatalf("%+v: %v, %+v", tc, suggestsChat(ge), action)
		}
	}
}

func TestResponsesEndpointRefusalOnlySwitchesStatelessRequests(t *testing.T) {
	up := &respMock{}
	srv := setupResponsesServer(t, up)
	var paths []string
	srv.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if r.Method == http.MethodGet {
			w.WriteString(`{"data":[]}`)
			return w.Result(), nil
		}
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/v1/responses" {
			w.WriteHeader(http.StatusForbidden)
			w.WriteString(`{"error":{"code":"endpoint_not_supported","message":"Please use /v1/chat/completions"}}`)
			return w.Result(), nil
		}
		return up.roundTrip(r)
	})
	for _, tc := range []struct {
		provider string
		status   int
		want     []string
	}{
		{"ds", 200, []string{"/v1/responses", "/v1/chat/completions"}},
		{"ds", 200, []string{"/v1/chat/completions"}},
		{"oa", 403, []string{"/v1/responses"}},
	} {
		paths = nil
		rec, _ := respCall(t, srv, tc.provider, `{"model":"m","input":"hi"}`)
		p, _ := srv.Registry.Get(tc.provider)
		if !slices.Equal(paths, tc.want) || rec.Code != tc.status || p.Keys.HealthyCount() != 1 {
			t.Fatalf("%s: %v, status %d, healthy keys %d: %s", tc.provider, paths, rec.Code, p.Keys.HealthyCount(), rec.Body.String())
		}
	}
	ds, _ := srv.Registry.Get("ds")
	for _, req := range []*ir.Request{
		{PreviousResponseID: "resp_prior"},
		{NativeTools: []ir.NativeTool{{}}},
	} {
		d, ge := srv.chooseProtocol(routing.Candidate{Provider: ds, UpstreamModel: "m"}, ir.ProtoOpenAIResp, req, false)
		if ge != nil || d.mayTryChat || d.target != ir.ProtoOpenAIResp {
			t.Fatalf("a continuation or hosted tool must not follow a Chat hint: %+v, %v", d, ge)
		}
	}
}

func TestPreviewRespectsToolAndReasoningHints(t *testing.T) {
	srv, g := setupTestServer(t, &mockUpstreamBehavior{})
	p, _ := srv.Registry.Get("openai")
	if err := routingtest.Member(g, &models.ModelRoute{ClientModel: "code-chat", TargetProvider: p.ID, TargetModel: "gpt-6-luna", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	srv.rememberProtocol(routing.Candidate{Provider: p, UpstreamModel: "gpt-6-luna"}, ir.ProtoOpenAIChat)
	row := previewChat(t, srv, "code-chat", ir.ProtoOpenAIChat, true)
	if row.UpstreamProtocol != ir.ProtoOpenAIResp || row.ProtocolReason != "tools_require_responses" {
		t.Fatal(row)
	}
	if row := previewChat(t, srv, "code-chat", ir.ProtoOpenAIChat, false); row.Route != "passthrough" {
		t.Fatal(row)
	}
	srv.efforts.values["luna"] = "none"
	if row := previewChat(t, srv, "code-chat", ir.ProtoOpenAIChat, true); row.Route != "passthrough" {
		t.Fatal(row)
	}
}

func TestPreviewIncludesModelEndpointEvidenceWithoutChangingRoute(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	p, _ := s.Registry.Get("openai")
	if err := routingtest.Member(g, &models.ModelRoute{ClientModel: "team-chat", TargetProvider: p.ID, TargetModel: "gpt-4o", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	s.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		w := httptest.NewRecorder()
		w.WriteString(`{"data":[{"id":"gpt-4o","supported_endpoint_types":["openai-response"]}]}`)
		return w.Result(), nil
	})
	if _, err := s.Registry.Catalog().Refresh(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	for _, protocol := range []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp} {
		row := previewChat(t, s, "team-chat", protocol, false)
		if row.Route != "passthrough" || row.UpstreamProtocol != protocol || !slices.Equal(row.AdvertisedProtocols, []ir.Protocol{ir.ProtoOpenAIResp}) {
			t.Fatal(row)
		}
	}
}

func TestMessagesStreamEndpointRefusalBeforeAndAfterCommit(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	p, _ := s.Registry.Get("openai")
	p.Endpoints.Anthropic = "http://mock.openai"
	p.Native = append(p.Native, ir.ProtoAnthropic)
	if err := routingtest.Member(g, &models.ModelRoute{ClientModel: "agent", TargetProvider: p.ID, TargetModel: "glm-5.3", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	const refusal = `{"type":"error","error":{"type":"endpoint_not_supported","message":"Please use /v1/chat/completions"}}`
	var paths []string
	var prefix string
	s.Registry.HTTPClient().Transport = rtFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if req.Method == http.MethodGet {
			w.WriteString(`{"data":[]}`)
			return w.Result(), nil
		}
		paths = append(paths, req.URL.Path)
		w.Header().Set("Content-Type", "text/event-stream")
		if req.URL.Path == "/v1/messages" {
			w.WriteString(prefix + sseEvents(refusal))
		} else {
			w.WriteString(convOK[ir.ProtoOpenAIChat])
		}
		return w.Result(), nil
	})
	send := func() string {
		paths = nil
		rec := httptest.NewRecorder()
		s.HandleAnthropicMessages(rec, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"agent","stream":true,"max_tokens":512,"messages":[{"role":"user","content":"hi"}]}`)))
		return rec.Body.String()
	}
	prefix = sseEvents(`{"type":"message_start","message":{"id":"msg_1","model":"m"}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial"}}`)
	if out := send(); !slices.Equal(paths, []string{"/v1/messages"}) || !strings.Contains(out, "partial") ||
		!strings.Contains(out, "event: error") || strings.Contains(out, "message_stop") {
		t.Fatalf("committed stream must not restart: %v %s", paths, out)
	}
	prefix = ""
	if out := send(); !slices.Equal(paths, []string{"/v1/messages", "/v1/chat/completions"}) ||
		!strings.Contains(out, "message_stop") || strings.Contains(out, "event: error") {
		t.Fatalf("refusal before output should try Chat: %v %s", paths, out)
	}
}
