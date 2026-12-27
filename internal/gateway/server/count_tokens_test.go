package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestCountTokens(t *testing.T) {
	var path string
	var sent map[string]any
	status := 200
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A lookup miss can refresh several catalogs concurrently. Those
		// requests have no part in the single count-tokens exchange below.
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"data":[],"models":[]}`))
			return
		}
		path, sent = r.URL.Path, nil
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"input_tokens":42,"totalTokens":43}`))
	}))
	defer upstream.Close()
	_, g := setupTestServer(t, &mockUpstreamBehavior{})
	backend := func(id, model string, e provider.Endpoints) *provider.Provider {
		return &provider.Provider{ID: id, Enabled: true, NoKey: true, StaticModels: []string{model}, Endpoints: e}
	}
	s := New(provider.NewRegistryWithProviders(upstream.Client(),
		backend("anthropic", "claude-opus-5-6", provider.Endpoints{Anthropic: upstream.URL}),
		backend("gemini", "gemini-4-hydrogen", provider.Endpoints{Gemini: upstream.URL + "/v1beta"}),
		backend("nvidia", "glm", provider.Endpoints{OpenAIChat: upstream.URL})), g, nil)
	count := func(model string) (int, string) {
		t.Helper()
		path = ""
		rec := httptest.NewRecorder()
		s.HandleCountTokens(rec, httptest.NewRequest("POST", "/v1/messages/count_tokens", strings.NewReader(
			`{"model":"`+model+`","system":"`+strings.Repeat("abcd", 100)+`","messages":[{"role":"user","content":"hi there"}]}`)))
		var out struct {
			N int `json:"input_tokens"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", model, rec.Code, rec.Body)
		}
		return out.N, rec.Header().Get("X-Nexus-Token-Count")
	}
	if n, from := count("claude-opus-5-6"); n != 42 || from != "upstream" || path != "/v1/messages/count_tokens" {
		t.Fatal(n, from, path)
	}
	if n, from := count("gemini-4-hydrogen"); n != 43 || from != "upstream" || path != "/v1beta/models/gemini-4-hydrogen:countTokens" ||
		sent["generateContentRequest"].(map[string]any)["model"] != "models/gemini-4-hydrogen" {
		t.Fatal(n, from, path, sent)
	}
	if n, from := count("glm"); n != 102 || from != "estimated" || path != "" {
		t.Fatal(n, from, path)
	}
	status = 500
	if n, from := count("claude-opus-5-6"); n != 102 || from != "estimated" {
		t.Fatal(n, from)
	}
	rec := httptest.NewRecorder()
	s.HandleCountTokens(rec, httptest.NewRequest("POST", "/v1/messages/count_tokens", strings.NewReader(`{"model":"nope","messages":[{"role":"user","content":"hi"}]}`)))
	if rec.Code != 404 {
		t.Fatal(rec.Code, rec.Body)
	}
}

func TestCompactResponses(t *testing.T) {
	var path string
	var sent map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, sent = r.URL.Path, nil
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp_1","object":"response.compaction","output":[{"type":"compaction","encrypted_content":"seal"}],"usage":{"input_tokens":9,"output_tokens":2}}`))
	}))
	defer upstream.Close()
	_, g := setupTestServer(t, &mockUpstreamBehavior{})
	s := New(provider.NewRegistryWithProviders(upstream.Client(),
		&provider.Provider{ID: "openai", Enabled: true, NoKey: true, ResponsesStateful: true, StaticModels: []string{"gpt-6-luna"}, Native: []ir.Protocol{ir.ProtoOpenAIResp}, Endpoints: provider.Endpoints{OpenAIResponses: upstream.URL + "/v1"}},
		&provider.Provider{ID: "amd", Enabled: true, NoKey: true, StaticModels: []string{"glm"}, Native: []ir.Protocol{ir.ProtoOpenAIResp}, Endpoints: provider.Endpoints{OpenAIResponses: upstream.URL + "/amd"}}), g, nil)
	call := func(model string) *httptest.ResponseRecorder {
		path = ""
		rec := httptest.NewRecorder()
		s.HandleCompactResponses(rec, httptest.NewRequest("POST", "/v1/responses/compact", strings.NewReader(
			`{"model":"`+model+`","instructions":"be brief","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]},{"type":"compaction","encrypted_content":"old"}]}`)))
		return rec
	}
	rec := call("openai/gpt-6-luna")
	if rec.Code != 200 || path != "/v1/responses/compact" || sent["model"] != "gpt-6-luna" || len(sent["input"].([]any)) != 2 || !strings.Contains(rec.Body.String(), `"seal"`) {
		t.Fatal(rec.Code, path, sent, rec.Body)
	}
	if rec = call("glm"); rec.Code != 400 || path != "" || !strings.Contains(rec.Body.String(), "compact_not_supported") {
		t.Fatal(rec.Code, path, rec.Body)
	}
}
