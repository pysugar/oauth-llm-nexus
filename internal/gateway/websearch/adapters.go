package websearch

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

var anthropicWebSearchVersion = regexp.MustCompile(`^web_search_\d{8}$`)

func init() {
	Register(openaiAdapter{})
	Register(anthropicAdapter{})
	Register(geminiAdapter{})
	Register(xaiAdapter{})
	Register(perplexityAdapter{})
	Register(openrouterAdapter{})
	Register(cloudflareAIGAdapter{})
	Register(litellmAdapter{name: "litellm"})
	Register(litellmAdapter{name: "new-api"})
}

func hasEP(ctx RouteContext, p ir.Protocol) bool {
	return ctx.HasEndpoint != nil && ctx.HasEndpoint(p)
}

func decisionMode(passthrough, promoted bool) string {
	if passthrough {
		return "passthrough"
	}
	if promoted {
		return "promoted"
	}
	return "translated"
}

func baseLowerModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 {
		m = m[idx+1:]
	}
	return m
}

func isSearchPreviewModel(model string) bool {
	m := baseLowerModel(model)
	return strings.Contains(m, "-search-preview") || strings.Contains(m, "-search-api")
}

func isXAIModel(model string) bool {
	return strings.Contains(baseLowerModel(model), "grok")
}

func isClaudeModel(model string) bool {
	return strings.Contains(baseLowerModel(model), "claude")
}

func isPerplexityModel(model string) bool {
	return strings.Contains(baseLowerModel(model), "sonar")
}

func isGeminiModel(model string) bool {
	return strings.Contains(baseLowerModel(model), "gemini")
}

func supportsGeminiMixedTools(model string) bool {
	m := baseLowerModel(model)
	return strings.Contains(m, "gemini-3") || strings.Contains(m, "gemini-4")
}

func isOpenAIModel(model string) bool {
	m := baseLowerModel(model)
	return strings.HasPrefix(m, "gpt-") || strings.HasPrefix(m, "o1") ||
		strings.HasPrefix(m, "o3") || strings.HasPrefix(m, "o4") ||
		strings.HasPrefix(m, "chatgpt-")
}

func appendToolJSON(body []byte, tool any) ([]byte, *ir.GatewayError) {
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, ir.NewError(400, "invalid_json", err.Error())
	}
	if obj == nil {
		obj = make(map[string]any)
	}
	var tools []any
	if existing, ok := obj["tools"].([]any); ok {
		tools = existing
	}
	tools = append(tools, tool)
	obj["tools"] = tools
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, ir.NewError(500, "marshal_error", err.Error())
	}
	return out, nil
}

func mergeTopLevelJSON(body []byte, fields map[string]any) ([]byte, *ir.GatewayError) {
	if len(fields) == 0 {
		return body, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, ir.NewError(400, "invalid_json", err.Error())
	}
	if obj == nil {
		obj = make(map[string]any)
	}
	for k, v := range fields {
		obj[k] = v
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, ir.NewError(500, "marshal_error", err.Error())
	}
	return out, nil
}

func flatLocation(loc *ir.WebSearchLocation, withType bool) map[string]any {
	if loc == nil {
		return nil
	}
	out := make(map[string]any)
	if loc.Country != "" {
		out["country"] = loc.Country
	}
	if loc.Region != "" {
		out["region"] = loc.Region
	}
	if loc.City != "" {
		out["city"] = loc.City
	}
	if loc.Timezone != "" {
		out["timezone"] = loc.Timezone
	}
	if !withType {
		if loc.Latitude != nil {
			out["latitude"] = *loc.Latitude
		}
		if loc.Longitude != nil {
			out["longitude"] = *loc.Longitude
		}
	}
	if len(out) == 0 {
		return nil
	}
	if withType {
		out["type"] = "approximate"
	}
	return out
}

func nestedChatLocation(loc *ir.WebSearchLocation) map[string]any {
	inner := flatLocation(loc, false)
	if len(inner) == 0 {
		return nil
	}
	return map[string]any{
		"type":        "approximate",
		"approximate": inner,
	}
}

// --- OpenAI (Tier 1) ---

type openaiAdapter struct{}

func (openaiAdapter) Name() string { return "openai" }
func (openaiAdapter) Tier() Tier   { return TierNative }

