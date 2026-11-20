package db

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

type RouteProtocol string

const (
	ProtocolOpenAI    RouteProtocol = "openai"
	ProtocolResponses RouteProtocol = "responses"
	ProtocolGenAI     RouteProtocol = "genai"
	ProtocolAnthropic RouteProtocol = "anthropic"
)

var routeProviders atomic.Pointer[provider.Registry]

// SetProviderRegistry shares the live registry with route storage and validation.
func SetProviderRegistry(reg *provider.Registry) {
	routeProviders.Store(reg)
}

func currentGatewayProviders() []string {
	reg := routeProviders.Load()
	if reg == nil {
		return []string{}
	}
	providers := reg.List()
	ids := make([]string, 0, len(providers))
	for _, p := range providers {
		ids = append(ids, p.ID)
	}
	return ids
}

// AllowedProvidersByClientModel lists registered route targets in configuration order.
func AllowedProvidersByClientModel(_ string) []string {
	return currentGatewayProviders()
}

func AllowedProvidersByProtocol(protocol string) []string {
	switch RouteProtocol(strings.ToLower(strings.TrimSpace(protocol))) {
	case ProtocolOpenAI, ProtocolResponses, ProtocolGenAI, ProtocolAnthropic:
		return currentGatewayProviders()
	default:
		return nil
	}
}

func ValidateRouteProvider(clientModel, targetProvider string) error {
	provider := NormalizeProvider(targetProvider)
	allowed := AllowedProvidersByClientModel(clientModel)
	if slices.Contains(allowed, provider) {
		return nil
	}
	return fmt.Errorf(
		"provider %q is not allowed for client model %q (allowed: %s)",
		provider,
		clientModel,
		strings.Join(allowed, ", "),
	)
}

func ValidateProviderForProtocol(provider, protocol string) error {
	allowed := AllowedProvidersByProtocol(protocol)
	if allowed == nil {
		return fmt.Errorf("unsupported protocol %q", protocol)
	}
	p := NormalizeProvider(provider)
	if slices.Contains(allowed, p) {
		return nil
	}
	return fmt.Errorf(
		"provider %q is not allowed for protocol %q (allowed: %s)",
		p,
		strings.ToLower(strings.TrimSpace(protocol)),
		strings.Join(allowed, ", "),
	)
}

// NormalizeProvider lower-cases and trims provider value.
func NormalizeProvider(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider))
}
