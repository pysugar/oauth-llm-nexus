package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/pysugar/oauth-llm-nexus/internal/upstream/codex"
)

type codexProvider interface {
	GetQuota() *codex.QuotaInfo
}

// CodexProvider is a global Codex provider instance
// Initialized at startup, may be nil if auth.json is not available
var CodexProvider codexProvider

// InitCodexProvider initializes the global Codex provider
func InitCodexProvider(authPath string) error {
	provider := codex.NewProvider(authPath)
	if err := provider.Init(); err != nil {
		return err
	}
	CodexProvider = provider
	return nil
}

// CodexQuotaHandler handles /v1/codex/quota endpoint
func CodexQuotaHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if CodexProvider == nil {
			writeOpenAIError(w, "Codex provider not initialized", http.StatusServiceUnavailable)
			return
		}

		quota := CodexProvider.GetQuota()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"email":      quota.Email,
			"plan_type":  quota.PlanType,
			"account_id": quota.AccountID,
			"has_access": quota.HasAccess,
			"models":     codex.SupportedCodexModels(),
		})
	}
}
