package db

import (
	"slices"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestRegistrationControlsRouteTargets(t *testing.T) {
	SetProviderRegistry(provider.NewRegistryWithProviders(nil, &provider.Provider{ID: "gemini"}, &provider.Provider{ID: "private"}))
	t.Cleanup(func() { SetProviderRegistry(nil) })
	for _, model := range []string{"claude-test", "gpt-test", "google/gemma", "custom"} {
		if got := AllowedProvidersByClientModel(model); !slices.Equal(got, []string{"gemini", "private"}) {
			t.Fatalf("unexpected providers for %s: %v", model, got)
		}
		for _, id := range []string{"", "google", "codex", "vertex", "openai"} {
			if err := ValidateRouteProvider(model, id); err == nil {
				t.Errorf("accepted unregistered provider %q", id)
			}
		}
	}
	for _, proto := range []RouteProtocol{ProtocolOpenAI, ProtocolResponses, ProtocolAnthropic, ProtocolGenAI} {
		if err := ValidateProviderForProtocol("PRIVATE", string(proto)); err != nil {
			t.Error(err)
		}
	}
	SetProviderRegistry(nil)
	if ValidateRouteProvider("model", "gemini") == nil || NormalizeProvider("") != "" {
		t.Fatal("empty registry supplied a default provider")
	}
}
