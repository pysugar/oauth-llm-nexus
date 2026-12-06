// Package websearch implements Open-Closed search ingress normalization, routing policy,
// and backend-specific request adaptation across native LLM APIs and relay gateways.
package websearch

import (
	"strings"
	"sync"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// Tier classifies how an upstream backend satisfies web search requests.
type Tier int

const (
	// TierNative represents first-party model APIs with built-in search (OpenAI, Anthropic, Gemini, xAI, Perplexity).
	TierNative Tier = 1
	// TierRelay represents aggregation relays that forward or translate search (OpenRouter, Cloudflare AI Gateway, LiteLLM, New API).
	TierRelay Tier = 2
	// TierAugmented is reserved for augmenting non-search backends via external search APIs.
	TierAugmented Tier = 3
)

// RouteContext supplies the target backend metadata needed to decide how to dispatch a search request.
type RouteContext struct {
	ClientProto ir.Protocol
	TargetProto ir.Protocol
	Passthrough bool
	Model       string
	FirstParty  bool
	FreeOnly    bool
	HasTools    bool
	HasEndpoint func(ir.Protocol) bool
}

// RouteDecision describes whether an adapter handles the request and whether protocol promotion
// or IR translation is required.
type RouteDecision struct {
	Supported   bool
	TargetProto ir.Protocol
	Passthrough bool
	Stateless   bool
	Mode        string // "passthrough", "promoted", or "translated"
}

// Adapter encapsulates a backend's web search routing policy and wire-format request injection.
type Adapter interface {
	Name() string
	Tier() Tier
	Plan(ctx RouteContext, ws *ir.WebSearchConfig) RouteDecision
	ApplyRequest(proto ir.Protocol, model string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError)
}

var (
	regMu    sync.RWMutex
	registry = make(map[string]Adapter)
)

// Register registers a web search adapter by its normalized mode name.
func Register(a Adapter) {
	if a == nil {
		return
	}
	name := strings.ToLower(strings.TrimSpace(a.Name()))
	if name == "" {
		return
	}
	regMu.Lock()
	registry[name] = a
	regMu.Unlock()
}

// For returns the registered Adapter for mode, if present.
func For(mode string) (Adapter, bool) {
	key := strings.ToLower(strings.TrimSpace(mode))
	if key == "" {
		return nil, false
	}
	regMu.RLock()
	a, ok := registry[key]
	regMu.RUnlock()
	return a, ok
}

// TierOf returns the Tier of mode, or 99 if unregistered.
func TierOf(mode string) Tier {
	if a, ok := For(mode); ok {
		return a.Tier()
	}
	return Tier(99)
}

// Apply injects the backend-specific search configuration into an already marshaled request payload.
func Apply(mode string, proto ir.Protocol, model string, body []byte, ws *ir.WebSearchConfig) ([]byte, *ir.GatewayError) {
	if ws == nil || strings.TrimSpace(mode) == "" {
		return body, nil
	}
	a, ok := For(mode)
	if !ok {
		return body, nil
	}
	return a.ApplyRequest(proto, model, body, ws)
}
