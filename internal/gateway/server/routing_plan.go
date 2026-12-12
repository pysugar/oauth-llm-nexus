package server

import (
	"net/http"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

var routingStages = [...]string{"model_policy", "lookup", "provider", "operation", "text_chat", "provider_policy", "web_search", "health", "strategy", "capability", "web_tier", "affinity"}

// Never marshal Candidate directly: it holds the complete runtime provider.
func (s *Server) dryPlan(r *http.Request, req routing.Request) map[string]any {
	req.DryRun, req.Wait = true, 0
	plan, ge := s.planner().Plan(r.Context(), req)
	candidates := make([]routing.Target, 0, len(plan.Candidates))
	for _, c := range plan.Candidates {
		candidates = append(candidates, routing.Target{Provider: c.Provider.ID, Upstream: c.UpstreamModel, Source: c.Source, Effort: c.ReasoningEffort})
	}
	trace := make([]map[string]any, 0, len(plan.Trace))
	for _, d := range plan.Trace {
		trace = append(trace, map[string]any{"stage": d.Stage, "stage_name": routingStages[d.Stage], "target": d.Target, "outcome": d.Outcome, "reason": d.Reason, "detail": d.Detail})
	}
	out := map[string]any{"plan": map[string]any{"candidates": candidates, "strategy": plan.Strategy, "forced": plan.Forced}, "trace": trace}
	if ge != nil {
		out["error"] = map[string]any{"status": ge.HTTPStatus, "code": ge.Code, "message": ge.Message}
	}
	return out
}
