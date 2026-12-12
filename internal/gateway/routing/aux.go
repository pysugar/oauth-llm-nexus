package routing

import (
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func supports(p *provider.Provider, k provider.ModelKind) bool {
	switch k {
	case provider.Embedding:
		return p.SupportsEmbeddings()
	case provider.Rerank:
		return p.SupportsRerank()
	}
	return true
}

// Both auxiliary handlers try Full chat resolution before native discovery.
// Their native fallback keeps canonical alternatives alongside exact matches.
func (q *query) aux() *ir.GatewayError {
	q.Mode = Full
	wait := q.Wait
	if strings.TrimSpace(q.ProviderOverride) == "" {
		id, _ := q.split()
		_, exact, _ := q.table.byID[id].Match(q.Name, q.Kind)
		if id == "" || exact {
			q.Wait = 0
		}
	}
	ge := q.resolve()
	q.Wait = wait
	if ge != nil {
		if e := q.table.names[q.Name]; e != nil && e.configuredTargets() && (e.Mode == Manual || len(e.excluded) > 0) {
			return ge
		}
		if ge.Code != "model_not_found" && ge.Code != "model_catalog_unavailable" {
			return ge
		}
		q.out.Strategy = models.StrategyFailover
	} else {
		if q.out.keep(3, func(c Candidate) string {
			if !supports(c.Provider, q.Kind) {
				return "kind_unsupported"
			}
			return ""
		}) {
			for i, c := range q.out.Candidates {
				if c.Source == "prefix" {
					if id, exact, _ := q.table.byID[c.Provider.ID].Match(q.Name, q.Kind); exact {
						q.out.Candidates[i].UpstreamModel = c.Provider.MapModel(id)
						q.out.Trace[0].Target.Upstream = q.out.Candidates[i].UpstreamModel
					}
				}
			}
			return nil
		}
		if q.out.Forced {
			return ir.NewError(400, string(q.Kind)+"_unsupported", "provider lacks the required endpoint")
		}
	}
	return q.discover(q.Kind, q.auxTier)
}

func (q *query) auxTier(exactTier bool) *ir.GatewayError {
	var exact, canonical []Candidate
	cooling, blocked := false, false
	start := len(q.out.Trace)
	for _, v := range q.table.providers {
		p := v.P
		if !p.Available() || !supports(p, q.Kind) {
			continue
		}
		id, isExact, ok := v.Match(q.Name, q.Kind)
		if e := q.table.names[q.Name]; e != nil && (e.Explicit || len(e.Excludes) > 0) && (!isExact || e.Excludes[p.ID] || e.Mode == Manual) {
			continue
		}
		if !ok {
			continue
		}
		c := Candidate{Provider: p, UpstreamModel: p.MapModel(id), Source: "catalog"}
		d := Decision{Target: Target{Provider: p.ID, Upstream: c.UpstreamModel, Source: "catalog"}, Stage: 7, Outcome: "selected", Reason: "healthy"}
		if !q.allowed(p.ID) {
			d.Stage, d.Outcome, d.Reason = 5, "skipped", "caller_denied"
			q.out.Trace = append(q.out.Trace, d)
			blocked = true
			continue
		}
		cool := false
		if q.Cooldown != nil {
			cool, _, _ = q.Cooldown.IsCoolingDown(p.ID)
		}
		if cool {
			cooling = true
			d.Outcome, d.Reason = "skipped", "cooling"
		} else if isExact {
			exact = append(exact, c)
		} else {
			canonical = append(canonical, c)
		}
		q.out.Trace = append(q.out.Trace, d)
	}
	if len(exact) > 0 || !exactTier && len(canonical) > 0 {
		q.out.Candidates = append(exact, canonical...)
	} else if !exactTier && cooling {
		return coolingError()
	} else if !exactTier && blocked {
		return denied()
	} else {
		q.out.Trace = q.out.Trace[:start]
	}
	return nil
}
