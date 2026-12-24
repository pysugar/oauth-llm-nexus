package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
)

func TestModelTestSelectionAndDispatch(t *testing.T) {
	_, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	var posts []string
	client := &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.Method {
		case http.MethodGet:
			_, _ = w.WriteString(`{"data":[{"id":"shared"},{"id":"gpt-image-1"},{"id":"opaque"},{"id":"v","endpoints":["/v1/embeddings"]},{"id":"model-2","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]}}]}`)
		case http.MethodPost:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			posts = append(posts, r.URL.Host+r.URL.Path+" "+body["model"].(string))
			switch r.URL.Path {
			case "/v1/embeddings":
				if in, ok := body["input"].([]any); !ok || len(in) != 2 {
					t.Fatalf("bad embedding sample: %v", body)
				}
				_, _ = w.WriteString(openAIEmbeddingResponse("v", 2))
			case "/v1/rerank":
				if docs, ok := body["documents"].([]any); !ok || len(docs) != 2 || body["top_n"] != float64(2) {
					t.Fatalf("bad rerank sample: %v", body)
				}
				_, _ = w.WriteString(`{"data":[{"index":1,"relevance_score":0.99},{"index":0,"relevance_score":0.01}]}`)
			default:
				t.Fatalf("unexpected inference %s", r.URL.Path)
			}
		}
		return w.Result(), nil
	})}
	p := &provider.Provider{ID: "primary", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "http://primary/v1"}, ModelCapabilities: map[string][]string{"shared": {"rerank"}}}
	q := &provider.Provider{ID: "secondary", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "http://secondary/v1"}, ModelCapabilities: map[string][]string{"shared": {"chat"}}}
	srv := New(provider.NewRegistryWithProviders(client, p, q), gdb, nil)
	warmCatalog(t, srv)
	for i, target := range []string{"primary", "secondary"} {
		if err := routingtest.Member(gdb, &models.ModelRoute{ClientModel: "alias", TargetModel: "shared", TargetProvider: target, Priority: i, IsActive: true}); err != nil {
			t.Fatal(err)
		}
	}
	getPlan := func(model, pin string) modelTestPlan {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/gateway/test/plan?"+url.Values{"model": {model}, "provider": {pin}}.Encode(), nil)
		w := httptest.NewRecorder()
		srv.HandleGatewayTestPlan(w, req)
		var plan modelTestPlan
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &plan) != nil {
			t.Fatal(w.Body.String())
		}
		return plan
	}
	probe := func(req gatewayTestRequest, wantHTTP int) gatewayTestResponse {
		t.Helper()
		payload, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		srv.HandleGatewayTest(w, httptest.NewRequest("POST", "/api/gateway/test", bytes.NewReader(payload)))
		var res gatewayTestResponse
		if w.Code != wantHTTP || json.Unmarshal(w.Body.Bytes(), &res) != nil {
			t.Fatalf("status %d, %s", w.Code, w.Body.String())
		}
		return res
	}
	auto := getPlan("alias", "")
	pinned := getPlan("alias", "secondary")
	if auto.Provider != "primary" || auto.UpstreamModel != "shared" || !slices.Equal(auto.Profiles, []string{"rerank"}) || pinned.Kind != provider.Chat || len(pinned.Profiles) != 4 {
		t.Fatalf("auto %+v, pinned %+v", auto, pinned)
	}
	for _, model := range []string{"v", "alias", "gpt-image-1", "opaque"} {
		for _, proto := range []string{"openai-chat", "openai-responses", "anthropic", "gemini"} {
			res := probe(gatewayTestRequest{Model: model, Protocol: proto}, 422)
			if res.OK || res.Code != "not_applicable" || res.RequestPayload != "" {
				t.Fatal(res)
			}
		}
	}
	if r := probe(gatewayTestRequest{Model: "v", Stream: true}, 422); r.Code != "not_applicable" {
		t.Fatal(r)
	}
	if r := probe(gatewayTestRequest{Model: "alias", ExpectedProvider: "secondary", Protocol: "rerank"}, 409); r.Code != "test_target_changed" {
		t.Fatal(r)
	}
	if len(posts) != 0 {
		t.Fatalf("rejected probes sent %v", posts)
	}
	for _, model := range []string{"alias", "v"} {
		res := probe(gatewayTestRequest{Model: model}, 200)
		if !res.OK || res.Provider != "primary" || res.Text == "" {
			t.Fatal(res)
		}
	}
	if !slices.Equal(posts, []string{"primary/v1/rerank shared", "primary/v1/embeddings v"}) {
		t.Fatal(posts)
	}
	if err := routingtest.Member(gdb, &models.ModelRoute{ClientModel: "v", TargetModel: "shared", TargetProvider: "primary", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if res := probe(gatewayTestRequest{Model: "v", Provider: "primary", Protocol: "embeddings"}, 422); res.UpstreamModel != "shared" {
		t.Fatal(res)
	}
	if res := probe(gatewayTestRequest{Model: "v", Provider: "primary", Protocol: "embeddings", Native: true}, 200); !res.OK || res.UpstreamModel != "v" {
		t.Fatal(res)
	}
	dto := srv.buildProviderDTO(p, nil)
	for i, entry := range dto.ModelEntries {
		if dto.Models[i] != entry.ID {
			t.Fatal(dto.Models)
		}
	}
	if dto.ModelCount != 5 || len(dto.Models) != len(dto.ModelEntries) {
		t.Fatal(dto.Models)
	}
}

func TestGatewayProbeLogsConsoleOrigin(t *testing.T) {
	srv, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	if err := gdb.AutoMigrate(&models.RequestLog{}); err != nil {
		t.Fatal(err)
	}
	srv.Monitor = monitor.NewProxyMonitor(gdb)
	srv.Monitor.SetEnabled(true)
	if err := routingtest.Member(gdb, &models.ModelRoute{
		ClientModel: "probe", TargetModel: "gpt-4o", TargetProvider: "openai", IsActive: true,
	}); err != nil {
		t.Fatal(err)
	}

	protocols := []string{"openai-chat", "openai-responses", "anthropic", "gemini"}
	for _, protocol := range protocols {
		payload, _ := json.Marshal(gatewayTestRequest{Model: "probe", Protocol: protocol})
		req := httptest.NewRequest(http.MethodPost, "/api/gateway/test", bytes.NewReader(payload))
		req.RemoteAddr = "198.51.100.42:12345"
		req.Header.Set("User-Agent", "Fixture Browser/1.0")
		req.Header.Set("X-Forwarded-For", "203.0.113.42")
		w := httptest.NewRecorder()
		srv.HandleGatewayTest(w, req)
		var result gatewayTestResponse
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.OK {
			t.Fatalf("%s probe failed: %s", protocol, w.Body.String())
		}
	}
	var rows []models.RequestLog
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		rows, _ = srv.Monitor.GetLogsWithPagination(1, len(protocols), "Nexus Test Console")
		if len(rows) == len(protocols) {
			break
		}
	}
	if len(rows) != len(protocols) {
		t.Fatalf("found %d of %d test console logs", len(rows), len(protocols))
	}
	for _, row := range rows {
		if row.PeerIP != "198.51.100.42" || row.UserAgent != "Fixture Browser/1.0" || row.CallerID != 0 {
			t.Fatalf("incorrect console provenance: caller %d, peer %q, user agent %q", row.CallerID, row.PeerIP, row.UserAgent)
		}
	}
}

