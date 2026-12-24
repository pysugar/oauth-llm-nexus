package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestReadAnswer(t *testing.T) {
	for _, tc := range []struct {
		proto         ir.Protocol
		body          string
		answered, cut bool
	}{
		{ir.ProtoOpenAIChat, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"hi"}}]}`, true, false},
		{ir.ProtoOpenAIChat, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"","reasoning_content":"hm"}}]}`, false, false},
		{ir.ProtoOpenAIChat, `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":null,"refusal":null}}]}`, false, true},
		{ir.ProtoOpenAIChat, `{"choices":[{"finish_reason":"stop","message":{"content":null,"tool_calls":[{"id":"a"}]}}]}`, true, false},
		{ir.ProtoOpenAIChat, `{"choices":[{"finish_reason":"content_filter","message":{"content":""}}]}`, true, false},
		{ir.ProtoOpenAIResp, `{"status":"completed","output":[{"type":"reasoning"}]}`, false, false},
		{ir.ProtoOpenAIResp, `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"reasoning"}]}`, false, true},
		{ir.ProtoOpenAIResp, `{"status":"completed","output":[{"type":"message","content":[{"type":"refusal","refusal":"no"}]}]}`, true, false},
		{ir.ProtoOpenAIResp, `{"status":"completed","output":[{"type":"image_generation_call"}]}`, true, false},
		{ir.ProtoOpenAIResp, `{"status":"queued","output":[]}`, true, false},
		{ir.ProtoAnthropic, `{"stop_reason":"max_tokens","content":[{"type":"thinking","thinking":"hm"}]}`, false, true},
		{ir.ProtoAnthropic, `{"stop_reason":"tool_use","content":[{"type":"tool_use"}]}`, true, false},
		{ir.ProtoAnthropic, `{"stop_reason":"refusal","content":[]}`, true, false},
		{ir.ProtoGemini, `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"hm","thought":true}]}}]}`, false, true},
		{ir.ProtoGemini, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"functionCall":{"name":"f"}}]}}]}`, true, false},
		{ir.ProtoGemini, `{"promptFeedback":{"blockReason":"SAFETY"}}`, true, false},
	} {
		if answered, cut := readAnswer(tc.proto, []byte(tc.body)); answered != tc.answered || cut != tc.cut {
			t.Errorf("%s %s: %v %v", tc.proto, tc.body, answered, cut)
		}
	}
}

// A backend that spends its reply on reasoning loses its turn to the next one, gets one more try
// with a larger limit when the limit was the cause, and is quoted as it came when nothing helps.
func TestReplyWithoutAnswer(t *testing.T) {
	type call struct {
		host  string
		limit float64
	}
	var calls []call
	needs := 0.0 // the reply limit from which backend a answers
	bAnswers := true
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stream bool
			Limit  float64 `json:"max_tokens"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		host := strings.Split(r.URL.Path, "/")[1]
		calls = append(calls, call{host, body.Limit})
		think, text, finish := "hm from "+host, "", "stop"
		if needs > 0 {
			finish = "length"
		}
		if host == "b" && bAnswers || host == "a" && needs > 0 && body.Limit >= needs {
			text, finish = "ok from "+host, "stop"
		}
		if host == "hidden" {
			think = ""
		}
		if body.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":%q,\"content\":%q}}]}\n\n", think, text)
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":%q}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":40}}\n\ndata: [DONE]\n\n", finish)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"c","choices":[{"index":0,"message":{"role":"assistant","reasoning_content":%q,"content":%q},"finish_reason":%q}],"usage":{"prompt_tokens":3,"completion_tokens":40}}`, think, text, finish)
	}))
	defer upstream.Close()
	backend := func(id string) *provider.Provider {
		return &provider.Provider{ID: id, Enabled: true, NoKey: true, StaticModels: []string{"m"}, Endpoints: provider.Endpoints{OpenAIChat: upstream.URL + "/" + id}}
	}
	run := func(path, body string, ids ...string) *httptest.ResponseRecorder {
		t.Helper()
		calls = nil
		_, g := setupTestServer(t, &mockUpstreamBehavior{})
		var ps []*provider.Provider
		for _, id := range ids {
			ps = append(ps, backend(id))
		}
		s := New(provider.NewRegistryWithProviders(upstream.Client(), ps...), g, nil)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		if path == "/v1/messages" {
			s.HandleAnthropicMessages(rec, req)
		} else {
			s.HandleOpenAIChat(rec, req)
		}
		return rec
	}
	expect := func(rec *httptest.ResponseRecorder, code int, from, text string, want ...call) {
		t.Helper()
		if rec.Code != code || rec.Header().Get("X-Nexus-Provider") != from || !strings.Contains(rec.Body.String(), text) || fmt.Sprint(calls) != fmt.Sprint(want) {
			t.Fatalf("got %d from %q after %v: %s", rec.Code, rec.Header().Get("X-Nexus-Provider"), calls, rec.Body)
		}
	}
	const chat, claude = "/v1/chat/completions", "/v1/messages"
	plain, translated := `{"model":"m","messages":[{"role":"user","content":"hi"}]}`, `{"model":"m","max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`

	// Passthrough and translated replies both move on to a backend that answers.
	expect(run(chat, plain, "a", "b"), 200, "b", "ok from b", call{"a", 0}, call{"b", 0})
	expect(run(claude, translated, "a", "b"), 200, "b", "ok from b", call{"a", 100}, call{"b", 100})
	// Without a better one the client gets the first reply.
	bAnswers = false
	expect(run(chat, plain, "a", "b"), 200, "a", "hm from a", call{"a", 0}, call{"b", 0})
	expect(run(claude, translated, "a"), 200, "a", "hm from a", call{"a", 100})

	// Cut off by the limit: once more with room, before trying anyone else.
	needs = 1000
	room := float64(ir.EffortToBudget("high"))
	expect(run(claude, translated, "a", "b"), 200, "a", "ok from a", call{"a", 100}, call{"a", 100 + room})
	expect(run(chat, plain, "a"), 200, "a", "ok from a", call{"a", 0}, call{"a", 40 + room})
	// Only once, and not when the client chose the reasoning itself.
	needs = 1e9
	expect(run(claude, translated, "a"), 200, "a", "hm from a", call{"a", 100}, call{"a", 100 + room})
	expect(run(chat, `{"model":"m","max_tokens":100,"reasoning_effort":"low","messages":[{"role":"user","content":"hi"}]}`, "a"), 200, "a", "hm from a", call{"a", 100})
	// A stream whose reasoning stayed hidden has sent nothing yet, so it can be tried again too.
	rec := run(chat, `{"model":"m","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"hi"}]}`, "hidden")
	if len(calls) != 2 || calls[1].limit != 100+room || !strings.Contains(rec.Body.String(), "without producing any content") {
		t.Fatalf("%v %s", calls, rec.Body)
	}
	// Reasoning the client has already seen stays, and the stream ends as the backend ended it.
	rec = run(chat, `{"model":"m","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"hi"}]}`, "a", "b")
	expect(rec, 200, "a", "hm from a", call{"a", 100})
}
