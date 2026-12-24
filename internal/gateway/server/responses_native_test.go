package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

type upstreamCall struct {
	host, path string
	body       map[string]any
}

const chatToolRefusal = `{"error":{"type":"invalid_request_error","message":"Function tools with reasoning_effort are not supported for gpt-6.1-terra in /v1/chat/completions. To use function tools, use /v1/responses or set reasoning_effort to 'none'."}}`

// The same refusal as OpenAI worded it on 2026-12-24.
const chatToolRefusalReworded = `{"error":{"type":"invalid_request_error","message":"On this model, function tools conflict with the requested 'reasoning_effort' in Chat Completions. To disable reasoning in Chat, set 'reasoning_effort' to 'none'. For reasoning across tool turns, check whether /v1/responses supports your model and settings."}}`

const chatWeatherTools = `[{"type":"function","function":{"name":"get_weather","parameters":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}}]`

// respMock answers Responses (JSON or SSE) and Chat requests, recording each call. refuse makes a
// host's /responses answer 400 "Unsupported input item".
type respMock struct {
	mu     sync.Mutex
	calls  []upstreamCall
	refuse map[string]bool
	n      int
}

func (m *respMock) last(host string) upstreamCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.calls) - 1; i >= 0; i-- {
		if m.calls[i].host == host {
			return m.calls[i]
		}
	}
	return upstreamCall{}
}

func (m *respMock) roundTrip(req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	m.mu.Lock()
	m.calls = append(m.calls, upstreamCall{host: req.URL.Host, path: req.URL.Path, body: body})
	m.n++
	id := "resp_" + req.URL.Host + "_" + itoa(m.n)
	refuse := m.refuse[req.URL.Host]
	m.mu.Unlock()

	rec := httptest.NewRecorder()
	stream, _ := body["stream"].(bool)
	switch {
	case strings.HasSuffix(req.URL.Path, "/responses") && refuse:
		rec.Header().Set("Content-Type", "application/json")
		rec.WriteHeader(400)
		_, _ = rec.WriteString(`{"error":{"message":"Unsupported input item: agent_message","type":"invalid_request_error"}}`)
	case strings.HasSuffix(req.URL.Path, "/responses") && stream:
		rec.Header().Set("Content-Type", "text/event-stream")
		_, _ = rec.WriteString("event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"" + id + "\",\"model\":\"m\",\"status\":\"in_progress\"}}\n\n" +
			"event: response.output_item.added\ndata: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"message\",\"id\":\"msg_1\",\"role\":\"assistant\",\"content\":[]}}\n\n" +
			"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"msg_1\",\"output_index\":0,\"content_index\":0,\"delta\":\"answer from " + req.URL.Host + "\"}\n\n" +
			"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"" + id + "\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"id\":\"msg_1\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"answer from " + req.URL.Host + "\"}]}],\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n")
	case strings.HasSuffix(req.URL.Path, "/responses"):
		rec.Header().Set("Content-Type", "application/json")
		_, _ = rec.WriteString(`{"id":"` + id + `","object":"response","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"answer from ` + req.URL.Host + `"}]}],"usage":{"input_tokens":3,"output_tokens":2}}`)
	default: // chat completions (translated attempts always stream)
		rec.Header().Set("Content-Type", "text/event-stream")
		_, _ = rec.WriteString("data: {\"id\":\"c1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"chat from " + req.URL.Host + "\"}}]}\n\n" +
			"data: {\"id\":\"c1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}
	res := rec.Result()
	res.Request = req
	return res, nil
}

// setupResponsesServer: "oa" is stateful (like OpenAI), "ds" is a stateless native Responses
// backend (like DeepSeek/Ollama/OpenRouter); both serve model "m" (oa first).
func setupResponsesServer(t *testing.T, m *respMock) *Server {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	_ = gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{})
	mk := func(id string, stateful bool) *provider.Provider {
		base := "http://" + id + ".test/v1"
		return &provider.Provider{
			ID: id, Enabled: true, ResponsesStateful: stateful,
			Endpoints: provider.Endpoints{OpenAIChat: base, OpenAIResponses: base},
			Native:    []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp},
			Prefer:    ir.ProtoOpenAIChat,
			Keys:      provider.NewKeyRing(false, id+"-key"),
		}
	}
	srv := New(provider.NewRegistryWithProviders(&http.Client{Transport: rtFunc(m.roundTrip)}, mk("oa", true), mk("ds", false)), gdb, nil)
	_ = routingtest.Member(gdb, &models.ModelRoute{ClientModel: "m", TargetProvider: "oa", TargetModel: "m", Priority: 0, IsActive: true})
	_ = routingtest.Member(gdb, &models.ModelRoute{ClientModel: "m", TargetProvider: "ds", TargetModel: "m", Priority: 1, IsActive: true})
	return srv
}

