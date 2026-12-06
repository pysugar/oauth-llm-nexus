package websearch

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

func TestCleanDomainsAndNormalize(t *testing.T) {
	got := CleanDomains([]string{
		"https://www.OpenAI.com/docs/models",
		"http://github.com/yetone/magpie",
		"openai.com",
		"bad domain.com",
		"   ",
		"go.dev",
		"docs.python.org",
		"news.ycombinator.com",
	}, 4)
	want := []string{"openai.com", "github.com", "go.dev", "docs.python.org"}
	if !slices.Equal(got, want) {
		t.Fatalf("CleanDomains=%v want %v", got, want)
	}
	if NormalizeContextSize(" HIGH ") != "high" || NormalizeContextSize("invalid") != "" {
		t.Fatalf("unexpected NormalizeContextSize")
	}
	if NormalizeRecency(" Week ") != "week" || NormalizeRecency("decade") != "" {
		t.Fatalf("unexpected NormalizeRecency")
	}
}

func TestParseLocationAndWebSearchOptions(t *testing.T) {
	nested := json.RawMessage(`{"type":"approximate","approximate":{"country":"US","city":"San Francisco","region":"CA","timezone":"America/Los_Angeles"}}`)
	loc := ParseLocation(nested)
	if loc == nil || loc.Country != "US" || loc.City != "San Francisco" || loc.Region != "CA" {
		t.Fatalf("unexpected nested ParseLocation: %+v", loc)
	}

	flat := json.RawMessage(`{"type":"approximate","country":"CN","city":"Shanghai","latitude":31.23,"longitude":121.47}`)
	loc2 := ParseLocation(flat)
	if loc2 == nil || loc2.Country != "CN" || loc2.City != "Shanghai" || loc2.Latitude == nil || *loc2.Latitude != 31.23 {
		t.Fatalf("unexpected flat ParseLocation: %+v", loc2)
	}

	wsEmpty, ge := ParseWebSearchOptions(json.RawMessage(`{}`))
	if ge != nil || wsEmpty == nil || wsEmpty.Engine != "auto" || wsEmpty.SourceDialect != "litellm" {
		t.Fatalf("expected empty web_search_options to enable auto search, got ws=%+v ge=%+v", wsEmpty, ge)
	}

	wsFull, ge := ParseWebSearchOptions(json.RawMessage(`{"search_context_size":"HIGH","user_location":{"type":"approximate","approximate":{"country":"JP","city":"Tokyo"}}}`))
	if ge != nil || wsFull.SearchContextSize != "high" || wsFull.UserLocation == nil || wsFull.UserLocation.City != "Tokyo" {
		t.Fatalf("unexpected full web_search_options parse: %+v, ge=%+v", wsFull, ge)
	}

	if _, ge := ParseWebSearchOptions(json.RawMessage(`{bad`)); ge == nil || ge.HTTPStatus != 400 {
		t.Fatalf("expected 400 on malformed web_search_options, got %+v", ge)
	}
}

