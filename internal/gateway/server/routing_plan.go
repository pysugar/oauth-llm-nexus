package server

import (
	"net/http"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

var routingStages = [...]string{"model_policy", "lookup", "provider", "operation", "text_chat", "provider_policy", "web_search", "health", "strategy", "capability", "web_tier", "affinity"}

// Never marshal Candidate directly: it holds the complete runtime provider.
type previewCandidate struct {
	routing.Target
	UpstreamProtocol    ir.Protocol   `json:"upstream_protocol,omitempty"`
	AdvertisedProtocols []ir.Protocol `json:"advertised_protocols,omitempty"`
	Route               string        `json:"route,omitempty"`
	ProtocolReason      string        `json:"protocol_reason,omitempty"`
	Chat                string        `json:"chat,omitempty"`
	State               string        `json:"state,omitempty"`
	Context             int           `json:"context,omitempty"`
}

func (s *Server) dryPlan(r *http.Request, req routing.Request) map[string]any {
	req.DryRun, req.Wait = true, 0
	plan, ge := s.planner().Plan(r.Context(), req)
	candidates := make([]previewCandidate, 0, len(plan.Candidates))
	today := time.Now().UTC().Format(time.DateOnly)
	for _, c := range plan.Candidates {
		row := previewCandidate{Target: routing.Target{Provider: c.Provider.ID, Upstream: c.UpstreamModel, Source: c.Source, Effort: c.ReasoningEffort}}
		if req.Kind == provider.Chat && req.Input != nil {
			input := req.Input
			if plan.SearchDropped {
				input = input.ForAttempt()
				input.WebSearch = nil
			}
			d, err := s.chooseProtocol(c, req.Protocol, input, req.FirstParty)
			if err != nil {
				row.ProtocolReason = err.Code
			} else {
				row.UpstreamProtocol, row.Route, row.ProtocolReason = d.target, attemptRoute(d.passthrough, d.target), d.reason
			}
			row.State = s.modelHealth.state(c.Provider.ID, c.UpstreamModel)
			if meta, ok := s.lookupMeta(c.Provider.ID, c.UpstreamModel); ok {
				row.Context = meta.Context
			}
			info := s.Registry.Catalog().ModelDetails(c.Provider, c.UpstreamModel)
			row.Chat = chatSupport(c.Provider, info, today)
			row.AdvertisedProtocols = info.AdvertisedProtocols
		}
		candidates = append(candidates, row)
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
