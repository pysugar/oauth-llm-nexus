package routing

import "github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"

// Compare only observable plan decisions, never transient cooldown durations
// or error messages (which may include caller-specific information).
func Equivalent(a *Plan, ae *ir.GatewayError, b *Plan, be *ir.GatewayError) bool {
	if ae != nil || be != nil {
		return ae != nil && be != nil && ae.Code == be.Code && ae.HTTPStatus == be.HTTPStatus
	}
	if a == nil || b == nil {
		return a == b
	}
	if a.Forced != b.Forced || a.Strategy != b.Strategy || len(a.Candidates) != len(b.Candidates) {
		return false
	}
	for i, x := range a.Candidates {
		y := b.Candidates[i]
		if x.Provider.ID != y.Provider.ID || x.UpstreamModel != y.UpstreamModel || x.Source != y.Source || x.ReasoningEffort != y.ReasoningEffort {
			return false
		}
	}
	return true
}
