package openaichat

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

func TestOpenRouterWebSearchParseAndBuild(t *testing.T) {
	c := New()

	for _, tc := range []struct {
		name       string
		body       string
		wantEngine string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "default engine is auto",
			body:       `{"model":"openai/gpt-4o","messages":[{"role":"user","content":"news"}],"tools":[{"type":"openrouter:web_search"}]}`,
			wantEngine: "auto",
		},
		{
			name:       "native engine via parameters",
			body:       `{"model":"openai/gpt-4o","messages":[{"role":"user","content":"news"}],"tools":[{"type":"openrouter:web_search","parameters":{"engine":"native","max_results":4,"allowed_domains":["openai.com"],"search_context_size":"high"}}]}`,
			wantEngine: "native",
		},
		{
			name:       "plugins web shorthand",
			body:       `{"model":"openai/gpt-4o","messages":[{"role":"user","content":"news"}],"plugins":[{"id":"web","engine":"native","max_results":3}]}`,
			wantEngine: "native",
		},
		{
			name:       "reject exa engine",
			body:       `{"model":"openai/gpt-4o","messages":[{"role":"user","content":"news"}],"tools":[{"type":"openrouter:web_search","parameters":{"engine":"exa"}}]}`,
			wantStatus: 400,
			wantCode:   "unsupported_web_search_engine",
		},
		{
			name:       "reject perplexity engine via plugins",
			body:       `{"model":"openai/gpt-4o","messages":[{"role":"user","content":"news"}],"plugins":[{"id":"web","engine":"perplexity"}]}`,
			wantStatus: 400,
			wantCode:   "unsupported_web_search_engine",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, ge := c.ParseRequest("", []byte(tc.body))
			if tc.wantStatus != 0 {
				if ge == nil || ge.HTTPStatus != tc.wantStatus || ge.Code != tc.wantCode {
					t.Fatalf("expected error %d/%s, got %+v", tc.wantStatus, tc.wantCode, ge)
				}
				return
			}
			if ge != nil {
				t.Fatalf("unexpected ParseRequest error: %+v", ge)
			}
			if req.WebSearch == nil || req.WebSearch.Engine != tc.wantEngine {
				t.Fatalf("expected engine %q, got %+v", tc.wantEngine, req.WebSearch)
			}

			built, ge := c.BuildRequest(req, "openai/gpt-4o", false, codec.Quirks{WebSearchMode: "openrouter"})
			if ge != nil {
				t.Fatalf("BuildRequest error: %+v", ge)
			}
			var out map[string]any
			if err := json.Unmarshal(built, &out); err != nil {
				t.Fatalf("unmarshal built: %v", err)
			}
			tools, ok := out["tools"].([]any)
			if !ok || len(tools) != 1 {
				t.Fatalf("expected 1 openrouter:web_search tool, got %+v", out["tools"])
			}
			toolMap := tools[0].(map[string]any)
			if toolMap["type"] != "openrouter:web_search" {
				t.Fatalf("expected openrouter:web_search, got %+v", toolMap)
			}
			params := toolMap["parameters"].(map[string]any)
			if params["engine"] != tc.wantEngine {
				t.Fatalf("expected built engine %q, got %+v", tc.wantEngine, params)
			}
		})
	}
}

