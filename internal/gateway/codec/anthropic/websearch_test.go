package anthropic

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

func TestAnthropicWebSearchParseBuildAndDecode(t *testing.T) {
	c := New()

	// Reject unsupported openrouter engine.
	if _, ge := c.ParseRequest("", []byte(`{
		"model":"claude-sonnet-4-5",
		"max_tokens":1024,
		"messages":[{"role":"user","content":"news"}],
		"tools":[{"type":"openrouter:web_search","parameters":{"engine":"exa"}}]
	}`)); ge == nil || ge.HTTPStatus != 400 || ge.Code != "unsupported_web_search_engine" {
		t.Fatalf("expected 400 unsupported_web_search_engine, got %+v", ge)
	}

	req, ge := c.ParseRequest("", []byte(`{
		"model":"claude-sonnet-4-5",
		"max_tokens":1024,
		"messages":[{"role":"user","content":"news"}],
		"tools":[{"type":"openrouter:web_search","parameters":{"engine":"native","max_total_results":5,"allowed_domains":["go.dev"],"excluded_domains":["spam.example"]}}]
	}`))
	if ge != nil {
		t.Fatalf("ParseRequest error: %+v", ge)
	}

	orBuilt, ge := c.BuildRequest(req, "anthropic/claude-sonnet-4.5", true, codec.Quirks{WebSearchMode: "openrouter"})
	if ge != nil || !strings.Contains(string(orBuilt), `"openrouter:web_search"`) {
		t.Fatalf("expected openrouter:web_search build, err=%v body=%s", ge, orBuilt)
	}

	anthBuilt, ge := c.BuildRequest(req, "claude-sonnet-4-5", true, codec.Quirks{WebSearchMode: "anthropic"})
	if ge != nil {
		t.Fatalf("BuildRequest(anthropic) error: %+v", ge)
	}
	var out map[string]any
	if err := json.Unmarshal(anthBuilt, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	ws := out["tools"].([]any)[0].(map[string]any)
	if ws["type"] != "web_search_20250305" || ws["name"] != "web_search" || ws["max_uses"] != float64(5) {
		t.Fatalf("unexpected built web_search_20250305 tool: %+v", ws)
	}

	// Decode server_tool_use + web_search_tool_result (unencrypted) + citations_delta (encrypted_index).
	dec := c.NewDecoder(codec.Quirks{})
	frames := []string{
		`event: message_start` + "\n" + `data: {"type":"message_start","message":{"id":"msg_ws","model":"claude","usage":{"input_tokens":5}}}`,
		`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"srv_1","name":"web_search","input":{"query":"go"}}}`,
		`event: content_block_stop` + "\n" + `data: {"type":"content_block_stop","index":0}`,
		`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","tool_use_id":"srv_1","content":[{"type":"web_search_result","url":"https://go.dev/doc","title":"Go Docs"},{"type":"web_search_result","url":"https://pkg.go.dev","title":"Go Packages"}]}}`,
		`event: content_block_stop` + "\n" + `data: {"type":"content_block_stop","index":1}`,
		`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}`,
		`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Go 1.24 released."}}`,
		`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"citations_delta","citation":{"type":"web_search_result_location","url":"https://go.dev/doc","title":"Go Docs","cited_text":"Go 1.24 is out","encrypted_index":"enc_go_1"}}}`,
		`event: content_block_stop` + "\n" + `data: {"type":"content_block_stop","index":2}`,
		`event: message_delta` + "\n" + `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":7}}`,
		`event: message_stop` + "\n" + `data: {"type":"message_stop"}`,
	}

	r := sse.NewReader(strings.NewReader(strings.Join(frames, "\n\n") + "\n\n"))
	col := ir.NewCollector()
	rec := httptest.NewRecorder()
	sw := sse.NewWriter(rec)
	enc := c.NewEncoder("claude")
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
			if err := enc.Encode(item, sw); err != nil {
				t.Fatalf("encode error: %v", err)
			}
		}
		if done {
			break
		}
	}
	_ = enc.Finish(sw)

	if !sawActivity {
		t.Fatalf("expected EventServerActivity for server_tool_use")
	}
	res := col.Build()
	// Collector keeps both the encrypted citation and the search-result URL under composite dedup.
	if len(res.Annotations) != 3 {
		t.Fatalf("expected 3 collected entries (unencrypted + encrypted go.dev + pkg.go.dev), got %+v", res.Annotations)
	}
	if !strings.Contains(rec.Body.String(), `"citations_delta"`) || !strings.Contains(rec.Body.String(), `"encrypted_index":"enc_go_1"`) {
		t.Fatalf("expected encrypted citations_delta in SSE output:\n%s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `https://pkg.go.dev`) {
		t.Fatalf("unexpected unencrypted citation leaked to Anthropic SSE output:\n%s", rec.Body.String())
	}
	jsonOut, ge := c.EncodeResult(res)
	if ge != nil || !strings.Contains(string(jsonOut), `"encrypted_index":"enc_go_1"`) || strings.Contains(string(jsonOut), `https://pkg.go.dev`) {
		t.Fatalf("unexpected EncodeResult citations, err=%v body=%s", ge, jsonOut)
	}
}