func (openaiAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	if ctx.FirstParty {
		return RouteDecision{}
	}
	if isSearchPreviewModel(ctx.Model) && hasEP(ctx, ir.ProtoOpenAIChat) && ctx.TargetProto == ir.ProtoOpenAIChat {
		pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoOpenAIChat && ctx.ClientProto == ir.ProtoOpenAIChat &&
			(ws.SourceDialect == "litellm" || ws.SourceDialect == "perplexity")
		return RouteDecision{
			Supported:   true,
			TargetProto: ir.ProtoOpenAIChat,
			Passthrough: pass,
			Mode:        decisionMode(pass, false),
		}
	}
	if hasEP(ctx, ir.ProtoOpenAIResp) {
		pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoOpenAIResp && ctx.ClientProto == ir.ProtoOpenAIResp &&
			ws.SourceDialect == "openai"
		promoted := ctx.TargetProto != ir.ProtoOpenAIResp
		return RouteDecision{
			Supported:   true,
			TargetProto: ir.ProtoOpenAIResp,
			Passthrough: pass,
			Stateless:   ctx.ClientProto != ir.ProtoOpenAIResp,
			Mode:        decisionMode(pass, promoted),
		}
	}
	return RouteDecision{}
}

func (openaiAdapter) ApplyRequest(proto ir.Protocol, _ string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil {
		return body, nil
	}
	switch proto {
	case ir.ProtoOpenAIChat:
		opts := map[string]any{}
		if ws.SearchContextSize != "" {
			opts["search_context_size"] = ws.SearchContextSize
		}
		if loc := nestedChatLocation(ws.UserLocation); loc != nil {
			opts["user_location"] = loc
		}
		return mergeTopLevelJSON(body, map[string]any{"web_search_options": opts})

	case ir.ProtoOpenAIResp:
		tool := map[string]any{"type": "web_search"}
		if ws.SearchContextSize != "" {
			tool["search_context_size"] = ws.SearchContextSize
		}
		if allow := CleanDomains(ws.AllowedDomains, 100); len(allow) > 0 {
			tool["filters"] = map[string]any{"allowed_domains": allow}
		} else if block := CleanDomains(ws.ExcludedDomains, 100); len(block) > 0 {
			tool["filters"] = map[string]any{"blocked_domains": block}
		}
		if loc := flatLocation(ws.UserLocation, true); loc != nil {
			tool["user_location"] = loc
		}
		return appendToolJSON(body, tool)
	}
	return body, nil
}

// --- Anthropic (Tier 1) ---

type anthropicAdapter struct{}

func (anthropicAdapter) Name() string { return "anthropic" }
func (anthropicAdapter) Tier() Tier   { return TierNative }

func (anthropicAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	if !hasEP(ctx, ir.ProtoAnthropic) {
		return RouteDecision{}
	}
	pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoAnthropic && ctx.ClientProto == ir.ProtoAnthropic &&
		ws.SourceDialect == "anthropic"
	promoted := ctx.TargetProto != ir.ProtoAnthropic
	return RouteDecision{
		Supported:   true,
		TargetProto: ir.ProtoAnthropic,
		Passthrough: pass,
		Mode:        decisionMode(pass, promoted),
	}
}

func (anthropicAdapter) ApplyRequest(proto ir.Protocol, _ string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil || proto != ir.ProtoAnthropic {
		return body, nil
	}
	toolType := "web_search_20250305"
	if ws.SourceDialect == "anthropic" && anthropicWebSearchVersion.MatchString(ws.ToolVersion) {
		toolType = ws.ToolVersion
	}
	tool := map[string]any{
		"type": toolType,
		"name": "web_search",
	}
	maxUses := ws.MaxUses
	if maxUses <= 0 && ws.MaxTotalResults > 0 {
		maxUses = ws.MaxTotalResults
		if maxUses > 5 {
			maxUses = 5
		}
	}
	if maxUses <= 0 {
		switch ws.SearchContextSize {
		case "low":
			maxUses = 1
		case "medium":
			maxUses = 5
		case "high":
			maxUses = 10
		}
	}
	if maxUses > 0 {
		tool["max_uses"] = maxUses
	}
	if allow := CleanDomains(ws.AllowedDomains, 0); len(allow) > 0 {
		tool["allowed_domains"] = allow
	} else if block := CleanDomains(ws.ExcludedDomains, 0); len(block) > 0 {
		tool["blocked_domains"] = block
	}
	if loc := flatLocation(ws.UserLocation, true); loc != nil {
		// Anthropic accepts approximate country/city/region/timezone without lat/lon.
		delete(loc, "latitude")
		delete(loc, "longitude")
		tool["user_location"] = loc
	}
	return appendToolJSON(body, tool)
}

