package websearch

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

type openRouterWebSearchParams struct {
	Engine            string          `json:"engine"`
	MaxResults        int             `json:"max_results"`
	MaxTotalResults   int             `json:"max_total_results"`
	AllowedDomains    []string        `json:"allowed_domains"`
	ExcludedDomains   []string        `json:"excluded_domains"`
	SearchContextSize string          `json:"search_context_size"`
	UserLocation      json.RawMessage `json:"user_location"`
}

// CleanDomain normalizes a URL or host string into a bare lowercase domain without scheme,
// leading www., or path suffix (similar to Magpie's siteOf).
func CleanDomain(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			s = u.Host
		}
	}
	s = strings.ToLower(s)
	s = strings.TrimPrefix(s, "www.")
	s, _, _ = strings.Cut(s, "/")
	if s == "" || strings.ContainsAny(s, " \t\r\n\"'") {
		return ""
	}
	return s
}

// CleanDomains cleans and deduplicates domain entries, optionally capping the slice at limit (>0).
func CleanDomains(in []string, limit int) []string {
	if len(in) == 0 {
		return nil
	}
	var out []string
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		d := CleanDomain(raw)
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// NormalizeContextSize normalizes search context size to "low", "medium", or "high".
func NormalizeContextSize(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low", "medium", "high":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return ""
	}
}

// NormalizeRecency normalizes Perplexity-style recency windows.
func NormalizeRecency(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "hour", "day", "week", "month", "year":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return ""
	}
}

// ParseLocation parses either nested Chat user_location (`{type:"approximate", approximate:{...}}`)
// or flat Responses/Anthropic/Perplexity user_location JSON objects.
func ParseLocation(raw json.RawMessage) *ir.WebSearchLocation {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var envelope struct {
		Country     string                `json:"country"`
		Region      string                `json:"region"`
		City        string                `json:"city"`
		Timezone    string                `json:"timezone"`
		Latitude    *float64              `json:"latitude"`
		Longitude   *float64              `json:"longitude"`
		Approximate *ir.WebSearchLocation `json:"approximate"`
	}
	if err := json.Unmarshal([]byte(trimmed), &envelope); err != nil {
		return nil
	}
	loc := ir.WebSearchLocation{
		Country:   strings.TrimSpace(envelope.Country),
		Region:    strings.TrimSpace(envelope.Region),
		City:      strings.TrimSpace(envelope.City),
		Timezone:  strings.TrimSpace(envelope.Timezone),
		Latitude:  envelope.Latitude,
		Longitude: envelope.Longitude,
	}
	if envelope.Approximate != nil {
		if loc.Country == "" {
			loc.Country = strings.TrimSpace(envelope.Approximate.Country)
		}
		if loc.Region == "" {
			loc.Region = strings.TrimSpace(envelope.Approximate.Region)
		}
		if loc.City == "" {
			loc.City = strings.TrimSpace(envelope.Approximate.City)
		}
		if loc.Timezone == "" {
			loc.Timezone = strings.TrimSpace(envelope.Approximate.Timezone)
		}
		if loc.Latitude == nil {
			loc.Latitude = envelope.Approximate.Latitude
		}
		if loc.Longitude == nil {
			loc.Longitude = envelope.Approximate.Longitude
		}
	}
	if loc.Country == "" && loc.Region == "" && loc.City == "" && loc.Timezone == "" && loc.Latitude == nil && loc.Longitude == nil {
		return nil
	}
	return &loc
}

// ParseOpenRouterTool parses an OpenRouter openrouter:web_search (or compatible web search tool)
// configuration and validates that engine is only "", "auto", or "native".
func ParseOpenRouterTool(
	rawParams json.RawMessage,
	fallbackEngine string,
	maxResults int,
	maxTotalResults int,
	allowedDomains []string,
	excludedDomains []string,
	contextSize string,
	userLocation json.RawMessage,
) (*ir.WebSearchConfig, *ir.GatewayError) {
	var params openRouterWebSearchParams
	if len(rawParams) > 0 && string(rawParams) != "null" {
		if err := json.Unmarshal(rawParams, &params); err != nil {
			return nil, ir.NewError(400, "invalid_web_search_parameters",
				"invalid openrouter:web_search parameters: "+err.Error())
		}
	}
	engRaw := params.Engine
	if engRaw == "" {
		engRaw = fallbackEngine
	}
	engine, ge := ir.ParseWebSearchEngine(engRaw)
	if ge != nil {
		return nil, ge
	}
	if params.MaxResults == 0 {
		params.MaxResults = maxResults
	}
	if params.MaxTotalResults == 0 {
		params.MaxTotalResults = maxTotalResults
	}
	if len(params.AllowedDomains) == 0 && len(allowedDomains) > 0 {
		params.AllowedDomains = allowedDomains
	}
	if len(params.ExcludedDomains) == 0 && len(excludedDomains) > 0 {
		params.ExcludedDomains = excludedDomains
	}
	if params.SearchContextSize == "" {
		params.SearchContextSize = contextSize
	}
	loc := ParseLocation(params.UserLocation)
	if loc == nil {
		loc = ParseLocation(userLocation)
	}
	return &ir.WebSearchConfig{
		Engine:            engine,
		MaxResults:        params.MaxResults,
		MaxTotalResults:   params.MaxTotalResults,
		AllowedDomains:    CleanDomains(params.AllowedDomains, 0),
		ExcludedDomains:   CleanDomains(params.ExcludedDomains, 0),
		SearchContextSize: NormalizeContextSize(params.SearchContextSize),
		UserLocation:      loc,
		SourceDialect:     "openrouter",
	}, nil
}

// ParseWebSearchOptions parses LiteLLM / OpenAI Chat / Perplexity top-level `web_search_options`.
func ParseWebSearchOptions(raw json.RawMessage) (*ir.WebSearchConfig, *ir.GatewayError) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var opts struct {
		SearchContextSize string          `json:"search_context_size"`
		UserLocation      json.RawMessage `json:"user_location"`
	}
	if err := json.Unmarshal([]byte(trimmed), &opts); err != nil {
		return nil, ir.NewError(400, "invalid_web_search_options",
			"invalid web_search_options: "+err.Error())
	}
	return &ir.WebSearchConfig{
		Engine:            "auto",
		SearchContextSize: NormalizeContextSize(opts.SearchContextSize),
		UserLocation:      ParseLocation(opts.UserLocation),
		SourceDialect:     "litellm",
	}, nil
}

// BuildOpenRouterTool renders an OpenRouter openrouter:web_search server tool payload.
func BuildOpenRouterTool(ws *ir.WebSearchConfig) map[string]any {
	engine := "auto"
	if ws != nil && ws.Engine == "native" {
		engine = "native"
	}
	params := map[string]any{
		"engine": engine,
	}
	if ws != nil {
		if ws.MaxResults > 0 {
			params["max_results"] = ws.MaxResults
		}
		if ws.MaxTotalResults > 0 {
			params["max_total_results"] = ws.MaxTotalResults
		}
		if len(ws.AllowedDomains) > 0 {
			params["allowed_domains"] = CleanDomains(ws.AllowedDomains, 0)
		}
		if len(ws.ExcludedDomains) > 0 {
			params["excluded_domains"] = CleanDomains(ws.ExcludedDomains, 0)
		}
		if ws.SearchContextSize != "" {
			params["search_context_size"] = ws.SearchContextSize
		}
	}
	return map[string]any{
		"type":       "openrouter:web_search",
		"parameters": params,
	}
}