func TestProbeChecksActualOutput(t *testing.T) {
	for _, tc := range []struct {
		name                string
		protocol            ir.Protocol
		body                string
		stream, tools, pass bool
	}{
		{"two_embeddings", testEmbeddings, `{"data":[{"index":1,"embedding":[0]},{"index":0,"embedding":[0.5]}]}`, false, false, true},
		{"duplicate_index", testEmbeddings, `{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[2]}]}`, false, false, false},
		{"missing_coordinate", testEmbeddings, `{"data":[{"index":0,"embedding":[null]},{"index":1,"embedding":[0]}]}`, false, false, false},
		{"dimension_mismatch", testEmbeddings, `{"data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[1,2]}]}`, false, false, false},
		{"correct_rerank", testRerank, `{"results":[{"index":1,"relevance_score":0.9},{"index":0,"relevance_score":0.1}]}`, false, false, true},
		{"repeated_rerank", testRerank, `{"results":[{"index":1,"relevance_score":0.9},{"index":1,"relevance_score":0.1}]}`, false, false, false},
		{"wrong_winner", testRerank, `{"results":[{"index":0,"relevance_score":0.9},{"index":1,"relevance_score":0.1}]}`, false, false, false},
		{"empty_success", ir.ProtoOpenAIChat, `{"choices":[]}`, false, false, false},
		{"only_thoughts", ir.ProtoGemini, `{"candidates":[{"content":{"parts":[{"thought":true,"text":"hmm"}]}}]}`, false, false, false},
		{"anthropic_tool", ir.ProtoAnthropic, `{"content":[{"type":"tool_use","name":"get_weather","input":{"city":"Tokyo"}}]}`, false, true, true},
		{"wrong_city_for_default_prompt", ir.ProtoAnthropic, `{"content":[{"type":"tool_use","name":"get_weather","input":{"city":"Paris"}}]}`, false, true, false},
		{"false_tool", ir.ProtoOpenAIChat, `{"choices":[{"message":{"content":"get_weather({city:Tokyo})"}}]}`, false, true, false},
		{"incomplete_stream", ir.ProtoOpenAIChat, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\n", true, false, false},
		{"stream_error", ir.ProtoOpenAIChat, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: {\"error\":{\"message\":\"offline\"}}\n\n", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := gatewayTestResponse{OK: true, StatusCode: 200}
			var check *modelCheck
			if tc.tools {
				check = findCheck("tools")
			}
			checkTestResponse(tc.protocol, []byte(tc.body), tc.stream, check, &res)
			if res.OK != tc.pass || (!res.OK && res.Error == "") {
				t.Fatalf("%+v", res)
			}
		})
	}
	// Outside a check, whatever tool the model calls is its answer.
	res := gatewayTestResponse{OK: true, StatusCode: 200}
	checkTestResponse(ir.ProtoAnthropic, []byte(`{"content":[{"type":"tool_use","name":"get_weather","input":{"city":"Paris"}}]}`), false, nil, &res)
	if !res.OK || len(res.ToolCalls) != 1 || res.ToolCalls[0] != (testToolCall{"get_weather", `{"city":"Paris"}`}) {
		t.Errorf("%+v", res)
	}
}

func TestReasoningToolProbeAcrossProtocols(t *testing.T) {
	const model = "gpt-6.1-terra"
	const arguments = `{"city":"Tokyo"}`
	const response = `{"id":"resp_weather","status":"completed","output":[{"type":"function_call","id":"fc_1","call_id":"call_weather","name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"}]}`
	const stream = `data: {"type":"response.created","response":{"id":"resp_weather","status":"in_progress"}}

data: {"type":"response.output_item.added","item":{"type":"function_call","id":"fc_1","call_id":"call_weather","name":"get_weather","arguments":""}}

data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"city\":"}

data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"\"Tokyo\"}"}

data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_weather","name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"}}

data: {"type":"response.completed","response":{"id":"resp_weather","status":"completed","usage":{"input_tokens":57,"output_tokens":18}}}

`
	srv, _ := setupTestServer(t, &mockUpstreamBehavior{})
	var paths []string
	var client ir.Protocol
	srv.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			w.WriteString(`{"data":[{"id":"gpt-6.1-terra"}]}`)
			return w.Result(), nil
		}
		var body struct {
			Model           string
			ReasoningEffort string `json:"reasoning_effort"`
			Reasoning       struct{ Effort string }
			Tools           []struct{ Name, Type string }
			Stream          bool
			Store           *bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/v1/chat/completions":
			if body.ReasoningEffort != "medium" {
				t.Fatalf("unexpected Chat effort %q", body.ReasoningEffort)
			}
			w.WriteHeader(http.StatusBadRequest)
			w.WriteString(chatToolRefusal)
		case "/v1/responses":
			if r.URL.Host != "mock.openai" || body.Model != model || body.Reasoning.Effort != "medium" ||
				len(body.Tools) != 1 || body.Tools[0].Type != "function" || body.Tools[0].Name != "get_weather" {
				t.Fatalf("wrong Responses target, reasoning or tool: %s %+v", r.URL, body)
			}
			if client != ir.ProtoOpenAIResp && (body.Store == nil || *body.Store) {
				t.Fatal("stateless tool call did not set store:false on Responses")
			}
			if body.Stream {
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteString(stream)
			} else {
				w.WriteString(response)
			}
		default:
			t.Fatalf("unexpected upstream path %s", r.URL.Path)
		}
		return w.Result(), nil
	})
	p, _ := srv.Registry.Get("openai")
	if _, err := srv.Registry.Catalog().Refresh(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	refused := false // Chat is asked once, then known to refuse
	for _, proto := range []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic, ir.ProtoGemini} {
		for _, streaming := range []bool{false, true} {
			paths, client = nil, proto
			input, _ := json.Marshal(gatewayTestRequest{Protocol: string(proto), Model: model, Provider: "openai", Native: true, Tool: "function", Stream: streaming})
			w := httptest.NewRecorder()
			srv.HandleGatewayTest(w, httptest.NewRequest("POST", "/api/gateway/test", bytes.NewReader(input)))
			var result gatewayTestResponse
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			wantRoute := "translated:openai-responses"
			wantPaths := []string{"/v1/responses"}
			if proto == ir.ProtoOpenAIResp {
				wantRoute = "passthrough"
			} else if !refused {
				refused, wantPaths = true, []string{"/v1/chat/completions", "/v1/responses"}
			}
			if !result.OK || result.StatusCode != 200 || !slices.Equal(result.ToolCalls, []testToolCall{{"get_weather", arguments}}) || result.Route != wantRoute || !slices.Equal(paths, wantPaths) {
				t.Errorf("%s stream=%v: status=%d route=%q calls=%q upstream=%v error=%s", proto, streaming, result.StatusCode, result.Route, result.ToolCalls, paths, result.Error)
			}
		}
	}
}

