package server

import (
	"encoding/json"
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

var convProtocols = []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic, ir.ProtoGemini}

// convUpstream is one backend per protocol, each serving only its own; the model picks the backend.
type convUpstream struct {
	srv *Server
	// reply answers the next requests; nil answers a plain "ok" reply.
	reply func(proto ir.Protocol, stream bool) (status int, header map[string]string, body string)
	sent  []byte // the body of the last upstream request, nil when none was made
}

var convModels = map[ir.Protocol]string{
	ir.ProtoOpenAIChat: "deepseek-v4.1-flash", ir.ProtoOpenAIResp: "gpt-6-luna",
	ir.ProtoAnthropic: "claude-opus-5-6", ir.ProtoGemini: "gemini-4-hydrogen",
}

func newConvUpstream(t *testing.T) *convUpstream {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file:"+strings.ReplaceAll(t.Name(), "/", "_")+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{}); err != nil {
		t.Fatal(err)
	}
	up := &convUpstream{}
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		proto := ir.Protocol(strings.TrimSuffix(req.URL.Host, ".test"))
		up.sent, _ = io.ReadAll(req.Body)
		stream := strings.Contains(req.URL.Path, "streamGenerateContent") || strings.Contains(string(up.sent), `"stream":true`)
		reply := up.reply
		if reply == nil {
			reply = func(proto ir.Protocol, stream bool) (int, map[string]string, string) {
				return 200, nil, convOK[proto]
			}
		}
		status, header, body := reply(proto, stream)
		h := http.Header{"Content-Type": {"application/json"}}
		if strings.HasPrefix(body, "data:") {
			h.Set("Content-Type", "text/event-stream")
		}
		for k, v := range header {
			h.Set(k, v)
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	var ps []*provider.Provider
	for _, proto := range convProtocols {
		base := "http://" + string(proto) + ".test/v1"
		p := &provider.Provider{ID: "up-" + string(proto), Enabled: true, Timeout: 5 * time.Second,
			Native: []ir.Protocol{proto}, Prefer: proto, Keys: provider.NewKeyRing(false, "k-"+string(proto))}
		switch proto {
		case ir.ProtoOpenAIChat:
			p.Endpoints.OpenAIChat = base
		case ir.ProtoOpenAIResp:
			p.Endpoints.OpenAIResponses = base
		case ir.ProtoAnthropic:
			p.Endpoints.Anthropic = base
		case ir.ProtoGemini:
			p.Endpoints.Gemini = base
		}
		ps = append(ps, p)
	}
	up.srv = New(provider.NewRegistryWithProviders(client, ps...), gdb, nil)
	for proto, model := range convModels {
		_ = routingtest.Member(gdb, &models.ModelRoute{ClientModel: model, TargetProvider: "up-" + string(proto), TargetModel: model, IsActive: true})
	}
	return up
}

// call sends body in the client's protocol to the backend that speaks target.
func (up *convUpstream) call(client, target ir.Protocol, stream bool, body map[string]any) *httptest.ResponseRecorder {
	up.sent = nil
	up.srv.Cooldown.Clear("up-" + string(target))
	model, path, handle := convModels[target], "", up.srv.HandleOpenAIChat
	full := map[string]any{}
	for k, v := range body {
		full[k] = v
	}
	if client != ir.ProtoGemini {
		full["model"], full["stream"] = model, stream
	}
	switch client {
	case ir.ProtoOpenAIChat:
		path = "/v1/chat/completions"
	case ir.ProtoOpenAIResp:
		path, handle = "/v1/responses", up.srv.HandleOpenAIResponses
	case ir.ProtoAnthropic:
		path, handle = "/v1/messages", up.srv.HandleAnthropicMessages
	case ir.ProtoGemini:
		path, handle = "/v1beta/models/"+model+":"+map[bool]string{true: "streamGenerateContent", false: "generateContent"}[stream], up.srv.HandleGeminiModels
	}
	raw, _ := json.Marshal(full)
	rec := httptest.NewRecorder()
	handle(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw))))
	return rec
}