func respCall(t *testing.T, srv *Server, provider, body string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	if provider != "" {
		req.Header.Set("X-Nexus-Provider", provider)
	}
	rec := httptest.NewRecorder()
	srv.HandleOpenAIResponses(rec, req)
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out.ID
}

func inputText(c upstreamCall) string {
	b, _ := json.Marshal(c.body["input"])
	return string(b)
}

func TestChatToolRefusalBoundaries(t *testing.T) {
	const invalidSchema = `{"error":{"message":"Invalid function schema"}}`
	const success = `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`
	for _, tc := range []struct {
		name, backend, reply, effort string
		withTools, private           bool
		status                       int
	}{
		{"unrelated_400", "openai", invalidSchema, "medium", true, false, 400},
		{"chat_only", "deepseek", chatToolRefusal, "medium", true, false, 400},
		{"private_chat", "openai", chatToolRefusal, "medium", true, true, 400},
		{"no_tools", "openai", chatToolRefusal, "medium", false, false, 400},
		{"working_chat", "openai", success, "none", true, false, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := setupTestServer(t, &mockUpstreamBehavior{})
			handler := srv.HandleOpenAIChat
			if tc.private {
				p, _ := srv.Registry.Get("openai")
				p.Endpoints.OpenAIChat = "https://api.openai.com/v1"
				handler = srv.HandleFirstPartyOpenAIChat
			}
			posts := 0
			srv.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				if r.Method == http.MethodGet {
					w.WriteString(`{"data":[]}`)
					return w.Result(), nil
				}
				posts++
				if r.URL.Path != "/v1/chat/completions" {
					t.Fatalf("unexpected retry to %s", r.URL.Path)
				}
				var sent struct {
					Effort string `json:"reasoning_effort"`
				}
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent.Effort != tc.effort {
					t.Fatalf("Chat reasoning effort = %q, want %q (decode error %v)", sent.Effort, tc.effort, err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				w.WriteString(tc.reply)
				return w.Result(), nil
			})
			body := map[string]any{"model": "gpt-6.1-terra", "reasoning_effort": tc.effort, "messages": []map[string]string{{"role": "user", "content": "Weather?"}}}
			if tc.withTools {
				body["tools"] = json.RawMessage(chatWeatherTools)
			}
			payload, _ := json.Marshal(body)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(payload))
			req.Header.Set("X-Nexus-Provider", tc.backend)
			rec := httptest.NewRecorder()
			handler(rec, req)
			if posts != 1 || rec.Code != tc.status {
				t.Fatalf("posts=%d, status=%d, body=%s", posts, rec.Code, rec.Body.String())
			}
			if tc.status == 400 {
				var want, got struct{ Error struct{ Message string } }
				if json.Unmarshal([]byte(tc.reply), &want) != nil || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Error.Message != want.Error.Message {
					t.Fatalf("original refusal lost: %s", rec.Body.String())
				}
			}
		})
	}
}

