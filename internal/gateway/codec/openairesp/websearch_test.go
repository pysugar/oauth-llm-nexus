package openairesp

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

func TestOpenAIResponsesWebSearchParseBuildAndDecode(t *testing.T) {
	c := New()

	// Reject unsupported engine.
	if _, ge := c.ParseRequest("", []byte(`{
		"model":"gpt-4o",
		"input":"latest",
		"tools":[{"type":"openrouter:web_search","parameters":{"engine":"firecrawl"}}]
	}`)); ge == nil || ge.HTTPStatus != 400 || ge.Code != "unsupported_web_search_engine" {
		t.Fatalf("expected 400 unsupported_web_search_engine, got %+v", ge)
	}

	req, ge := c.ParseRequest("", []byte(`{
		"model":"gpt-4o",
		"input":"latest",
		"tools":[{"type":"web_search","search_context_size":"high","filters":{"allowed_domains":["example.com"]}}]
	}`))
	if ge != nil {
		t.Fatalf("ParseRequest error: %+v", ge)
	}
	if req.WebSearch == nil || req.WebSearch.Engine != "auto" || req.WebSearch.SearchContextSize != "high" {
		t.Fatalf("unexpected WebSearch config: %+v", req.WebSearch)
	}

	// Build for OpenRouter target.
	orBuilt, ge := c.BuildRequest(req, "openai/gpt-4o", true, codec.Quirks{WebSearchMode: "openrouter"})
	if ge != nil {
		t.Fatalf("BuildRequest(openrouter) error: %+v", ge)
	}
	if !strings.Contains(string(orBuilt), `"type":"openrouter:web_search"`) {
		t.Fatalf("expected openrouter:web_search in payload: %s", orBuilt)
	}

	// Build for native OpenAI target.
	oaiBuilt, ge := c.BuildRequest(req, "gpt-4o", true, codec.Quirks{WebSearchMode: "openai"})
	if ge != nil {
		t.Fatalf("BuildRequest(openai) error: %+v", ge)
	}
	var out map[string]any
	if err := json.Unmarshal(oaiBuilt, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	tools := out["tools"].([]any)
	ws := tools[0].(map[string]any)
	if ws["type"] != "web_search" || ws["search_context_size"] != "high" {
		t.Fatalf("unexpected built OpenAI web_search tool: %+v", ws)
	}

	// Decode web_search_call activity and URL annotations, then re-encode.
	dec := c.NewDecoder(codec.Quirks{})
	frames := []string{
		`event: response.created` + "\n" + `data: {"type":"response.created","response":{"id":"r_ws","model":"gpt-4o"}}`,
		`event: response.web_search_call.in_progress` + "\n" + `data: {"type":"response.web_search_call.in_progress"}`,
		`event: response.output_text.delta` + "\n" + `data: {"type":"response.output_text.delta","delta":"Checked."}`,
		`event: response.output_text.annotation.added` + "\n" + `data: {"type":"response.output_text.annotation.added","annotation":{"type":"url_citation","url":"https://example.com/a","title":"Site A"}}`,
		`event: response.completed` + "\n" + `data: {"type":"response.completed","response":{"usage":{"input_tokens":4,"output_tokens":3}}}`,
	}
	r := sse.NewReader(strings.NewReader(strings.Join(frames, "\n\n") + "\n\n"))
	col := ir.NewCollector()
	rec := httptest.NewRecorder()
	sw := sse.NewWriter(rec)
	enc := c.NewEncoder("gpt-4o")
	sawActivity := false

	for {
		ev, err := r.Next()
		if err != nil {
			break
		}
		events, done, ge := dec.DecodeFrame(ev)
		if ge != nil {
			t.Fatalf("decode error: %v", ge)
		}
		for _, item := range events {
			if item.Kind == ir.EventServerActivity {
				sawActivity = true
			}
			col.Add(item)
			_ = enc.Encode(item, sw)
		}
		if done {
			break
		}
	}
	_ = enc.Finish(sw)

	if !sawActivity {
		t.Fatalf("expected EventServerActivity for web_search_call")
	}
	res := col.Build()
	if len(res.Annotations) != 1 || res.Annotations[0].URL != "https://example.com/a" {
		t.Fatalf("unexpected annotations: %+v", res.Annotations)
	}
	if !strings.Contains(rec.Body.String(), "response.output_text.annotation.added") {
		t.Fatalf("expected annotation event in encoded SSE:\n%s", rec.Body.String())
	}
	jsonOut, ge := c.EncodeResult(res)
	if ge != nil || !strings.Contains(string(jsonOut), "https://example.com/a") {
		t.Fatalf("expected annotation in EncodeResult, got err=%v body=%s", ge, jsonOut)
	}
}

func TestResponsesXSearchOrderingAndNoToolVersionLeak(t *testing.T) {
	c := New()

	// P1-3 + P0-1: [x_search, web_search_preview] must preserve IncludeSocial and never leak ToolVersion.
	req1, ge := c.ParseRequest("", []byte(`{
		"model":"grok-4",
		"input":"news",
		"tools":[{"type":"x_search"},{"type":"web_search_preview"}]
	}`))
	if ge != nil || req1.WebSearch == nil || !req1.WebSearch.IncludeSocial || req1.WebSearch.ToolVersion != "" {
		t.Fatalf("unexpected parse result for [x_search, web_search_preview]: ws=%+v ge=%+v", req1.WebSearch, ge)
	}

	req2, ge := c.ParseRequest("", []byte(`{
		"model":"grok-4",
		"input":"news",
		"tools":[{"type":"web_search"},{"type":"x_search"}]
	}`))
	if ge != nil || req2.WebSearch == nil || !req2.WebSearch.IncludeSocial || req2.WebSearch.ToolVersion != "" {
		t.Fatalf("unexpected parse result for [web_search, x_search]: ws=%+v ge=%+v", req2.WebSearch, ge)
	}

	anthPayload, ge := websearch.Apply("anthropic", ir.ProtoAnthropic, "claude-sonnet-4-5", []byte(`{"model":"claude-sonnet-4-5","max_tokens":128,"messages":[]}`), req1.WebSearch)
	if ge != nil || !strings.Contains(string(anthPayload), `"type":"web_search_20250305"`) || strings.Contains(string(anthPayload), "web_search_preview") {
		t.Fatalf("expected web_search_20250305 without web_search_preview leak, got err=%+v body=%s", ge, anthPayload)
	}
}
