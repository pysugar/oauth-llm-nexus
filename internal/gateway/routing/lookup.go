package routing

import (
	"context"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func (q *query) await(ps []*provider.Provider, reason string) {
	if len(ps) == 0 {
		return
	}
	cat := q.Compiler.reg.Catalog()
	if q.Wait <= 0 {
		return
	}
	event := cat.Await(q.ctx, ps, reason, time.Until(q.deadline))
	if event.Reason != "" && q.OnWait != nil {
		q.OnWait(event)
	}
	q.table = q.Compiler.Latest()
}

func (q *query) eligible(kind provider.ModelKind) (cold, warm []*provider.Provider) {
	for _, v := range q.table.providers {
		p := v.P
		if !q.allowed(p.ID) || !p.Available() || !supports(p, kind) {
			continue
		}
		if v.State == provider.CatalogCold {
			cold = append(cold, p)
		} else {
			warm = append(warm, p)
		}
	}
	return
}

func CatalogUnavailable() *ir.GatewayError {
	return ir.NewError(503, "model_catalog_unavailable", "provider model discovery is still in progress")
}

func canceled() *ir.GatewayError {
	return ir.NewError(499, "request_canceled", "client canceled request")
}

func (q *query) discover(kind provider.ModelKind, find func(bool) *ir.GatewayError) *ir.GatewayError {
	q.out.Path = "catalog"
	if kind != provider.Chat {
		q.out.Path = "aux"
	}
	if q.Wait > 0 {
		cat := q.Compiler.reg.Catalog()
		for _, v := range q.table.providers {
			if q.allowed(v.P.ID) && supports(v.P, kind) && cat.State(v.P) == provider.CatalogStale {
				cat.RefreshStale(v.P)
			}
		}
	}
	if ge := find(true); ge != nil || len(q.out.Candidates) > 0 {
		return ge
	}
	cold, warm := q.eligible(kind)
	if len(cold) > 0 {
		q.await(cold, "cold")
		if q.Wait > 0 {
			if ge := find(true); ge != nil || len(q.out.Candidates) > 0 {
				return ge
			}
		}
	}
	if ge := find(false); ge != nil || len(q.out.Candidates) > 0 {
		return ge
	}
	q.await(warm, "miss")
	if len(warm) > 0 && q.Wait > 0 {
		for _, exact := range []bool{true, false} {
			if ge := find(exact); ge != nil || len(q.out.Candidates) > 0 {
				return ge
			}
		}
	}
	if q.ctx.Err() == context.Canceled {
		return canceled()
	}
	if remaining, _ := q.eligible(kind); len(remaining) > 0 {
		return CatalogUnavailable()
	}
	return ir.NewError(404, "model_not_found", "model not found in routes or catalogs")
}

func (q *query) split() (string, string) {
	id, rest, ok := strings.Cut(q.Name, "/")
	id, rest = strings.ToLower(strings.TrimSpace(id)), strings.TrimSpace(rest)
	if !ok || rest == "" || q.table.byID[id].P == nil {
		return "", ""
	}
	return id, rest
}

func (q *query) binding(name, id string) models.ModelRoute {
	for _, r := range q.table.routes[q.table.Doc(name)].Members {
		if r.TargetProvider == id {
			return r
		}
	}
	return models.ModelRoute{}
}

func (q *query) match(v provider.RoutingView, name string) (string, bool, bool) {
	if q.Mode == Inventory {
		return v.MatchInventory(name)
	}
	return v.Match(name, provider.Chat)
}
func (q *query) exact(v provider.RoutingView, name string) bool {
	if v.P == nil || !v.P.Available() {
		return false
	}
	_, ok, _ := q.match(v, name)
	return ok
}

// shared returns the backend's own name for a model several backends serve, "" when it is not one.
func (q *query) shared(name, id string) string {
	if e := q.table.entry(name); e != nil {
		return e.picks[id]
	}
	return ""
}

func (q *query) prefixEvidence(id, rest string) (bool, bool) {
	if e := q.table.entry(q.Name); e != nil && (e.configuredTargets() || e.Origin == StaleFallback) {
		return false, true
	}
	if q.binding(rest, id).TargetModel != "" {
		return true, true
	}
	v := q.table.byID[id]
	if q.exact(v, q.Name) {
		return false, true
	}
	if q.exact(v, rest) {
		return true, true
	}
	if q.shared(rest, id) != "" {
		return true, true
	}
	if q.tierAvailable() {
		return false, true
	}
	return true, false
}

// Explicit discovery and exclusions define an exact name, even with zero
// targets. An implicit policy alone retains the legacy lookup tiers.
func (e *Entry) configuredTargets() bool {
	return e.Mode == Manual || e.Explicit || len(e.Excludes) > 0 || (e.Strategy == models.StrategyPinned && len(e.Targets) > 0)
}

func (q *query) resolve() *ir.GatewayError {
	id, rest := q.split()
	if header := strings.ToLower(strings.TrimSpace(q.ProviderOverride)); header != "" {
		if header == id && q.binding(q.Name, id).TargetModel == "" {
			v := q.table.byID[id]
			if v.P.Available() && !q.exact(v, q.Name) && !q.exact(v, rest) && v.State == provider.CatalogCold && q.allowed(id) {
				q.await([]*provider.Provider{v.P}, "cold")
			}
		}
		return q.explicit(header, q.Name, "header")
	}
	if id != "" && q.Mode != Published {
		prefix, decided := q.prefixEvidence(id, rest)
		if !decided {
			q.out.Path = "catalog"
			cold, _ := q.eligible(provider.Chat)
			q.await(cold, "cold")
			if len(cold) > 0 && q.ctx.Err() == context.Canceled {
				return canceled()
			}
			prefix, decided = q.prefixEvidence(id, rest)
			if remain, _ := q.eligible(provider.Chat); !decided && len(remain) > 0 {
				return CatalogUnavailable()
			}
		}
		if prefix {
			return q.explicit(id, rest, "prefix")
		}
	}
	e := q.table.entry(q.Name)
	if e != nil {
		q.out.Strategy = e.Strategy
		if e.configuredTargets() {
			q.out.Path = "db"
			for _, target := range e.excluded {
				q.out.Trace = append(q.out.Trace, Decision{Target: target, Stage: 1, Outcome: "skipped", Reason: "excluded"})
			}
			if len(e.Targets) == 0 {
				return ir.NewError(404, "model_not_found", "name has no eligible targets")
			}
			ts := e.Eligible()
			pinned := e.Strategy == models.StrategyPinned
			if ge := q.targets(ts, pinned); ge != nil || len(q.out.Candidates) > 0 {
				return ge
			}
			return noBackend()
		}
		if e.Origin == StaleFallback {
			for _, r := range q.table.routes[q.table.Doc(q.Name)].Members {
				q.out.Trace = append(q.out.Trace, Decision{Target: Target{Provider: r.TargetProvider, Upstream: r.TargetModel, RouteID: r.ID, Source: "db"}, Stage: 2, Outcome: "skipped", Reason: "not_registered"})
			}
		}
	}
	ge := q.discover(provider.Chat, q.chatTier)
	if ge != nil && ge.HTTPStatus == 404 && e != nil && e.Origin == StaleFallback {
		return noBackend()
	}
	return ge
}

func noBackend() *ir.GatewayError {
	return ir.NewError(503, "no_available_backend", "no configured backend available")
}

func (q *query) explicit(id, bare, source string) *ir.GatewayError {
	q.out.Path = "explicit"
	v := q.table.byID[id]
	if v.P == nil {
		return ir.NewError(404, "unknown_provider", "unknown provider")
	}
	r := q.binding(q.Name, id)
	if r.TargetModel == "" && bare != q.Name {
		r = q.binding(bare, id)
	}
	upstream := r.TargetModel
	if upstream == "" {
		if prefix, rest := q.split(); bare == q.Name && prefix == id && !q.exact(v, q.Name) && q.exact(v, rest) {
			bare = rest
		}
		if own := q.shared(bare, id); own != "" && !q.exact(v, bare) {
			bare = own
		}
		upstream = v.P.MapModel(bare)
	}
	q.out.Strategy = models.StrategyPinned
	if ge := q.targets([]Target{{Provider: id, Upstream: upstream, Source: source, Effort: r.ReasoningEffort}}, true); ge != nil {
		return ge
	}
	if len(q.out.Candidates) == 0 {
		return ir.NewError(503, "provider_unavailable", "provider unavailable")
	}
	return nil
}

// An exact match on a disabled backend must not suppress canonical fallback.
func (q *query) tierAvailable() bool {
	e := q.table.entry(q.Name)
	if q.Mode == Inventory && (e == nil || !e.Shared()) {
		for _, v := range q.table.providers {
			if q.exact(v, q.Name) {
				return true
			}
		}
		return false
	}
	if e == nil || e.Mode == Manual {
		return false
	}
	for _, t := range e.Targets {
		if q.table.byID[t.Provider].P.Available() {
			return true
		}
	}
	return false
}

func (q *query) chatTier(isExact bool) *ir.GatewayError {
	e := q.table.entry(q.Name)
	if e != nil && e.Kind == provider.Embedding {
		if q.Kind == provider.Chat && q.Mode != Inventory {
			return nil
		}
		// Vectors of two backends may not match, so nothing but a saved choice changes the backend.
		for _, m := range e.Targets {
			if p := q.table.byID[m.Provider].P; p.Available() && p.SupportsEmbeddings() {
				return q.targets([]Target{m}, false)
			}
		}
		return nil
	}
	if isExact && q.Mode == Inventory && (e == nil || !e.Shared()) {
		var ts []Target
		for _, v := range q.table.providers {
			if q.exact(v, q.Name) {
				ts = append(ts, Target{Provider: v.P.ID, Upstream: v.P.MapModel(q.Name), Source: "catalog"})
			}
		}
		return q.targets(ts, false)
	}
	if isExact {
		if q.tierAvailable() {
			return q.targets(e.Targets, false)
		}
		return nil
	}
	if q.Mode == Published {
		return nil
	}
	var ts []Target
	for _, v := range q.table.providers {
		if id, _, ok := q.match(v, q.Name); ok && v.P.Available() {
			ts = append(ts, Target{Provider: v.P.ID, Upstream: v.P.MapModel(id), Source: "catalog"})
		}
	}
	return q.targets(ts, false)
}