// --- Google Gemini (Tier 1) ---

type geminiAdapter struct{}

func (geminiAdapter) Name() string { return "gemini" }
func (geminiAdapter) Tier() Tier   { return TierNative }

func (geminiAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	if !hasEP(ctx, ir.ProtoGemini) {
		return RouteDecision{}
	}
	if ctx.HasTools && !supportsGeminiMixedTools(ctx.Model) {
		return RouteDecision{}
	}
	pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoGemini && ctx.ClientProto == ir.ProtoGemini &&
		ws.SourceDialect == "gemini"
	promoted := ctx.TargetProto != ir.ProtoGemini
	return RouteDecision{
		Supported:   true,
		TargetProto: ir.ProtoGemini,
		Passthrough: pass,
		Mode:        decisionMode(pass, promoted),
	}
}

func (geminiAdapter) ApplyRequest(proto ir.Protocol, model string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil || proto != ir.ProtoGemini {
		return body, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, ir.NewError(400, "invalid_json", err.Error())
	}
	if obj == nil {
		obj = make(map[string]any)
	}
	var tools []any
	hasFuncDecls := false
	if existing, ok := obj["tools"].([]any); ok {
		tools = existing
		for _, item := range tools {
			if m, ok := item.(map[string]any); ok {
				if decls, ok := m["functionDeclarations"].([]any); ok && len(decls) > 0 {
					hasFuncDecls = true
					break
				}
			}
		}
	}
	if hasFuncDecls {
		if !supportsGeminiMixedTools(model) {
			return nil, ir.NewError(400, "web_search_not_supported",
				"model "+model+" does not support combining google_search with function declarations")
		}
		tc, _ := obj["toolConfig"].(map[string]any)
		if tc == nil {
			tc = make(map[string]any)
		}
		tc["includeServerSideToolInvocations"] = true
		// Gemini tool combination rejects AUTO mode once server-side tool invocations are enabled.
		if fcc, ok := tc["functionCallingConfig"].(map[string]any); ok {
			if mode, _ := fcc["mode"].(string); strings.EqualFold(mode, "AUTO") {
				fcc["mode"] = "VALIDATED"
			}
		}
		obj["toolConfig"] = tc
	}
	tools = append(tools, map[string]any{"google_search": map[string]any{}})
	obj["tools"] = tools

	out, err := json.Marshal(obj)
	if err != nil {
		return nil, ir.NewError(500, "marshal_error", err.Error())
	}
	return out, nil
}

// --- xAI (Tier 1) ---

type xaiAdapter struct{}

func (xaiAdapter) Name() string { return "xai" }
func (xaiAdapter) Tier() Tier   { return TierNative }

func (xaiAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	if !hasEP(ctx, ir.ProtoOpenAIResp) {
		return RouteDecision{}
	}
	pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoOpenAIResp && ctx.ClientProto == ir.ProtoOpenAIResp &&
		(ws.SourceDialect == "openai" || ws.SourceDialect == "xai")
	promoted := ctx.TargetProto != ir.ProtoOpenAIResp
	return RouteDecision{
		Supported:   true,
		TargetProto: ir.ProtoOpenAIResp,
		Passthrough: pass,
		Stateless:   ctx.ClientProto != ir.ProtoOpenAIResp,
		Mode:        decisionMode(pass, promoted),
	}
}