func sseEvents(events ...string) string {
	return "data: " + strings.Join(events, "\n\ndata: ") + "\n\n"
}

const convUsage = `"usage":{"input_tokens":3,"output_tokens":1}`

var convOK = map[ir.Protocol]string{
	ir.ProtoOpenAIChat: chatContent + chatFinish + chatDone,
	ir.ProtoOpenAIResp: sseEvents(`{"type":"response.created","response":{"id":"resp_1"}}`,
		`{"type":"response.output_text.delta","item_id":"m1","output_index":0,"delta":"hello"}`,
		`{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[{"type":"message","id":"m1","content":[{"type":"output_text","text":"hello"}]}],`+convUsage+`}}`),
	ir.ProtoAnthropic: sseEvents(`{"type":"message_start","message":{"id":"msg_1","model":"m",`+convUsage+`}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`, `{"type":"message_stop"}`),
	ir.ProtoGemini: sseEvents(`{"responseId":"g1","candidates":[{"index":0,"content":{"role":"model","parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":1}}`),
}

var convHello = map[ir.Protocol]map[string]any{
	ir.ProtoOpenAIChat: {"messages": []any{map[string]any{"role": "user", "content": "hi"}}},
	ir.ProtoOpenAIResp: {"input": "hi"},
	ir.ProtoAnthropic:  {"max_tokens": 32000, "messages": []any{map[string]any{"role": "user", "content": "hi"}}},
	ir.ProtoGemini:     {"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "hi"}}}}},
}

// respItem is a Responses stream that carries item the way done says: with deltas before it, only in
// output_item.done, or only in the final response.
func respItem(item string, deltas ...string) map[string]string {
	created := `{"type":"response.created","response":{"id":"resp_1"}}`
	completed := func(output string) string {
		return `{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[` + output + `],` + convUsage + `}}`
	}
	done := `{"type":"response.output_item.done","output_index":0,"item":` + item + `}`
	streamed := append([]string{created}, deltas...)
	return map[string]string{
		"streamed":  sseEvents(append(streamed, done, completed(item))...),
		"item.done": sseEvents(created, done, completed("")),
		"completed": sseEvents(created, completed(item)),
	}
}

func TestResponsesOutputReachesEveryClient(t *testing.T) {
	up := newConvUpstream(t)
	for name, c := range map[string]struct {
		forms map[string]string
		want  string
	}{
		"text": {respItem(`{"type":"message","id":"m1","content":[{"type":"output_text","text":"WHOLE"}]}`,
			`{"type":"response.output_text.delta","item_id":"m1","output_index":0,"delta":"WHOLE"}`), "WHOLE"},
		"refusal": {respItem(`{"type":"message","id":"m1","content":[{"type":"refusal","refusal":"NOPE"}]}`,
			`{"type":"response.refusal.delta","item_id":"m1","output_index":0,"delta":"NOPE"}`), "NOPE"},
		"custom": {respItem(`{"type":"custom_tool_call","id":"ctc_1","call_id":"call_c","name":"apply_patch","input":"PATCHBODY"}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"custom_tool_call","id":"ctc_1","call_id":"call_c","name":"apply_patch","input":""}}`,
			`{"type":"response.custom_tool_call_input.delta","item_id":"ctc_1","output_index":0,"delta":"PATCH"}`,
			`{"type":"response.custom_tool_call_input.delta","item_id":"ctc_1","output_index":0,"delta":"BODY"}`), "apply_patch"},
		"function": {respItem(`{"type":"function_call","id":"fc_1","call_id":"call_f","name":"lookup","arguments":"{\"q\":1}"}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_f","name":"lookup","arguments":""}}`,
			`{"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":0,"delta":"{\"q\":1}"}`), "lookup"},
		"shell": {respItem(`{"type":"local_shell_call","id":"ls_1","call_id":"call_s","action":{"type":"exec","command":["LSCMD"]}}`), "LSCMD"},
	} {
		for form, body := range c.forms {
			up.reply = func(ir.Protocol, bool) (int, map[string]string, string) { return 200, nil, body }
			for _, client := range convProtocols {
				for _, stream := range []bool{true, false} {
					if client == ir.ProtoOpenAIResp && !stream {
						continue // passthrough of a JSON body, not of this stream
					}
					rec := up.call(client, ir.ProtoOpenAIResp, stream, convHello[client])
					out := rec.Body.String()
					if rec.Code != 200 || !strings.Contains(out, c.want) {
						t.Errorf("%s/%s to %s (stream=%v): %d %s", name, form, client, stream, rec.Code, out)
					}
					if client != ir.ProtoOpenAIResp && strings.Count(out, c.want) != 1 {
						t.Errorf("%s/%s to %s (stream=%v) repeats the content: %s", name, form, client, stream, out)
					}
					if client == ir.ProtoOpenAIResp && out != body {
						t.Errorf("%s/%s must pass through unchanged, got %s", name, form, out)
					}
				}
			}
		}
	}
}

func TestOpaqueItemCountsOnlyInPassthrough(t *testing.T) {
	up := newConvUpstream(t)
	body := respItem(`{"type":"image_generation_call","id":"ig_1","result":"IMG"}`)["streamed"]
	up.reply = func(ir.Protocol, bool) (int, map[string]string, string) { return 200, nil, body }
	if rec := up.call(ir.ProtoOpenAIResp, ir.ProtoOpenAIResp, true, convHello[ir.ProtoOpenAIResp]); rec.Body.String() != body {
		t.Fatalf("passthrough must deliver an item it does not know: %d %s", rec.Code, rec.Body)
	}
	if rec := up.call(ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, false, convHello[ir.ProtoOpenAIChat]); rec.Code != 502 {
		t.Fatalf("a chat client got nothing, so the reply is empty: %d %s", rec.Code, rec.Body)
	}
}

func TestRefusalIsAnAnswer(t *testing.T) {
	up := newConvUpstream(t)
	refusals := map[ir.Protocol]string{
		ir.ProtoAnthropic: sseEvents(`{"type":"message_start","message":{"id":"msg_1","model":"m",`+convUsage+`}}`,
			`{"type":"message_delta","delta":{"stop_reason":"refusal"},"usage":{"output_tokens":1}}`, `{"type":"message_stop"}`),
		ir.ProtoGemini: sseEvents(`{"promptFeedback":{"blockReason":"PROHIBITED_CONTENT"},"usageMetadata":{"promptTokenCount":3}}`),
	}
	marks := map[ir.Protocol]string{
		ir.ProtoOpenAIChat: `"finish_reason":"content_filter"`, ir.ProtoOpenAIResp: `"reason":"content_filter"`,
		ir.ProtoAnthropic: `"stop_reason":"refusal"`, ir.ProtoGemini: `"finishReason":"SAFETY"`,
	}
	for target, body := range refusals {
		up.reply = func(ir.Protocol, bool) (int, map[string]string, string) { return 200, nil, body }
		for _, client := range convProtocols {
			for _, stream := range []bool{true, false} {
				if client == target && !stream {
					continue
				}
				mark := marks[client]
				if client == target {
					mark = body
				}
				rec := up.call(client, target, stream, convHello[client])
				if rec.Code != 200 || !strings.Contains(rec.Body.String(), mark) {
					t.Errorf("%s refusal to %s (stream=%v): %d %s", target, client, stream, rec.Code, rec.Body)
				}
				if active, _, _ := up.srv.Cooldown.IsCoolingDown("up-" + string(target)); active {
					t.Errorf("a refusal must not cool %s down", target)
				}
			}
		}
	}
}

func chatToolReply(calls ...string) string {
	var evs []string
	for _, c := range calls {
		evs = append(evs, `{"id":"c1","model":"m","choices":[{"index":0,"delta":{"tool_calls":[`+c+`]}}]}`)
	}
	return sseEvents(append(evs, `{"id":"c1","model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`, `[DONE]`)...)
}

func TestToolCallsTheClientCanRun(t *testing.T) {
	up := newConvUpstream(t)
	reply := ""
	up.reply = func(ir.Protocol, bool) (int, map[string]string, string) { return 200, nil, reply }
	anthropic := func(stream bool) string {
		return up.call(ir.ProtoAnthropic, ir.ProtoOpenAIChat, stream, convHello[ir.ProtoAnthropic]).Body.String()
	}

	reply = chatToolReply(`{"index":0,"id":"call_a","type":"function","function":{"name":"f1","arguments":"{\"a\":1}"}}`,
		`{"index":1,"id":"call_a","type":"function","function":{"name":"f2","arguments":"{\"b\":2}"}}`)
	for _, stream := range []bool{true, false} {
		out := anthropic(stream)
		if strings.Count(out, `"id":"call_a"`) != 1 || strings.Count(out, `"id":"call_a_dup`) != 1 {
			t.Errorf("two calls must have two ids (stream=%v): %s", stream, out)
		}
	}
	if anthropic(false) != anthropic(false) {
		t.Error("the new id must be the same every time, or the prompt cache misses")
	}

	nameless := `{"index":0,"id":"call_a","type":"function","function":{"name":"","arguments":"{\"a\":1}"}}`
	reply = `data: {"id":"c1","model":"m","choices":[{"index":0,"delta":{"content":"hello"}}]}` + "\n\n" + chatToolReply(nameless)
	for _, stream := range []bool{true, false} {
		if out := anthropic(stream); strings.Contains(out, "tool_use") || !strings.Contains(out, "hello") || !strings.Contains(out, `"stop_reason":"end_turn"`) {
			t.Errorf("a call without a name must be dropped and the reply end as text (stream=%v): %s", stream, out)
		}
	}
	reply = chatToolReply(nameless)
	if rec := up.call(ir.ProtoAnthropic, ir.ProtoOpenAIChat, false, convHello[ir.ProtoAnthropic]); rec.Code != 502 || !strings.Contains(rec.Body.String(), "without producing any content") {
		t.Errorf("a nameless call alone is an empty reply: %d %s", rec.Code, rec.Body)
	}
}

func TestRetryAfterReachesTheClient(t *testing.T) {
	up := newConvUpstream(t)
	limited := `{"error":{"message":"SLOW DOWN","type":"rate_limit_error","code":"rate_limit_exceeded"}}`
	for _, c := range []struct {
		name, body string
		status     int
		header     map[string]string
		wantStatus int
		wantRetry  string
	}{
		{"header", limited, 429, map[string]string{"Retry-After": "7"}, 429, "7"},
		{"google body", `{"error":{"code":429,"message":"SLOW DOWN","status":"RESOURCE_EXHAUSTED","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"7.4s"}]}}`, 429, nil, 429, "8"},
		{"first event, number", sseEvents(`{"error":{"message":"SLOW DOWN","code":429}}`), 200, nil, 429, ""},
		{"first event, word", sseEvents(`{"type":"error","error":{"message":"SLOW DOWN","type":"rate_limit_error"}}`), 200, nil, 429, ""},
		{"first event, unknown", sseEvents(`{"error":{"message":"SLOW DOWN","code":"odd"}}`), 200, nil, 502, ""},
		{"plain JSON", `{"error":{"message":"SLOW DOWN","code":429}}`, 200, nil, 429, ""},
	} {
		up.reply = func(ir.Protocol, bool) (int, map[string]string, string) { return c.status, c.header, c.body }
		for _, client := range convProtocols {
			rec := up.call(client, ir.ProtoOpenAIChat, true, convHello[client])
			if rec.Code != c.wantStatus || rec.Header().Get("Retry-After") != c.wantRetry || !strings.Contains(rec.Body.String(), "SLOW DOWN") {
				t.Errorf("%s to %s: %d Retry-After=%q %s", c.name, client, rec.Code, rec.Header().Get("Retry-After"), rec.Body)
			}
		}
	}
}