func TestChatToolRetryPreservesToolHistoryAndOptions(t *testing.T) {
	for _, refusal := range []string{chatToolRefusal, chatToolRefusalReworded} {
		srv, _ := setupTestServer(t, &mockUpstreamBehavior{})
		upstream := &respMock{}
		srv.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			if r.Method == http.MethodGet {
				w.WriteString(`{"data":[]}`)
				return w.Result(), nil
			}
			if r.URL.Path == "/v1/chat/completions" {
				w.WriteHeader(http.StatusBadRequest)
				w.WriteString(refusal)
				return w.Result(), nil
			}
			return upstream.roundTrip(r)
		})
		body := `{"model":"gpt-6.1-terra","reasoning_effort":"high","store":true,"tools":` + chatWeatherTools + `,
		"messages":[{"role":"user","content":"Weather?"},
		{"role":"assistant","tool_calls":[{"id":"call_weather","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"}}]},
		{"role":"tool","tool_call_id":"call_weather","content":"18 C"}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("X-Nexus-Provider", "openai")
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "answer from mock.openai") {
			t.Fatalf("Chat response: %d %s", rec.Code, rec.Body.String())
		}
		call := upstream.last("mock.openai")
		reasoning, _ := call.body["reasoning"].(map[string]any)
		input := inputText(call)
		if call.path != "/v1/responses" || call.body["store"] != true || reasoning["effort"] != "high" ||
			!strings.Contains(input, `"type":"function_call_output"`) || !strings.Contains(input, `"output":"18 C"`) || strings.Count(input, `"call_id":"call_weather"`) != 2 {
			t.Fatalf("Responses retry lost Chat options or tool history: %+v", call)
		}
	}
}

// Chat's refusal of tools with reasoning is remembered per model, and only for requests it applies to.
func TestChatToolRefusalIsRemembered(t *testing.T) {
	srv, _ := setupTestServer(t, &mockUpstreamBehavior{})
	upstream := &respMock{}
	var paths []string
	srv.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if r.Method == http.MethodGet {
			w.WriteString(`{"data":[]}`)
			return w.Result(), nil
		}
		paths = append(paths, strings.TrimPrefix(r.URL.Path, "/v1/"))
		if r.URL.Path != "/v1/chat/completions" {
			return upstream.roundTrip(r)
		}
		var sent struct {
			Effort string `json:"reasoning_effort"`
			Tools  []any
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		if len(sent.Tools) > 0 && sent.Effort != "none" {
			w.WriteHeader(http.StatusBadRequest)
			w.WriteString(chatToolRefusalReworded)
			return w.Result(), nil
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteString(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
		return w.Result(), nil
	})
	const tools, both = `,"tools":` + chatWeatherTools, "chat/completions responses"
	for _, c := range []struct{ name, model, options, want string }{
		{"first", "gpt-6-luna", tools + `,"reasoning_effort":"high"`, both},
		{"again", "gpt-6-luna", tools + `,"reasoning_effort":"high"`, "responses"},
		{"default effort", "gpt-6-luna", tools, "responses"},
		{"reasoning off", "gpt-6-luna", tools + `,"reasoning_effort":"none"`, "chat/completions"},
		{"no tools", "gpt-6-luna", `,"reasoning_effort":"high"`, "chat/completions"},
		{"another model", "gpt-6.1-terra", tools + `,"reasoning_effort":"high"`, both},
		{"default off", "gpt-6-luna", tools, "chat/completions"},
	} {
		if c.name == "default off" {
			srv.efforts.values["luna"] = "none"
		}
		paths = nil
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(
			`{"model":"`+c.model+`","messages":[{"role":"user","content":"Weather?"}]`+c.options+`}`))
		req.Header.Set("X-Nexus-Provider", "openai")
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, req)
		if got := strings.Join(paths, " "); rec.Code != 200 || got != c.want {
			t.Errorf("%s: went to %q, want %q (%d %s)", c.name, got, c.want, rec.Code, rec.Body)
		}
	}
}

func TestNativeResponsesContinuationsAcrossStatefulAndStatelessBackends(t *testing.T) {
	m := &respMock{refuse: map[string]bool{}}
	srv := setupResponsesServer(t, m)

	// Turn 1 on the stateless backend: plain native passthrough.
	rec, id1 := respCall(t, srv, "ds", `{"model":"m","input":"My name is Zed."}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "passthrough" || m.last("ds.test").path != "/v1/responses" {
		t.Fatalf("turn 1: %d %q %s", rec.Code, rec.Header().Get("X-Nexus-Route"), rec.Body.String())
	}

	// Turn 2 continues on the stateless backend: the gateway expands the conversation and never
	// sends previous_response_id (DeepSeek/Ollama would silently drop the context).
	rec, id2 := respCall(t, srv, "ds", `{"model":"m","previous_response_id":"`+id1+`","input":"What is my name?"}`)
	c := m.last("ds.test")
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "translated:openai-responses" ||
		c.body["previous_response_id"] != nil || !strings.Contains(inputText(c), "My name is Zed.") || !strings.Contains(inputText(c), "answer from ds.test") {
		t.Fatalf("turn 2 must be expanded: %d %q body=%v", rec.Code, rec.Header().Get("X-Nexus-Route"), c.body)
	}

	// Turn 3 moves to the stateful backend: it did not issue id2, so it gets the history too.
	rec, id3 := respCall(t, srv, "oa", `{"model":"m","previous_response_id":"`+id2+`","input":"And again?"}`)
	c = m.last("oa.test")
	if rec.Code != 200 || c.body["previous_response_id"] != nil || !strings.Contains(inputText(c), "What is my name?") {
		t.Fatalf("turn 3 on a stateful backend for a foreign id must be expanded: %v", c.body)
	}

	// Turn 4 stays on the stateful backend that issued id3: raw passthrough with the id.
	rec, id4 := respCall(t, srv, "oa", `{"model":"m","previous_response_id":"`+id3+`","input":"Once more."}`)
	c = m.last("oa.test")
	if rec.Code != 200 || c.body["previous_response_id"] != id3 || rec.Header().Get("X-Nexus-Route") != "passthrough" {
		t.Fatalf("turn 4 must pass the stateful backend's own id through: %v", c.body)
	}

	// Turn 5 fails over to the stateless backend: the history saved for the passthrough turn 4
	// includes every earlier turn, not just turn 4's new input.
	_, _ = respCall(t, srv, "ds", `{"model":"m","previous_response_id":"`+id4+`","input":"Last."}`)
	c = m.last("ds.test")
	for _, want := range []string{"My name is Zed.", "What is my name?", "And again?", "Once more.", "Last."} {
		if !strings.Contains(inputText(c), want) {
			t.Fatalf("turn 5 history misses %q: %s", want, inputText(c))
		}
	}

	// An id the gateway never saw cannot be expanded for a stateless backend.
	if rec, _ := respCall(t, srv, "ds", `{"model":"m","previous_response_id":"resp_unknown","input":"x"}`); rec.Code != 400 {
		t.Fatalf("unknown id on a stateless backend must be refused, got %d", rec.Code)
	}
}