func TestAdaptersPlanAndApply(t *testing.T) {
	allEP := func(ir.Protocol) bool { return true }
	chatOnlyEP := func(p ir.Protocol) bool { return p == ir.ProtoOpenAIChat }
	baseBody := []byte(`{"model":"m","messages":[{"role":"user","content":"news"}]}`)
	loc := &ir.WebSearchConfig{
		Engine:            "native",
		SearchContextSize: "low",
		AllowedDomains:    []string{"https://www.openai.com/news"},
		ExcludedDomains:   []string{"spam.example"},
		UserLocation:      &ir.WebSearchLocation{Country: "US", City: "Austin", Region: "TX"},
		Recency:           "week",
		IncludeSocial:     true,
		SourceDialect:     "litellm",
	}

	// 1. OpenAI: regular model promotes to Responses, -search-api stays on Chat.
	oai, ok := For("openai")
	if !ok || oai.Tier() != TierNative {
		t.Fatalf("expected openai TierNative adapter")
	}
	dec := oai.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Passthrough: true, Model: "gpt-5", HasEndpoint: allEP}, loc)
	if !dec.Supported || dec.TargetProto != ir.ProtoOpenAIResp || dec.Passthrough || !dec.Stateless || dec.Mode != "promoted" {
		t.Fatalf("unexpected openai regular Plan: %+v", dec)
	}
	applied, ge := oai.ApplyRequest(ir.ProtoOpenAIResp, "gpt-5", baseBody, loc)
	if ge != nil {
		t.Fatalf("openai ApplyRequest failed: %+v", ge)
	}
	s := string(applied)
	if !strings.Contains(s, `"type":"web_search"`) || !strings.Contains(s, `"allowed_domains":["openai.com"]`) || strings.Contains(s, "blocked_domains") {
		t.Fatalf("unexpected openai Responses payload: %s", s)
	}

	decPrev := oai.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Passthrough: true, Model: "gpt-5-search-api", HasEndpoint: allEP}, loc)
	if !decPrev.Supported || decPrev.TargetProto != ir.ProtoOpenAIChat || !decPrev.Passthrough {
		t.Fatalf("expected gpt-5-search-api to stay on Chat passthrough, got %+v", decPrev)
	}
	chatApplied, ge := oai.ApplyRequest(ir.ProtoOpenAIChat, "gpt-5-search-api", baseBody, loc)
	if ge != nil || !strings.Contains(string(chatApplied), `"web_search_options"`) || !strings.Contains(string(chatApplied), `"approximate"`) {
		t.Fatalf("unexpected openai Chat apply: err=%+v body=%s", ge, chatApplied)
	}

	// 2. Anthropic: search_context_size=low -> max_uses=1, honors web_search_20260209 only for anthropic dialect.
	anth, _ := For("anthropic")
	anthBody, ge := anth.ApplyRequest(ir.ProtoAnthropic, "claude-sonnet-4-5", baseBody, &ir.WebSearchConfig{
		SearchContextSize: "low",
		ToolVersion:       "web_search_20260209",
		SourceDialect:     "anthropic",
		ExcludedDomains:   []string{"https://example.org/foo"},
		UserLocation:      &ir.WebSearchLocation{Country: "US", City: "NYC"},
	})
	if ge != nil {
		t.Fatalf("anthropic ApplyRequest failed: %+v", ge)
	}
	var anthObj map[string]any
	_ = json.Unmarshal(anthBody, &anthObj)
	wsAnth := anthObj["tools"].([]any)[0].(map[string]any)
	if wsAnth["type"] != "web_search_20260209" || wsAnth["max_uses"] != float64(1) {
		t.Fatalf("unexpected anthropic web search tool: %+v", wsAnth)
	}
	if bd := wsAnth["blocked_domains"].([]any); len(bd) != 1 || bd[0] != "example.org" {
		t.Fatalf("unexpected anthropic blocked_domains: %+v", wsAnth)
	}

	// 3. Gemini 3+ with functionDeclarations sets includeServerSideToolInvocations and upgrades AUTO -> VALIDATED.
	gem, _ := For("gemini")
	gemBody := []byte(`{"contents":[],"tools":[{"functionDeclarations":[{"name":"calc"}]}],"toolConfig":{"functionCallingConfig":{"mode":"AUTO"}}}`)
	gemOut, ge := gem.ApplyRequest(ir.ProtoGemini, "gemini-3-pro", gemBody, loc)
	if ge != nil {
		t.Fatalf("gemini ApplyRequest failed: %+v", ge)
	}
	var gemObj map[string]any
	_ = json.Unmarshal(gemOut, &gemObj)
	tc := gemObj["toolConfig"].(map[string]any)
	if tc["includeServerSideToolInvocations"] != true || tc["functionCallingConfig"].(map[string]any)["mode"] != "VALIDATED" {
		t.Fatalf("unexpected gemini toolConfig (expected VALIDATED): %+v", tc)
	}

	// 4. xAI promotes to Responses, caps domains at 5, drops location/context size, appends x_search.
	xai, _ := For("xai")
	decXAI := xai.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Model: "grok-4", HasEndpoint: allEP}, loc)
	if !decXAI.Supported || decXAI.TargetProto != ir.ProtoOpenAIResp || decXAI.Mode != "promoted" {
		t.Fatalf("unexpected xai Plan: %+v", decXAI)
	}
	xaiOut, ge := xai.ApplyRequest(ir.ProtoOpenAIResp, "grok-4", baseBody, &ir.WebSearchConfig{
		AllowedDomains:    []string{"1.com", "2.com", "3.com", "4.com", "5.com", "6.com"},
		SearchContextSize: "high",
		UserLocation:      &ir.WebSearchLocation{Country: "US"},
		IncludeSocial:     true,
	})
	if ge != nil {
		t.Fatalf("xai ApplyRequest failed: %+v", ge)
	}
	xs := string(xaiOut)
	if strings.Contains(xs, "6.com") || strings.Contains(xs, "search_context_size") || strings.Contains(xs, "user_location") || !strings.Contains(xs, `"x_search"`) {
		t.Fatalf("unexpected xai payload: %s", xs)
	}

	// 5. Perplexity injects flat web_search_options, -denylist, recency.
	pplx, _ := For("perplexity")
	pplxOut, ge := pplx.ApplyRequest(ir.ProtoOpenAIChat, "sonar-pro", baseBody, &ir.WebSearchConfig{
		SearchContextSize: "medium",
		ExcludedDomains:   []string{"reddit.com"},
		Recency:           "day",
		UserLocation:      &ir.WebSearchLocation{Country: "GB"},
	})
	if ge != nil {
		t.Fatalf("perplexity ApplyRequest failed: %+v", ge)
	}
	ps := string(pplxOut)
	if !strings.Contains(ps, `"search_domain_filter":["-reddit.com"]`) || !strings.Contains(ps, `"search_recency_filter":"day"`) {
		t.Fatalf("unexpected perplexity payload: %s", ps)
	}

	// 6. Relay adapters: cloudflare-aig & new-api delegation + TierRelay ordering check.
	cf, _ := For("cloudflare-aig")
	newapi, _ := For("new-api")
	if cf.Tier() != TierRelay || newapi.Tier() != TierRelay {
		t.Fatalf("expected relay adapters to report TierRelay")
	}
	cfClaude := cf.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Model: "anthropic/claude-3-7-sonnet", HasEndpoint: allEP}, loc)
	if !cfClaude.Supported || cfClaude.TargetProto != ir.ProtoAnthropic || cfClaude.Mode != "promoted" {
		t.Fatalf("expected cloudflare-aig to promote claude to anthropic, got %+v", cfClaude)
	}
	cfCompat := cf.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Model: "deepseek-chat", HasEndpoint: chatOnlyEP}, loc)
	if !cfCompat.Supported || cfCompat.TargetProto != ir.ProtoOpenAIChat {
		t.Fatalf("expected cloudflare-aig compat chat fallback, got %+v", cfCompat)
	}
	naChat, ge := newapi.ApplyRequest(ir.ProtoOpenAIChat, "gpt-4o", baseBody, &ir.WebSearchConfig{Engine: "auto"})
	if ge != nil || !strings.Contains(string(naChat), `"web_search_options":{}`) {
		t.Fatalf("expected new-api chat injection with web_search_options:{}, got err=%+v body=%s", ge, naChat)
	}
}