func TestModelListDatesAndGeminiMethods(t *testing.T) {
	_, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	p := &provider.Provider{ID: "gemini", Enabled: true, NoKey: true, IncludeNonChat: true, Endpoints: provider.Endpoints{Gemini: "https://generativelanguage.googleapis.com/v1beta"}}
	client := &http.Client{Transport: rtFunc(func(*http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		_, _ = w.WriteString(`{"models":[{"name":"models/vision","supportedGenerationMethods":["generateContent"],"created":1600000000},{"name":"models/gemini-embedding-001","supportedGenerationMethods":["embedContent"]},{"name":"models/unknown"}]}`)
		return w.Result(), nil
	})}
	srv := New(provider.NewRegistryWithProviders(client, p), gdb, nil)
	warmCatalog(t, srv)
	list := func(handler http.HandlerFunc, key string) []map[string]any {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/", nil))
		var env map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		var rows []map[string]any
		if err := json.Unmarshal(env[key], &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	openai := list(srv.HandleOpenAIModelsList, "data")
	if openai[0]["created"] != float64(1600000000) || openai[1]["created"] != nil {
		t.Fatal(openai)
	}
	anth := list(srv.HandleAnthropicModelsList, "data")
	for _, m := range anth {
		if m["id"] == "gemini-embedding-001" && m["created_at"] != "2025-07-14T00:00:00Z" {
			t.Fatal(m)
		}
		if m["id"] == "unknown" && m["created_at"] != nil {
			t.Fatal(m)
		}
	}
	gem := list(srv.HandleGeminiModelsList, "models")
	if len(gem) != 2 {
		t.Fatal(gem)
	}
	for _, m := range gem {
		methods := m["supportedGenerationMethods"].([]any)
		if strings.Contains(m["name"].(string), "embedding") && !slices.Equal(methods, []any{"embedContent", "batchEmbedContents"}) {
			t.Fatal(m)
		}
	}
}

// Read-only handlers never preload catalogs. Seed the same state as startup.
func warmCatalog(t *testing.T, s *Server) {
	t.Helper()
	for _, p := range s.Registry.Available() {
		if _, err := s.Registry.Catalog().Refresh(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
}
