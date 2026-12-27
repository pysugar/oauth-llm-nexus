package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
	"gorm.io/gorm"
)

func TestWebSearchRoutingPromotionAndStreaming(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	_ = gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{})

	var mu sync.Mutex
	var captured []struct {
		host string
		path string
		body map[string]any
	}

	slowFTTDelay := false
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		mu.Lock()
		captured = append(captured, struct {
			host string
			path string
			body map[string]any
		}{req.URL.Host, req.URL.Path, parsed})
		delay := slowFTTDelay
		mu.Unlock()

		if req.URL.Host == "openrouter.test" {
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("data: {\"id\":\"or_1\",\"model\":\"openai/gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"OR ok\"}}]}\n\n")
			_, _ = rec.WriteString("data: {\"id\":\"or_1\",\"model\":\"openai/gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"annotations\":[{\"type\":\"url_citation\",\"url_citation\":{\"url\":\"https://openrouter.ai\",\"title\":\"OpenRouter\"}}]}}]}\n\n")
			_, _ = rec.WriteString("data: {\"id\":\"or_1\",\"model\":\"openai/gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
			_, _ = rec.WriteString("data: [DONE]\n\n")
			res := rec.Result()
			res.Request = req
			return res, nil
		}

		if req.URL.Host == "openai.test" {
			pr, pw := io.Pipe()
			go func() {
				_, _ = pw.Write([]byte("event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"r_oai\",\"model\":\"gpt-4o\"}}\n\n"))
				_, _ = pw.Write([]byte("event: response.web_search_call.in_progress\ndata: {\"type\":\"response.web_search_call.in_progress\"}\n\n"))
				if delay {
					time.Sleep(180 * time.Millisecond)
				}
				_, _ = pw.Write([]byte("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"OAI searched.\"}\n\n"))
				_, _ = pw.Write([]byte("event: response.output_text.annotation.added\ndata: {\"type\":\"response.output_text.annotation.added\",\"annotation\":{\"type\":\"url_citation\",\"url\":\"https://openai.com/news\",\"title\":\"OpenAI News\"}}\n\n"))
				_, _ = pw.Write([]byte("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":5,\"output_tokens\":4}}}\n\n"))
				_ = pw.Close()
			}()
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": {"text/event-stream"}},
				Body:       pr,
				Request:    req,
			}, nil
		}

		if req.URL.Host == "gemini.test" {
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("data: {\"candidates\":[{\"index\":0,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"Gemini ok\"}]},\"groundingMetadata\":{\"groundingChunks\":[{\"web\":{\"uri\":\"https://gemini.google.com\",\"title\":\"Gemini\"}}]},\"finishReason\":\"STOP\"}]}\n\n")
			res := rec.Result()
			res.Request = req
			return res, nil
		}

		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "application/json")
		_, _ = rec.WriteString(`{"id":"ds_1","choices":[{"index":0,"message":{"role":"assistant","content":"no ws"}}]}`)
		return rec.Result(), nil
	})}

	or := &provider.Provider{
		ID: "openrouter", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://openrouter.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys:   provider.NewKeyRing(false, "or-k"),
		Quirks: codec.Quirks{WebSearchMode: "openrouter"},
	}
	oai := &provider.Provider{
		ID: "openai", Enabled: true, FirstTokenTimeout: 100 * time.Millisecond, Timeout: 2 * time.Second,
		Endpoints: provider.Endpoints{OpenAIChat: "http://openai.test/v1", OpenAIResponses: "http://openai.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp}, Prefer: ir.ProtoOpenAIChat,
		Keys:   provider.NewKeyRing(false, "oai-k"),
		Quirks: codec.Quirks{WebSearchMode: "openai"},
	}
	gem := &provider.Provider{
		ID: "gemini", Enabled: true,
		Endpoints: provider.Endpoints{Gemini: "http://gemini.test/v1beta"},
		Native:    []ir.Protocol{ir.ProtoGemini}, Prefer: ir.ProtoGemini,
		Keys:   provider.NewKeyRing(false, "gem-k"),
		Quirks: codec.Quirks{WebSearchMode: "gemini"},
	}
	ds := &provider.Provider{
		ID: "deepseek", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://ds.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "ds-k"),
	}

	srv := New(provider.NewRegistryWithProviders(client, or, oai, gem, ds), gdb, nil)
	srv.Stream = &StreamPolicy{KeepaliveAfter: time.Hour, KeepaliveEvery: time.Hour, AnthropicPingEvery: time.Hour, HoldMax: 2 * time.Second, HoldMaxBytes: 1 << 20}

	callChat := func(prov, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		if prov != "" {
			req.Header.Set("X-Nexus-Provider", prov)
		}
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, req)
		return rec
	}

	// 1. OpenRouter stays passthrough and forwards openrouter:web_search.
	rec := callChat("openrouter", `{"model":"openai/gpt-4o","stream":true,"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:web_search"}]}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "passthrough" || !strings.Contains(rec.Body.String(), "https://openrouter.ai") {
		t.Fatalf("openrouter passthrough failed: code=%d route=%q body=%s", rec.Code, rec.Header().Get("X-Nexus-Route"), rec.Body.String())
	}

	// 2. OpenAI auto-promotes to /v1/responses with store=false and web_search_call prevents FTT.
	mu.Lock()
	oai.FirstTokenTimeout = 100 * time.Millisecond
	slowFTTDelay = true
	mu.Unlock()
	srv.Stream = nil // ensure default policy doesn't fight; wait: test short FTT explicitly with server-level HoldMax > 180ms
	srv.Stream = &StreamPolicy{KeepaliveAfter: time.Hour, KeepaliveEvery: time.Hour, AnthropicPingEvery: time.Hour, HoldMax: 2 * time.Second, HoldMaxBytes: 1 << 20}

	rec = callChat("openai", `{"model":"gpt-4o","stream":true,"messages":[{"role":"user","content":"news"}],"tools":[{"type":"openrouter:web_search","parameters":{"engine":"native"}}]}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "translated:openai-responses" {
		t.Fatalf("openai promotion failed: code=%d route=%q body=%s", rec.Code, rec.Header().Get("X-Nexus-Route"), rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "https://openai.com/news") || !strings.Contains(rec.Body.String(), `"url_citation"`) {
		t.Fatalf("expected OpenAI URL citation in chat SSE output:\n%s", rec.Body.String())
	}
	lastCap := captured[len(captured)-1]
	if lastCap.path != "/v1/responses" || lastCap.body["store"] != false {
		t.Fatalf("expected promoted /v1/responses store=false, got path=%s body=%+v", lastCap.path, lastCap.body)
	}

	// 3. Gemini translates openrouter:web_search to google_search and preserves grounding citations.
	rec = callChat("gemini", `{"model":"gemini-2.5-flash","messages":[{"role":"user","content":"news"}],"tools":[{"type":"openrouter:web_search"}]}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "https://gemini.google.com") {
		t.Fatalf("gemini search failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Unsupported engine is rejected 400.
	rec = callChat("openrouter", `{"model":"openai/gpt-4o","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:web_search","parameters":{"engine":"exa"}}]}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "unsupported_web_search_engine") {
		t.Fatalf("expected 400 unsupported_web_search_engine, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Non-search provider (deepseek) returns 400 web_search_not_supported.
	rec = callChat("deepseek", `{"model":"deepseek-chat","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:web_search"}]}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "web_search_not_supported") {
		t.Fatalf("expected 400 web_search_not_supported, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestStreamHelpersWebSearchAndGPT6(t *testing.T) {
	// Test errEmptyReply diagnostics.
	ge := errEmptyReply(14, 9)
	if ge.Code != "empty_reply" || !strings.Contains(ge.Message, "output_tokens=14, reasoning_tokens=9") {
		t.Fatalf("unexpected errEmptyReply: %+v", ge)
	}
	ge0 := errEmptyReply(0, 0)
	if ge0.Message != "upstream finished without producing any content" {
		t.Fatalf("unexpected zero-token errEmptyReply: %+v", ge0)
	}

	// Test gpt-6 default thinking.
	if !thinksByDefault("gpt-6-mini") || !thinksByDefault("gpt-6") {
		t.Fatalf("expected gpt-6* models to think by default")
	}
	if thinksByDefault("gpt-6-chat-latest") {
		t.Fatalf("expected gpt-6-chat-latest not to think by default")
	}

	// Test EventServerActivity disarms first_token_timeout on streamReader.
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("event: response.web_search_call.in_progress\ndata: {\"type\":\"response.web_search_call.in_progress\"}\n\n"))
		time.Sleep(90 * time.Millisecond)
		_, _ = pw.Write([]byte("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"done\"}\n\n"))
		_, _ = pw.Write([]byte("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"output_tokens\":2}}}\n\n"))
		_ = pw.Close()
	}()
	c, _ := codecs.For(ir.ProtoOpenAIResp)
	pump := startPump(sse.NewReader(bufio.NewReader(pr)))
	defer pump.Close()
	sr := &streamReader{
		ctx:     t.Context(),
		pump:    pump,
		dec:     c.NewDecoder(codec.Quirks{}),
		idle:    time.Second,
		ftt:     45 * time.Millisecond,
		policy:  StreamPolicy{KeepaliveAfter: time.Hour, KeepaliveEvery: time.Hour, HoldMax: time.Second, HoldMaxBytes: 1 << 20},
		started: time.Now(),
	}
	frames, _, fttErr := sr.hold()
	if fttErr != nil || !sr.sawActivity || len(frames) == 0 {
		t.Fatalf("expected EventServerActivity to disarm FTT, err=%+v sawActivity=%v frames=%d", fttErr, sr.sawActivity, len(frames))
	}

	srWS := &streamReader{webSearch: true, ftt: 50 * time.Millisecond}
	if srWS.effectiveFTT() != 45*time.Second {
		t.Fatalf("expected webSearch FTT floor of 45s, got %v", srWS.effectiveFTT())
	}
}

func TestMultiRelayAndNativeFirstWebSearchRouting(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	_ = gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{})

	var mu sync.Mutex
	var calls []struct {
		host string
		path string
		body map[string]any
	}
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		mu.Lock()
		calls = append(calls, struct {
			host string
			path string
			body map[string]any
		}{req.URL.Host, req.URL.Path, parsed})
		mu.Unlock()

		rec := httptest.NewRecorder()
		switch req.URL.Host {
		case "anth.test":
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m_a\",\"model\":\"claude\",\"usage\":{\"input_tokens\":4}}}\n\n" +
				"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Claude searched.\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"citations_delta\",\"citation\":{\"type\":\"web_search_result_location\",\"url\":\"https://anthropic.com/news\",\"title\":\"Anthropic\",\"encrypted_index\":\"enc_anth_1\"}}}\n\n" +
				"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n" +
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		case "xai.test":
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"r_x\",\"model\":\"grok-4\"}}\n\n" +
				"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Grok ok.\"}\n\n" +
				"event: response.output_text.annotation.added\ndata: {\"type\":\"response.output_text.annotation.added\",\"annotation\":{\"type\":\"url_citation\",\"url\":\"https://x.ai/news\",\"title\":\"xAI\"}}\n\n" +
				"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":2,\"output_tokens\":2}}}\n\n")
		case "pplx.test":
			if wantStream, _ := parsed["stream"].(bool); wantStream {
				rec.Header().Set("Content-Type", "text/event-stream")
				_, _ = rec.WriteString("data: {\"id\":\"p_1\",\"model\":\"sonar-pro\",\"search_results\":[{\"title\":\"Perplexity\",\"url\":\"https://perplexity.ai\",\"snippet\":\"fast\"}],\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"Sonar ok.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			} else {
				rec.Header().Set("Content-Type", "application/json")
				_, _ = rec.WriteString(`{"id":"p_1","choices":[{"index":0,"message":{"role":"assistant","content":"Sonar sync"}}]}`)
			}
		case "oai.test":
			if req.URL.Path == "/v1/responses" {
				rec.Header().Set("Content-Type", "text/event-stream")
				_, _ = rec.WriteString("event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"r_oai\",\"model\":\"gpt-5\"}}\n\n" +
					"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"OpenAI native.\"}\n\n" +
					"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":2,\"output_tokens\":2}}}\n\n")
			} else {
				rec.Header().Set("Content-Type", "application/json")
				_, _ = rec.WriteString(`{"id":"c_prev","choices":[{"index":0,"message":{"role":"assistant","content":"Preview ok"}}]}`)
			}
		case "cf.test":
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m_cf\",\"model\":\"claude\",\"usage\":{\"input_tokens\":2}}}\n\n" +
				"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"CF Anthropic.\"}}\n\n" +
				"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\n" +
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		default:
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("data: {\"id\":\"rel_1\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"Relay ok.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		}
		res := rec.Result()
		res.Request = req
		return res, nil
	})}

	or := &provider.Provider{
		ID: "openrouter", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://or.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "openrouter"},
	}
	oai := &provider.Provider{
		ID: "openai", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://oai.test/v1", OpenAIResponses: "http://oai.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "openai"},
	}
	anth := &provider.Provider{
		ID: "anthropic", Enabled: true,
		Endpoints: provider.Endpoints{Anthropic: "http://anth.test"},
		Native:    []ir.Protocol{ir.ProtoAnthropic}, Prefer: ir.ProtoAnthropic,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "anthropic"},
	}
	xai := &provider.Provider{
		ID: "xai", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://xai.test/v1", OpenAIResponses: "http://xai.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "xai"},
	}
	pplx := &provider.Provider{
		ID: "perplexity", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://pplx.test"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "perplexity"},
	}
	cf := &provider.Provider{
		ID: "cf", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://cf.test/compat", Anthropic: "http://cf.test/anthropic"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoAnthropic}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "cloudflare-aig"},
	}
	newapi := &provider.Provider{
		ID: "newapi", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://newapi.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "new-api"},
	}

	srv := New(provider.NewRegistryWithProviders(client, or, oai, anth, xai, pplx, cf, newapi), gdb, nil)
	srv.Stream = &StreamPolicy{KeepaliveAfter: time.Hour, KeepaliveEvery: time.Hour, AnthropicPingEvery: time.Hour, HoldMax: time.Second, HoldMaxBytes: 1 << 20}

	// Priority 0 is OpenRouter, Priority 1 is OpenAI: engine="native" must promote OpenAI ahead of OpenRouter.
	_ = routingtest.Member(gdb, &models.ModelRoute{ClientModel: "native-test", TargetProvider: "openrouter", TargetModel: "openai/gpt-5", Priority: 0, IsActive: true})
	_ = routingtest.Member(gdb, &models.ModelRoute{ClientModel: "native-test", TargetProvider: "openai", TargetModel: "gpt-5", Priority: 1, IsActive: true})

	callChat := func(prov, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		if prov != "" {
			req.Header.Set("X-Nexus-Provider", prov)
		}
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, req)
		return rec
	}

	// 1. engine=native promotes TierNative openai over TierRelay openrouter and emits observability headers.
	rec := callChat("", `{"model":"native-test","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:web_search","parameters":{"engine":"native"}}]}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Provider") != "openai" ||
		rec.Header().Get("X-Nexus-Search-Adapter") != "openai" || rec.Header().Get("X-Nexus-Search-Mode") != "promoted" {
		t.Fatalf("expected native-first routing to openai/promoted, got code=%d prov=%q adapter=%q mode=%q body=%s",
			rec.Code, rec.Header().Get("X-Nexus-Provider"), rec.Header().Get("X-Nexus-Search-Adapter"), rec.Header().Get("X-Nexus-Search-Mode"), rec.Body.String())
	}

	// 2. LiteLLM web_search_options -> Anthropic (low -> max_uses=1 + citation translation).
	rec = callChat("anthropic", `{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"news"}],"web_search_options":{"search_context_size":"low","user_location":{"type":"approximate","approximate":{"country":"US","city":"SF"}}}}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "https://anthropic.com/news") || rec.Header().Get("X-Nexus-Search-Adapter") != "anthropic" {
		t.Fatalf("litellm -> anthropic failed: code=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
	anthTools := calls[len(calls)-1].body["tools"].([]any)[0].(map[string]any)
	if anthTools["type"] != "web_search_20250305" || anthTools["max_uses"] != float64(1) {
		t.Fatalf("expected web_search_20250305 max_uses=1, got %+v", anthTools)
	}

	// 3. LiteLLM web_search_options -> xAI (promoted to /v1/responses + drops search_context_size).
	rec = callChat("xai", `{"model":"grok-4","messages":[{"role":"user","content":"news"}],"web_search_options":{"search_context_size":"high"}}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Search-Mode") != "promoted" || !strings.Contains(rec.Body.String(), "https://x.ai/news") {
		t.Fatalf("litellm -> xai failed: code=%d mode=%q body=%s", rec.Code, rec.Header().Get("X-Nexus-Search-Mode"), rec.Body.String())
	}
	if last := calls[len(calls)-1]; last.path != "/v1/responses" || last.body["search_context_size"] != nil {
		t.Fatalf("expected xai /v1/responses without search_context_size, got path=%s body=%+v", last.path, last.body)
	}

	// 4. OpenAI gpt-5-search-api stays on Chat /v1/chat/completions as passthrough.
	rec = callChat("openai", `{"model":"gpt-5-search-api","messages":[{"role":"user","content":"news"}],"web_search_options":{"search_context_size":"low"}}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Search-Mode") != "passthrough" || calls[len(calls)-1].path != "/v1/chat/completions" {
		t.Fatalf("expected gpt-5-search-api passthrough on chat, got code=%d mode=%q path=%s", rec.Code, rec.Header().Get("X-Nexus-Search-Mode"), calls[len(calls)-1].path)
	}

	// 5. Cross-protocol Anthropic /v1/messages -> Perplexity translates cleanly without synthesizing fake Anthropic citations.
	anthReq := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"sonar-pro","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"news"}],"tools":[{"type":"web_search_20250305","name":"web_search","allowed_domains":["go.dev"]}]}`))
	anthReq.Header.Set("X-Nexus-Provider", "perplexity")
	anthRec := httptest.NewRecorder()
	srv.HandleAnthropicMessages(anthRec, anthReq)
	if anthRec.Code != 200 || calls[len(calls)-1].path != "/chat/completions" || !strings.Contains(anthRec.Body.String(), "Sonar ok.") || strings.Contains(anthRec.Body.String(), "web_search_result_location") {
		t.Fatalf("anthropic -> perplexity failed: code=%d path=%q body=%s", anthRec.Code, calls[len(calls)-1].path, anthRec.Body.String())
	}

	// 5b. OpenAI Chat -> Perplexity receives URL citations and uses non-/v1 path.
	rec = callChat("perplexity", `{"model":"sonar-pro","stream":true,"messages":[{"role":"user","content":"news"}],"web_search_options":{}}`)
	if rec.Code != 200 || calls[len(calls)-1].path != "/chat/completions" || !strings.Contains(rec.Body.String(), "https://perplexity.ai") {
		t.Fatalf("chat -> perplexity failed: code=%d path=%q body=%s", rec.Code, calls[len(calls)-1].path, rec.Body.String())
	}

	// 6. Cloudflare AI Gateway delegates claude to Anthropic & New API receives openrouter:web_search as web_search_options.
	rec = callChat("cf", `{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:web_search"}]}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Search-Adapter") != "cloudflare-aig" || !strings.HasPrefix(calls[len(calls)-1].path, "/anthropic/") {
		t.Fatalf("cf claude delegation failed: code=%d adapter=%q path=%q body=%s", rec.Code, rec.Header().Get("X-Nexus-Search-Adapter"), calls[len(calls)-1].path, rec.Body.String())
	}

	rec = callChat("newapi", `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:web_search"}]}`)
	if rec.Code != 200 || rec.Header().Get("X-Nexus-Search-Adapter") != "new-api" || calls[len(calls)-1].body["web_search_options"] == nil {
		t.Fatalf("newapi translation failed: code=%d adapter=%q body=%+v", rec.Code, rec.Header().Get("X-Nexus-Search-Adapter"), calls[len(calls)-1].body)
	}
}