func TestNativeResponsesShapeRefusalFallsBackToChat(t *testing.T) {
	m := &respMock{refuse: map[string]bool{"ds.test": true}}
	srv := setupResponsesServer(t, m)
	body := `{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"},{"type":"input_image","image_url":"data:image/png;base64,iVBORw0KGgo=","detail":"original"}]}]}`

	rec, _ := respCall(t, srv, "ds", body)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "translated:openai-chat" || !strings.Contains(rec.Body.String(), "chat from ds.test") {
		t.Fatalf("refused shape must be retried through Chat on the same backend: %d %q %s", rec.Code, rec.Header().Get("X-Nexus-Route"), rec.Body.String())
	}
	m.mu.Lock()
	var first upstreamCall
	for _, c := range m.calls {
		if c.host == "ds.test" && strings.HasSuffix(c.path, "/responses") {
			first = c
			break
		}
	}
	before := len(m.calls)
	m.mu.Unlock()
	if !strings.Contains(inputText(first), `"detail":"high"`) || strings.Contains(inputText(first), `"original"`) {
		t.Fatalf("image detail original must go as high to a non-OpenAI Responses API: %s", inputText(first))
	}

	// The refusal is remembered: the next request goes straight to Chat.
	_, _ = respCall(t, srv, "ds", body)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.calls) != before+1 || !strings.HasSuffix(m.calls[len(m.calls)-1].path, "/chat/completions") {
		t.Fatalf("expected one direct chat call after the remembered refusal, got %+v", m.calls[before:])
	}
}

func TestNativeResponsesStreamingPassthrough(t *testing.T) {
	m := &respMock{refuse: map[string]bool{}}
	srv := setupResponsesServer(t, m)
	rec, _ := respCall(t, srv, "ds", `{"model":"m","stream":true,"input":"hi"}`)
	out := rec.Body.String()
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "passthrough" || !strings.Contains(out, "response.completed") || strings.Contains(out, "upstream_incomplete") {
		t.Fatalf("native Responses stream must pass through complete: %d %s", rec.Code, out)
	}
	// The streamed turn was stored, so a continuation on a stateless backend can be expanded.
	var id string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"response.completed"`) {
			var ev struct {
				Response struct {
					ID string `json:"id"`
				} `json:"response"`
			}
			_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev)
			id = ev.Response.ID
		}
	}
	if _, ok := srv.RespStore.Lookup(id); !ok || srv.RespStore.Maker(id) != "ds" {
		t.Fatalf("streamed passthrough turn %q not stored with its maker", id)
	}
}