func (xaiAdapter) ApplyRequest(proto ir.Protocol, _ string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil || proto != ir.ProtoOpenAIResp {
		return body, nil
	}
	tool := map[string]any{"type": "web_search"}
	if allow := CleanDomains(ws.AllowedDomains, 5); len(allow) > 0 {
		tool["filters"] = map[string]any{"allowed_domains": allow}
	} else if block := CleanDomains(ws.ExcludedDomains, 5); len(block) > 0 {
		tool["filters"] = map[string]any{"excluded_domains": block}
	}
	out, ge := appendToolJSON(body, tool)
	if ge != nil {
		return nil, ge
	}
	if ws.IncludeSocial {
		return appendToolJSON(out, map[string]any{"type": "x_search"})
	}
	return out, nil
}

// --- Perplexity (Tier 1) ---

type perplexityAdapter struct{}

func (perplexityAdapter) Name() string { return "perplexity" }
func (perplexityAdapter) Tier() Tier   { return TierNative }

func (perplexityAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	if !hasEP(ctx, ir.ProtoOpenAIChat) {
		return RouteDecision{}
	}
	pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoOpenAIChat && ctx.ClientProto == ir.ProtoOpenAIChat &&
		ws.SourceDialect == "perplexity"
	promoted := ctx.TargetProto != ir.ProtoOpenAIChat
	return RouteDecision{
		Supported:   true,
		TargetProto: ir.ProtoOpenAIChat,
		Passthrough: pass,
		Mode:        decisionMode(pass, promoted),
	}
}

func (perplexityAdapter) ApplyRequest(proto ir.Protocol, _ string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil || proto != ir.ProtoOpenAIChat {
		return body, nil
	}
	patch := make(map[string]any)
	wsOpts := make(map[string]any)
	if ws.SearchContextSize != "" {
		wsOpts["search_context_size"] = ws.SearchContextSize
	}
	if loc := flatLocation(ws.UserLocation, false); loc != nil {
		wsOpts["user_location"] = loc
	}
	if len(wsOpts) > 0 {
		patch["web_search_options"] = wsOpts
	}
	if allow := CleanDomains(ws.AllowedDomains, 10); len(allow) > 0 {
		patch["search_domain_filter"] = allow
	} else if block := CleanDomains(ws.ExcludedDomains, 10); len(block) > 0 {
		denied := make([]string, 0, len(block))
		for _, d := range block {
			denied = append(denied, "-"+d)
		}
		patch["search_domain_filter"] = denied
	}
	if ws.Recency != "" {
		patch["search_recency_filter"] = ws.Recency
	}
	return mergeTopLevelJSON(body, patch)
}

// --- OpenRouter Relay (Tier 2) ---

type openrouterAdapter struct{}

func (openrouterAdapter) Name() string { return "openrouter" }
func (openrouterAdapter) Tier() Tier   { return TierRelay }

func (openrouterAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	if ctx.FreeOnly {
		return RouteDecision{}
	}
	target := ctx.TargetProto
	passthrough := ctx.Passthrough
	if target == ir.ProtoGemini || !hasEP(ctx, target) {
		passthrough = false
		target = ""
		for _, candidate := range []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic} {
			if hasEP(ctx, candidate) {
				target = candidate
				break
			}
		}
		if target == "" {
			return RouteDecision{}
		}
	}
	if passthrough && ws.SourceDialect != "openrouter" {
		passthrough = false
	}
	return RouteDecision{
		Supported:   true,
		TargetProto: target,
		Passthrough: passthrough,
		Mode:        decisionMode(passthrough, false),
	}
}

func (openrouterAdapter) ApplyRequest(_ ir.Protocol, _ string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil {
		return body, nil
	}
	return appendToolJSON(body, BuildOpenRouterTool(ws))
}

// --- Cloudflare AI Gateway Relay (Tier 2, Composable Delegate) ---

type cloudflareAIGAdapter struct{}

func (cloudflareAIGAdapter) Name() string { return "cloudflare-aig" }
func (cloudflareAIGAdapter) Tier() Tier   { return TierRelay }