func TestWebSearchReviewServerRegressions(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	_ = gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{})

	var mu sync.Mutex
	var seenCalls []struct {
		host string
		path string
		body map[string]any
	}
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		mu.Lock()
		seenCalls = append(seenCalls, struct {
			host string
			path string
			body map[string]any
		}{req.URL.Host, req.URL.Path, parsed})
		mu.Unlock()

		rec := httptest.NewRecorder()
		switch req.URL.Host {
		case "or-402.test":
			if _, hasTools := parsed["tools"]; hasTools {
				rec.Header().Set("Content-Type", "application/json")
				rec.WriteHeader(402)
				_, _ = rec.WriteString(`{"error":{"message":"Insufficient credits","type":"payment_required"}}`)
			} else {
				rec.Header().Set("Content-Type", "application/json")
				_, _ = rec.WriteString(`{"id":"or_free","choices":[{"index":0,"message":{"role":"assistant","content":"Free ok"}}]}`)
			}
		case "shape-oai.test":
			rec.Header().Set("Content-Type", "application/json")
			rec.WriteHeader(400)
			_, _ = rec.WriteString(`{"error":{"message":"Unknown parameter: 'tools[0]'","type":"invalid_request_error"}}`)
		case "anth-prev.test":
			rec.Header().Set("Content-Type", "text/event-stream")
			_, _ = rec.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m_p\",\"model\":\"claude\",\"usage\":{\"input_tokens\":2}}}\n\n" +
				"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Safe Anthropic\"}}\n\n" +
				"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\n" +
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		}
		res := rec.Result()
		res.Request = req
		return res, nil
	})}

	orFree := &provider.Provider{
		ID: "or-free", Enabled: true, FreeOnly: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://or-402.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "openrouter"},
	}
	orPaid := &provider.Provider{
		ID: "or-paid", Enabled: true, FreeOnly: false,
		Endpoints: provider.Endpoints{OpenAIChat: "http://or-402.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "openrouter"},
	}
	oai := &provider.Provider{
		ID: "openai", Enabled: true,
		Endpoints: provider.Endpoints{OpenAIChat: "http://shape-oai.test/v1", OpenAIResponses: "http://shape-oai.test/v1"},
		Native:    []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "openai"},
	}
	anth := &provider.Provider{
		ID: "anthropic", Enabled: true,
		Endpoints: provider.Endpoints{Anthropic: "http://anth-prev.test"},
		Native:    []ir.Protocol{ir.ProtoAnthropic}, Prefer: ir.ProtoAnthropic,
		Keys: provider.NewKeyRing(false, "k"), Quirks: codec.Quirks{WebSearchMode: "anthropic"},
	}

	srv := New(provider.NewRegistryWithProviders(client, orFree, orPaid, oai, anth), gdb, nil)
	srv.Stream = &StreamPolicy{KeepaliveAfter: time.Hour, KeepaliveEvery: time.Hour, AnthropicPingEvery: time.Hour, HoldMax: time.Second, HoldMaxBytes: 1 << 20}

	// P1-5: FreeOnly OpenRouter candidate is filtered out when requesting web search.
	plan := &routing.Plan{
		ClientModel: "m",
		Candidates: []routing.Candidate{
			{Provider: orFree, UpstreamModel: "m"},
			{Provider: oai, UpstreamModel: "gpt-5"},
		},
	}
	if ge := plan.FilterSearch(&ir.Request{WebSearch: &ir.WebSearchConfig{Engine: "auto"}}, ir.ProtoOpenAIChat, false); ge != nil {
		t.Fatalf("unexpected search filter error: %+v", ge)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].Provider.ID != "openai" {
		t.Fatalf("expected FreeOnly OpenRouter filtered out, got %+v", plan.Candidates)
	}

	// P1-5: 402 on web search does not cool down or-paid, so immediate plain request still succeeds.
	req402 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"openai/gpt-4o","messages":[{"role":"user","content":"news"}],"tools":[{"type":"openrouter:web_search"}]}`))
	req402.Header.Set("X-Nexus-Provider", "or-paid")
	rec402 := httptest.NewRecorder()
	srv.HandleOpenAIChat(rec402, req402)
	if rec402.Code != 402 {
		t.Fatalf("expected 402 on unfunded OpenRouter web search, got %d %s", rec402.Code, rec402.Body.String())
	}
	if _, cooling := srv.Cooldown.Snapshot()["or-paid"]; cooling {
		t.Fatalf("expected search 402 not to cool down provider")
	}
	reqPlain := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"openai/gpt-4o","messages":[{"role":"user","content":"hi"}]}`))
	reqPlain.Header.Set("X-Nexus-Provider", "or-paid")
	recPlain := httptest.NewRecorder()
	srv.HandleOpenAIChat(recPlain, reqPlain)
	if recPlain.Code != 200 {
		t.Fatalf("expected immediate plain request after search 402 to succeed, got %d %s", recPlain.Code, recPlain.Body.String())
	}

	// P1-6: Responses shape refusal with WebSearch != nil must not downgrade to Chat with web_search_options.
	mu.Lock()
	callsBefore := len(seenCalls)
	mu.Unlock()
	reqShape := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5","input":"news","tools":[{"type":"web_search"}]}`))
	reqShape.Header.Set("X-Nexus-Provider", "openai")
	recShape := httptest.NewRecorder()
	srv.HandleOpenAIResponses(recShape, reqShape)
	mu.Lock()
	shapeCalls := append([]struct {
		host string
		path string
		body map[string]any
	}(nil), seenCalls[callsBefore:]...)
	mu.Unlock()
	if recShape.Code != 400 || len(shapeCalls) != 1 || shapeCalls[0].path != "/v1/responses" {
		t.Fatalf("expected single Responses attempt without Chat downgrade, got code=%d calls=%+v", recShape.Code, shapeCalls)
	}
	if srv.hasProtocolHint(routing.Candidate{Provider: oai, UpstreamModel: "gpt-5"}, ir.ProtoOpenAIResp) {
		t.Fatalf("expected web search shape refusal not to change the protocol of later requests")
	}

	// P2-4: Native tier preference must beat Tier 2 session stickiness on fresh turns,
	// while mid-turn RoleTool continuations stay pinned to the sticky backend.
	srv.observeRouting("sess-1", "native-sticky", "or-paid", ir.Usage{CacheReadTokens: 2048})
	nativePlan := &routing.Plan{
		ClientModel: "native-sticky",
		Candidates: []routing.Candidate{
			{Provider: orPaid, UpstreamModel: "openai/gpt-5"},
			{Provider: oai, UpstreamModel: "gpt-5"},
		},
	}
	routing.Order(nativePlan, &ir.Request{WebSearch: &ir.WebSearchConfig{Engine: "native"}}, "sess-1", srv.orderDependencies(), true)
	if nativePlan.Candidates[0].Provider.ID != "openai" {
		t.Fatalf("expected Tier 1 openai ahead of sticky Tier 2 or-paid in native mode, got %s", nativePlan.Candidates[0].Provider.ID)
	}
	toolTurnPlan := &routing.Plan{
		ClientModel: "native-sticky",
		Candidates: []routing.Candidate{
			{Provider: orPaid, UpstreamModel: "openai/gpt-5"},
			{Provider: oai, UpstreamModel: "gpt-5"},
		},
	}
	routing.Order(toolTurnPlan, &ir.Request{
		Messages:  []ir.Message{{Role: ir.RoleTool, Parts: []ir.Part{{Kind: ir.KindToolResult, CallID: "c1", Result: "ok"}}}},
		WebSearch: &ir.WebSearchConfig{Engine: "native"},
	}, "sess-1", srv.orderDependencies(), true)
	if toolTurnPlan.Candidates[0].Provider.ID != "or-paid" {
		t.Fatalf("expected mid-turn RoleTool continuation to stay on sticky or-paid, got %s", toolTurnPlan.Candidates[0].Provider.ID)
	}

	// Two-round P2-1: Concurrent FreeOnly runtime patches + web search candidate filtering must be race-free.
	var raceWG sync.WaitGroup
	raceWG.Add(2)
	go func() {
		defer raceWG.Done()
		for i := range 101 {
			v := i < 100 && i%2 == 0
			if _, err := srv.Registry.Catalog().ApplyProviderPatch(orPaid, provider.RuntimePatchOptions{FreeOnly: &v}); err != nil {
				t.Errorf("patch free-only: %v", err)
				return
			}
		}
	}()
	go func() {
		defer raceWG.Done()
		for i := 0; i < 100; i++ {
			p := &routing.Plan{
				ClientModel: "race-m",
				Candidates: []routing.Candidate{
					{Provider: orPaid, UpstreamModel: "openai/gpt-5"},
					{Provider: oai, UpstreamModel: "gpt-5"},
				},
			}
			_ = p.FilterSearch(&ir.Request{WebSearch: &ir.WebSearchConfig{Engine: "auto"}}, ir.ProtoOpenAIChat, false)
		}
	}()
	raceWG.Wait()

	// P0-1 end-to-end: Responses web_search_preview -> Anthropic uses web_search_20250305.
	reqPrev := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"claude-sonnet-4-5","input":"news","tools":[{"type":"web_search_preview"}]}`))
	reqPrev.Header.Set("X-Nexus-Provider", "anthropic")
	recPrev := httptest.NewRecorder()
	srv.HandleOpenAIResponses(recPrev, reqPrev)
	if recPrev.Code != 200 {
		t.Fatalf("expected 200 on Responses preview -> Anthropic, got %d %s", recPrev.Code, recPrev.Body.String())
	}
	mu.Lock()
	lastAnth := seenCalls[len(seenCalls)-1]
	mu.Unlock()
	anthTools := lastAnth.body["tools"].([]any)[0].(map[string]any)
	if anthTools["type"] != "web_search_20250305" {
		t.Fatalf("expected web_search_20250305 sent to Anthropic, got %+v", anthTools)
	}
}

// A coding agent offers web search next to its own tools on every request. A model whose backends
// cannot search still answers, without that tool; a request that is about searching is refused.
func TestOptionalSearchIsDropped(t *testing.T) {
	var sent map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = nil
		_ = json.NewDecoder(r.Body).Decode(&sent)
		if strings.HasSuffix(r.URL.Path, "/responses") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"r","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer upstream.Close()
	_, g := setupTestServer(t, &mockUpstreamBehavior{})
	s := New(provider.NewRegistryWithProviders(upstream.Client(),
		&provider.Provider{ID: "nvidia", Enabled: true, NoKey: true, StaticModels: []string{"glm"}, Endpoints: provider.Endpoints{OpenAIChat: upstream.URL}},
		&provider.Provider{ID: "amd", Enabled: true, NoKey: true, StaticModels: []string{"qwen"}, Native: []ir.Protocol{ir.ProtoOpenAIResp}, Endpoints: provider.Endpoints{OpenAIResponses: upstream.URL}}), g, nil)
	call := func(model, extra string) (int, string) {
		sent = nil
		rec := httptest.NewRecorder()
		s.HandleOpenAIResponses(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"`+model+`","input":"hi",`+extra+`}`)))
		return rec.Code, rec.Header().Get("X-Nexus-Conversion") + rec.Body.String()
	}
	const both = `"tools":[{"type":"function","name":"run","parameters":{"type":"object"}},{"type":"web_search"}]`
	for _, model := range []string{"glm", "qwen"} {
		code, out := call(model, both)
		if tools, _ := sent["tools"].([]any); code != 200 || len(tools) != 1 || strings.Contains(fmt.Sprint(sent), "web_search") {
			t.Fatalf("%s: %d %s %v", model, code, out, sent)
		}
		if model == "glm" && !strings.Contains(out, "tools.web_search") {
			t.Fatal(out)
		}
	}
	for _, extra := range []string{`"tools":[{"type":"web_search"}]`, both + `,"tool_choice":{"type":"web_search"}`, both + `,"tool_choice":"required"`} {
		if code, out := call("glm", extra); code != 400 || !strings.Contains(out, "web_search_not_supported") || sent != nil {
			t.Fatalf("%s: %d %s", extra, code, out)
		}
	}
}
