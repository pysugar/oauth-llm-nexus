package gemini

import (
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

func TestGeminiGoogleSearchAndGroundingCitations(t *testing.T) {
	c := New()
	req, ge := c.ParseRequest("gemini-2.5-flash", []byte(`{
		"contents":[{"role":"user","parts":[{"text":"Search latest"}]}],
		"tools":[{"googleSearch":{}}]
	}`))
	if ge != nil {
		t.Fatalf("ParseRequest error: %+v", ge)
	}
	if req.WebSearch == nil || req.WebSearch.SourceDialect != "gemini" {
		t.Fatalf("expected gemini WebSearch, got %+v", req.WebSearch)
	}

	built, ge := c.BuildRequest(req, "gemini-2.5-flash", true, codec.Quirks{WebSearchMode: "gemini"})
	if ge != nil || !strings.Contains(string(built), `"google_search":{}`) {
		t.Fatalf("expected google_search in built request, err=%v body=%s", ge, built)
	}

	dec := c.NewDecoder(codec.Quirks{})
	frame := sse.Event{Data: []byte(`{"candidates":[{"index":0,"content":{"role":"model","parts":[{"text":"Grounded."}]},"groundingMetadata":{"groundingChunks":[{"web":{"uri":"https://blog.google/ai","title":"Google AI"}}]},"finishReason":"STOP"}]}`)}
	events, _, ge := dec.DecodeFrame(frame)
	if ge != nil {
		t.Fatalf("decode error: %+v", ge)
	}
	col := ir.NewCollector()
	for _, ev := range events {
		col.Add(ev)
	}
	for _, ev := range dec.Flush() {
		col.Add(ev)
	}
	res := col.Build()
	if len(res.Annotations) != 1 || res.Annotations[0].URL != "https://blog.google/ai" {
		t.Fatalf("unexpected grounding citations: %+v", res.Annotations)
	}

	jsonOut, ge := c.EncodeResult(res)
	if ge != nil || !strings.Contains(string(jsonOut), `"groundingChunks"`) || !strings.Contains(string(jsonOut), `https://blog.google/ai`) {
		t.Fatalf("expected groundingMetadata in EncodeResult, err=%v body=%s", ge, jsonOut)
	}

	// P2-5a: Snake-case google_search in REST JSON must also be recognized.
	snakeReq, ge := c.ParseRequest("gemini-2.5-flash", []byte(`{
		"contents":[{"role":"user","parts":[{"text":"Search latest"}]}],
		"tools":[{"google_search":{}}]
	}`))
	if ge != nil || snakeReq.WebSearch == nil || snakeReq.WebSearch.SourceDialect != "gemini" {
		t.Fatalf("expected snake_case google_search to parse, got ws=%+v ge=%+v", snakeReq.WebSearch, ge)
	}
}