func (cloudflareAIGAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	switch ctx.TargetProto {
	case ir.ProtoAnthropic:
		return anthropicAdapter{}.Plan(ctx, ws)
	case ir.ProtoGemini:
		return geminiAdapter{}.Plan(ctx, ws)
	case ir.ProtoOpenAIResp:
		if isXAIModel(ctx.Model) {
			return xaiAdapter{}.Plan(ctx, ws)
		}
		return openaiAdapter{}.Plan(ctx, ws)
	default:
		if isPerplexityModel(ctx.Model) {
			return perplexityAdapter{}.Plan(ctx, ws)
		}
		if isClaudeModel(ctx.Model) && hasEP(ctx, ir.ProtoAnthropic) {
			return anthropicAdapter{}.Plan(ctx, ws)
		}
		if isGeminiModel(ctx.Model) && hasEP(ctx, ir.ProtoGemini) {
			return geminiAdapter{}.Plan(ctx, ws)
		}
		if isXAIModel(ctx.Model) && hasEP(ctx, ir.ProtoOpenAIResp) {
			return xaiAdapter{}.Plan(ctx, ws)
		}
		if isOpenAIModel(ctx.Model) && !isSearchPreviewModel(ctx.Model) && hasEP(ctx, ir.ProtoOpenAIResp) {
			return openaiAdapter{}.Plan(ctx, ws)
		}
		return litellmAdapter{name: "cloudflare-aig"}.Plan(ctx, ws)
	}
}

func (cloudflareAIGAdapter) ApplyRequest(proto ir.Protocol, model string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	switch proto {
	case ir.ProtoAnthropic:
		return anthropicAdapter{}.ApplyRequest(proto, model, body, ws)
	case ir.ProtoGemini:
		return geminiAdapter{}.ApplyRequest(proto, model, body, ws)
	case ir.ProtoOpenAIResp:
		if isXAIModel(model) {
			return xaiAdapter{}.ApplyRequest(proto, model, body, ws)
		}
		return openaiAdapter{}.ApplyRequest(proto, model, body, ws)
	default:
		if isPerplexityModel(model) {
			return perplexityAdapter{}.ApplyRequest(proto, model, body, ws)
		}
		return litellmAdapter{name: "cloudflare-aig"}.ApplyRequest(proto, model, body, ws)
	}
}

// --- LiteLLM / New API Relay (Tier 2, Composable Delegate) ---

type litellmAdapter struct {
	name string
}

func (l litellmAdapter) Name() string { return l.name }
func (litellmAdapter) Tier() Tier     { return TierRelay }

func (litellmAdapter) Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision {
	switch ctx.TargetProto {
	case ir.ProtoAnthropic:
		return anthropicAdapter{}.Plan(ctx, ws)
	case ir.ProtoGemini:
		return geminiAdapter{}.Plan(ctx, ws)
	case ir.ProtoOpenAIResp:
		if isXAIModel(ctx.Model) {
			return xaiAdapter{}.Plan(ctx, ws)
		}
		return openaiAdapter{}.Plan(ctx, ws)
	case ir.ProtoOpenAIChat:
		if !hasEP(ctx, ir.ProtoOpenAIChat) {
			return RouteDecision{}
		}
		pass := ctx.Passthrough && ctx.TargetProto == ir.ProtoOpenAIChat && ctx.ClientProto == ir.ProtoOpenAIChat &&
			(ws.SourceDialect == "litellm" || ws.SourceDialect == "perplexity" || ws.SourceDialect == "alibaba")
		return RouteDecision{
			Supported:   true,
			TargetProto: ir.ProtoOpenAIChat,
			Passthrough: pass,
			Mode:        decisionMode(pass, false),
		}
	default:
		return RouteDecision{}
	}
}

func (litellmAdapter) ApplyRequest(proto ir.Protocol, model string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil {
		return body, nil
	}
	switch proto {
	case ir.ProtoAnthropic:
		return anthropicAdapter{}.ApplyRequest(proto, model, body, ws)
	case ir.ProtoGemini:
		return geminiAdapter{}.ApplyRequest(proto, model, body, ws)
	case ir.ProtoOpenAIResp:
		if isXAIModel(model) {
			return xaiAdapter{}.ApplyRequest(proto, model, body, ws)
		}
		return openaiAdapter{}.ApplyRequest(proto, model, body, ws)
	case ir.ProtoOpenAIChat:
		if isPerplexityModel(model) {
			return perplexityAdapter{}.ApplyRequest(proto, model, body, ws)
		}
		return openaiAdapter{}.ApplyRequest(ir.ProtoOpenAIChat, model, body, ws)
	}
	return body, nil
}