func TestWebSearchReviewRegressionAdapters(t *testing.T) {
	allEP := func(ir.Protocol) bool { return true }
	baseBody := []byte(`{"model":"m","messages":[{"role":"user","content":"news"}]}`)

	// P0-1: Non-anthropic ToolVersion (e.g. web_search_preview) must fall back to web_search_20250305.
	anth, _ := For("anthropic")
	for _, tv := range []string{"web_search_preview", "web_search_2025_08_26"} {
		out, ge := anth.ApplyRequest(ir.ProtoAnthropic, "claude-sonnet-4-5", baseBody, &ir.WebSearchConfig{
			ToolVersion:   tv,
			SourceDialect: "openai",
		})
		if ge != nil || !strings.Contains(string(out), `"type":"web_search_20250305"`) {
			t.Fatalf("expected safe Anthropic tool type for %q, got err=%+v body=%s", tv, ge, out)
		}
	}

	// P2-6: Native MaxUses preserved while non-Anthropic MaxTotalResults capped at 5.
	outNativeMax, ge := anth.ApplyRequest(ir.ProtoAnthropic, "claude-sonnet-4-5", baseBody, &ir.WebSearchConfig{
		MaxUses:         8,
		MaxTotalResults: 12,
		SourceDialect:   "anthropic",
	})
	if ge != nil || !strings.Contains(string(outNativeMax), `"max_uses":8`) {
		t.Fatalf("expected native max_uses=8, got err=%+v body=%s", ge, outNativeMax)
	}
	outCappedMax, ge := anth.ApplyRequest(ir.ProtoAnthropic, "claude-sonnet-4-5", baseBody, &ir.WebSearchConfig{
		MaxTotalResults: 15,
		SourceDialect:   "openrouter",
	})
	if ge != nil || !strings.Contains(string(outCappedMax), `"max_uses":5`) {
		t.Fatalf("expected capped max_uses=5, got err=%+v body=%s", ge, outCappedMax)
	}

	// P1-5: OpenRouter refuses web search when FreeOnly=true.
	or, _ := For("openrouter")
	if dec := or.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Passthrough: true, FreeOnly: true, HasEndpoint: allEP}, &ir.WebSearchConfig{Engine: "auto", SourceDialect: "openrouter"}); dec.Supported {
		t.Fatalf("expected FreeOnly OpenRouter to reject web search, got %+v", dec)
	}
	if dec := or.Plan(RouteContext{ClientProto: ir.ProtoOpenAIChat, TargetProto: ir.ProtoOpenAIChat, Passthrough: true, FreeOnly: false, HasEndpoint: allEP}, &ir.WebSearchConfig{Engine: "auto", SourceDialect: "openrouter"}); !dec.Supported || !dec.Passthrough {
		t.Fatalf("expected paid OpenRouter to support passthrough web search, got %+v", dec)
	}

	// P2-2: Native adapters and litellm must never override ctx.Passthrough=false.
	for _, tc := range []struct {
		name    string
		proto   ir.Protocol
		dialect string
		model   string
	}{
		{"openai", ir.ProtoOpenAIResp, "openai", "gpt-5"},
		{"anthropic", ir.ProtoAnthropic, "anthropic", "claude-sonnet-4-5"},
		{"gemini", ir.ProtoGemini, "gemini", "gemini-2.5-flash"},
		{"xai", ir.ProtoOpenAIResp, "xai", "grok-4"},
		{"perplexity", ir.ProtoOpenAIChat, "perplexity", "sonar-pro"},
		{"litellm", ir.ProtoOpenAIChat, "litellm", "gpt-4o"},
	} {
		adp, _ := For(tc.name)
		dec := adp.Plan(RouteContext{
			ClientProto: tc.proto,
			TargetProto: tc.proto,
			Passthrough: false,
			Model:       tc.model,
			HasEndpoint: allEP,
		}, &ir.WebSearchConfig{Engine: "auto", SourceDialect: tc.dialect})
		if dec.Passthrough {
			t.Fatalf("%s unexpectedly forced Passthrough=true when ctx.Passthrough=false: %+v", tc.name, dec)
		}
	}

	// Two-round P1: Only Gemini 3/4 allow combining google_search with functionDeclarations; Gemini 2.5 and 2.0 must be rejected.
	gem, _ := For("gemini")
	for _, disallowed := range []string{"gemini-2.5-pro", "gemini-2.5-flash", "gemini-2.0-flash"} {
		if dec := gem.Plan(RouteContext{ClientProto: ir.ProtoGemini, TargetProto: ir.ProtoGemini, Passthrough: true, Model: disallowed, HasTools: true, HasEndpoint: allEP}, &ir.WebSearchConfig{Engine: "auto"}); dec.Supported {
			t.Fatalf("expected %s mixed tools to be rejected in Plan, got %+v", disallowed, dec)
		}
		gemMixedBody := []byte(`{"contents":[],"tools":[{"functionDeclarations":[{"name":"calc"}]}]}`)
		if _, ge := gem.ApplyRequest(ir.ProtoGemini, disallowed, gemMixedBody, &ir.WebSearchConfig{Engine: "auto"}); ge == nil || ge.HTTPStatus != 400 || ge.Code != "web_search_not_supported" {
			t.Fatalf("expected %s mixed tools to return 400 web_search_not_supported, got %+v", disallowed, ge)
		}
	}
	if dec := gem.Plan(RouteContext{ClientProto: ir.ProtoGemini, TargetProto: ir.ProtoGemini, Passthrough: true, Model: "gemini-2.5-pro", HasTools: false, HasEndpoint: allEP}, &ir.WebSearchConfig{Engine: "auto"}); !dec.Supported {
		t.Fatalf("expected gemini-2.5-pro search without function tools to remain supported")
	}
	for _, allowed := range []string{"gemini-3-flash", "gemini-4-pro"} {
		if dec := gem.Plan(RouteContext{ClientProto: ir.ProtoGemini, TargetProto: ir.ProtoGemini, Passthrough: true, Model: allowed, HasTools: true, HasEndpoint: allEP}, &ir.WebSearchConfig{Engine: "auto"}); !dec.Supported {
			t.Fatalf("expected %s mixed tools to be supported in Plan", allowed)
		}
	}
	gem3AnyBody := []byte(`{"contents":[],"tools":[{"functionDeclarations":[{"name":"calc"}]}],"toolConfig":{"functionCallingConfig":{"mode":"ANY"}}}`)
	gem3AnyOut, ge := gem.ApplyRequest(ir.ProtoGemini, "gemini-3-flash", gem3AnyBody, &ir.WebSearchConfig{Engine: "auto"})
	if ge != nil || !strings.Contains(string(gem3AnyOut), `"includeServerSideToolInvocations":true`) || !strings.Contains(string(gem3AnyOut), `"mode":"ANY"`) {
		t.Fatalf("expected gemini-3-flash ANY preserved with includeServerSideToolInvocations, got err=%+v body=%s", ge, gem3AnyOut)
	}
	gem4Body := []byte(`{"contents":[],"tools":[{"functionDeclarations":[{"name":"calc"}]}]}`)
	gem4Out, ge := gem.ApplyRequest(ir.ProtoGemini, "gemini-4-pro", gem4Body, &ir.WebSearchConfig{Engine: "auto"})
	if ge != nil || !strings.Contains(string(gem4Out), `"includeServerSideToolInvocations":true`) {
		t.Fatalf("expected gemini-4-pro mixed tools to include includeServerSideToolInvocations, got err=%+v body=%s", ge, gem4Out)
	}
}
