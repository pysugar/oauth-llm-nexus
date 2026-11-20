package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// ProvidersHandler keeps the compact /api/providers response backed by the live registry.
func ProvidersHandler(reg *provider.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		providers := make([]map[string]any, 0)
		for _, p := range reg.List() {
			caps := make([]string, 0, 4)
			if p.Endpoints.OpenAIChat != "" {
				caps = append(caps, "openai.chat")
			}
			if p.Endpoints.OpenAIResponses != "" {
				caps = append(caps, "openai.responses")
			}
			if p.Endpoints.Anthropic != "" {
				caps = append(caps, "anthropic.messages")
			}
			if p.Endpoints.Gemini != "" {
				caps = append(caps, "genai")
			}
			providers = append(providers, map[string]any{
				"id": p.ID, "type": "gateway", "display_name": p.DisplayName,
				"enabled": p.IsEnabled(), "runtime_enabled": p.Available(),
				"base_url": p.BaseURL(), "model_scope": "all_models", "capabilities": caps, "no_key": p.NoKey,
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"providers": providers})
	}
}

func AllowedProvidersHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clientModel := strings.TrimSpace(r.URL.Query().Get("client_model"))
		providers := db.AllowedProvidersByClientModel(clientModel)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"client_model": clientModel,
			"providers":    providers,
		})
	}
}