func TestAnthropicCitationOrderingAndPauseTurn(t *testing.T) {
	c := New()

	// P1-2: Ann(A) -> Text -> Ann(B) -> Text -> Finish must emit both A and B.
	rec1 := httptest.NewRecorder()
	sw1 := sse.NewWriter(rec1)
	enc1 := c.NewEncoder("claude")
	for _, ev := range []ir.Event{
		{Kind: ir.EventStart, ResponseID: "m1", Model: "claude"},
		{Kind: ir.EventAnnotation, Annotation: &ir.URLCitation{URL: "https://a.example", Title: "A", Content: "ca", EncryptedIndex: "enc_a"}},
		{Kind: ir.EventText, Text: "Hello "},
		{Kind: ir.EventAnnotation, Annotation: &ir.URLCitation{URL: "https://b.example", Title: "B", Content: "cb", EncryptedIndex: "enc_b"}},
		{Kind: ir.EventText, Text: "world."},
		{Kind: ir.EventFinish, FinishReason: ir.FinishStop},
	} {
		if err := enc1.Encode(ev, sw1); err != nil {
			t.Fatalf("encode1 error: %v", err)
		}
	}
	_ = enc1.Finish(sw1)
	out1 := rec1.Body.String()
	if !strings.Contains(out1, `https://a.example`) || !strings.Contains(out1, `https://b.example`) {
		t.Fatalf("expected both A and B citations in SSE:\n%s", out1)
	}

	// Two-round P2-3: Text -> ToolCall -> Ann(C) -> Finish must NOT synthesize an empty trailing text block; orphaned Ann(C) is dropped.
	rec2 := httptest.NewRecorder()
	sw2 := sse.NewWriter(rec2)
	enc2 := c.NewEncoder("claude")
	for _, ev := range []ir.Event{
		{Kind: ir.EventStart, ResponseID: "m2", Model: "claude"},
		{Kind: ir.EventText, Text: "Using tool"},
		{Kind: ir.EventToolCallStart, CallID: "c1", Name: "lookup", Args: `{"q":"x"}`},
		{Kind: ir.EventToolCallDone, CallID: "c1"},
		{Kind: ir.EventAnnotation, Annotation: &ir.URLCitation{URL: "https://c.example", Content: "cc", EncryptedIndex: "enc_c"}},
		{Kind: ir.EventFinish, FinishReason: ir.FinishToolCalls},
	} {
		if err := enc2.Encode(ev, sw2); err != nil {
			t.Fatalf("encode2 error: %v", err)
		}
	}
	_ = enc2.Finish(sw2)
	out2 := rec2.Body.String()
	if strings.Contains(out2, "enc_c") || strings.Count(out2, `"type":"content_block_start"`) != 2 {
		t.Fatalf("expected orphaned trailing citation dropped without empty text block, got:\n%s", out2)
	}

	// P1-4 + two-round P2-3: With non-empty text, exclude synthetic unencrypted citations and keep distinct encrypted_index.
	resWithText := &ir.Result{
		ID:    "m3",
		Model: "claude",
		Content: []ir.Part{
			{Kind: ir.KindText, Text: "Final answer"},
			{Kind: ir.KindToolCall, CallID: "c1", Name: "f", Args: `{}`},
		},
		Annotations: []ir.URLCitation{
			{URL: "https://fake.example", Title: "NoEnc"},
			{URL: "https://same.example", EncryptedIndex: "enc_1"},
			{URL: "https://same.example", Content: "second", EncryptedIndex: "enc_2"},
		},
		FinishReason: ir.FinishToolCalls,
	}
	rawJSON, ge := c.EncodeResult(resWithText)
	if ge != nil {
		t.Fatalf("EncodeResult error: %+v", ge)
	}
	s := string(rawJSON)
	if strings.Contains(s, "https://fake.example") || !strings.Contains(s, "enc_1") || !strings.Contains(s, "enc_2") || !strings.Contains(s, `"title":""`) {
		t.Fatalf("unexpected EncodeResult citation handling: %s", s)
	}

	// Tool-only result without non-empty text must NOT append an empty text block for citations.
	resOnlyTool := &ir.Result{
		ID:    "m4",
		Model: "claude",
		Content: []ir.Part{
			{Kind: ir.KindToolCall, CallID: "c1", Name: "f", Args: `{}`},
		},
		Annotations: []ir.URLCitation{
			{URL: "https://same.example", EncryptedIndex: "enc_1"},
		},
		FinishReason: ir.FinishToolCalls,
	}
	rawOnlyTool, ge := c.EncodeResult(resOnlyTool)
	if ge != nil || strings.Contains(string(rawOnlyTool), `"type":"text"`) || strings.Contains(string(rawOnlyTool), "enc_1") {
		t.Fatalf("expected tool-only EncodeResult not to emit empty text block, err=%+v body=%s", ge, rawOnlyTool)
	}

	// P2-7: pause_turn maps to FinishLength on translated paths.
	dec := c.NewDecoder(codec.Quirks{})
	evs, _, ge := dec.DecodeFrame(sse.Event{Type: "message_delta", Data: []byte(`{"type":"message_delta","delta":{"stop_reason":"pause_turn"},"usage":{"output_tokens":3}}`)})
	if ge != nil {
		t.Fatalf("decode pause_turn error: %+v", ge)
	}
	_ = evs
	flushed := dec.Flush()
	if len(flushed) == 0 || flushed[len(flushed)-1].FinishReason != ir.FinishLength {
		t.Fatalf("expected pause_turn -> FinishLength, got %+v", flushed)
	}
}