func TestOpenAIChatDecodeAndEncodeURLCitations(t *testing.T) {
	c := New()
	dec := c.NewDecoder(codec.Quirks{})
	streamData := strings.Join([]string{
		`data: {"id":"cmpl_ws","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"Answer with citation."}}]}`,
		`data: {"id":"cmpl_ws","model":"gpt-4o","choices":[{"index":0,"delta":{"annotations":[{"type":"url_citation","url_citation":{"url":"https://openrouter.ai/docs","title":"OpenRouter Docs","content":"Quickstart"}}]}}]}`,
		`data: {"id":"cmpl_ws","model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
	}, "\n\n") + "\n\n"

	r := sse.NewReader(strings.NewReader(streamData))
	col := ir.NewCollector()
	rec := httptest.NewRecorder()
	sw := sse.NewWriter(rec)
	enc := c.NewEncoder("gpt-4o")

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
			col.Add(item)
			if err := enc.Encode(item, sw); err != nil {
				t.Fatalf("encode error: %v", err)
			}
		}
		if done {
			break
		}
	}
	for _, item := range dec.Flush() {
		col.Add(item)
		_ = enc.Encode(item, sw)
	}
	_ = enc.Finish(sw)

	res := col.Build()
	if len(res.Annotations) != 1 || res.Annotations[0].URL != "https://openrouter.ai/docs" {
		t.Fatalf("unexpected collected annotations: %+v", res.Annotations)
	}
	if !strings.Contains(rec.Body.String(), `"url_citation"`) || !strings.Contains(rec.Body.String(), `https://openrouter.ai/docs`) {
		t.Fatalf("expected annotations in SSE output, got:\n%s", rec.Body.String())
	}

	jsonOut, ge := c.EncodeResult(res)
	if ge != nil {
		t.Fatalf("EncodeResult error: %v", ge)
	}
	if !strings.Contains(string(jsonOut), `"annotations"`) || !strings.Contains(string(jsonOut), `https://openrouter.ai/docs`) {
		t.Fatalf("expected annotations in JSON output, got: %s", jsonOut)
	}
}

func TestChatIngressDialectsAndPerplexityCitations(t *testing.T) {
	c := New()

	// 1. LiteLLM web_search_options (including empty object and nested location).
	req, ge := c.ParseRequest("", []byte(`{
		"model":"gpt-5-search-api",
		"messages":[{"role":"user","content":"weather"}],
		"web_search_options":{"search_context_size":"low","user_location":{"type":"approximate","approximate":{"country":"US","city":"Seattle"}}}
	}`))
	if ge != nil || req.WebSearch == nil || req.WebSearch.SourceDialect != "litellm" || req.WebSearch.SearchContextSize != "low" ||
		req.WebSearch.UserLocation == nil || req.WebSearch.UserLocation.City != "Seattle" {
		t.Fatalf("unexpected web_search_options parse: ws=%+v ge=%+v", req.WebSearch, ge)
	}

	reqEmpty, ge := c.ParseRequest("", []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}],"web_search_options":{}}`))
	if ge != nil || reqEmpty.WebSearch == nil || reqEmpty.WebSearch.Engine != "auto" {
		t.Fatalf("expected empty web_search_options to enable auto search: %+v / %+v", reqEmpty, ge)
	}

	// 2. Perplexity filters + recency + Alibaba enable_search + legacy xAI search_parameters.
	reqPplx, ge := c.ParseRequest("", []byte(`{
		"model":"sonar-pro",
		"messages":[{"role":"user","content":"go"}],
		"search_domain_filter":["go.dev","-reddit.com"],
		"search_recency_filter":"WEEK"
	}`))
	if ge != nil || reqPplx.WebSearch == nil || reqPplx.WebSearch.SourceDialect != "perplexity" ||
		reqPplx.WebSearch.Recency != "week" || len(reqPplx.WebSearch.AllowedDomains) != 1 || len(reqPplx.WebSearch.ExcludedDomains) != 1 {
		t.Fatalf("unexpected perplexity ingress parse: %+v / %+v", reqPplx, ge)
	}

	reqAli, ge := c.ParseRequest("", []byte(`{"model":"qwen-plus","messages":[{"role":"user","content":"hi"}],"enable_search":true}`))
	if ge != nil || reqAli.WebSearch == nil || reqAli.WebSearch.SourceDialect != "alibaba" {
		t.Fatalf("expected enable_search ingress: %+v / %+v", reqAli, ge)
	}

	reqXAI, ge := c.ParseRequest("", []byte(`{"model":"grok-3","messages":[{"role":"user","content":"hi"}],"search_parameters":{"mode":"on","sources":[{"type":"x"},{"type":"web","allowed_websites":["x.ai"]}]}}`))
	if ge != nil || reqXAI.WebSearch == nil || !reqXAI.WebSearch.IncludeSocial || len(reqXAI.WebSearch.AllowedDomains) != 1 {
		t.Fatalf("expected legacy xAI search_parameters parse: %+v / %+v", reqXAI, ge)
	}

	// 3. Perplexity SSE chunks repeat top-level citations; decoder must deduplicate and preserve titles/snippets.
	dec := c.NewDecoder(codec.Quirks{})
	frames := strings.Join([]string{
		`data: {"id":"p1","model":"sonar-pro","search_results":[{"title":"Go Blog","url":"https://go.dev/blog","snippet":"Latest Go"}],"citations":["https://go.dev/blog","https://pkg.go.dev"],"choices":[{"index":0,"delta":{"role":"assistant","content":"Go "}}]}`,
		`data: {"id":"p1","model":"sonar-pro","citations":["https://go.dev/blog","https://pkg.go.dev"],"choices":[{"index":0,"delta":{"content":"news."},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
	}, "\n\n") + "\n\n"
	sr := sse.NewReader(strings.NewReader(frames))
	col := ir.NewCollector()
	annotEvents := 0
	for {
		ev, err := sr.Next()
		if err != nil {
			break
		}
		evs, done, ge := dec.DecodeFrame(ev)
		if ge != nil {
			t.Fatalf("decode error: %+v", ge)
		}
		for _, item := range evs {
			if item.Kind == ir.EventAnnotation {
				annotEvents++
			}
			col.Add(item)
		}
		if done {
			break
		}
	}
	res := col.Build()
	if annotEvents != 2 || len(res.Annotations) != 2 || res.Annotations[0].Title != "Go Blog" || res.Annotations[1].URL != "https://pkg.go.dev" {
		t.Fatalf("expected 2 deduplicated Perplexity annotations, got events=%d annotations=%+v", annotEvents, res.Annotations)
	}

	// Non-streaming EncodeResult deduplicates multiple EncryptedIndex entries with the same URL.
	col2 := ir.NewCollector()
	col2.Add(ir.Event{Kind: ir.EventText, Text: "Answer"})
	col2.Add(ir.Event{Kind: ir.EventAnnotation, Annotation: &ir.URLCitation{URL: "https://go.dev", Title: "Go", EncryptedIndex: "e1"}})
	col2.Add(ir.Event{Kind: ir.EventAnnotation, Annotation: &ir.URLCitation{URL: "https://go.dev", Title: "Go", EncryptedIndex: "e2"}})
	rawChat, ge := c.EncodeResult(col2.Build())
	if ge != nil || strings.Count(string(rawChat), "https://go.dev") != 1 {
		t.Fatalf("expected EncodeResult to deduplicate same-URL annotations, err=%+v body=%s", ge, rawChat)
	}
}
