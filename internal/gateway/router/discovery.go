package router

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func (s Scope) await(ctx context.Context, c *provider.Catalog, providers []*provider.Provider, reason string, deadline time.Time) {
	if s.Wait <= 0 || len(providers) == 0 {
		return
	}
	event := c.Await(ctx, providers, reason, time.Until(deadline))
	if event.Reason != "" && s.OnWait != nil {
		s.OnWait(event)
	}
}

func (r *Router) waitForProvider(ctx context.Context, p *provider.Provider, scope Scope, deadline time.Time) {
	if p == nil || !p.Available() || !scope.allows(p) || scope.Wait <= 0 {
		return
	}
	cat := r.Registry.Catalog()
	if cat.State(p) == provider.CatalogCold {
		scope.await(ctx, cat, []*provider.Provider{p}, "cold", deadline)
	} else {
		cat.RefreshStale(p)
	}
}

func (s Scope) coldProviders(cat *provider.Catalog, providers []*provider.Provider) []*provider.Provider {
	var cold []*provider.Provider
	for _, p := range providers {
		if s.allows(p) && cat.State(p) == provider.CatalogCold {
			cold = append(cold, p)
		}
	}
	return cold
}

func (r *Router) resolveProviderPrefix(ctx context.Context, rawModel, pfx, rest string, lookup modelLookup, scope Scope, deadline time.Time) (bool, *ir.GatewayError) {
	if prefix, decided := r.providerPrefixEvidence(ctx, rawModel, pfx, rest, lookup); decided {
		return prefix, nil
	}

	cat := r.Registry.Catalog()
	if p, ok := r.Registry.Get(pfx); ok && scope.Wait > 0 && scope.allows(p) {
		cat.RefreshStale(p)
	}
	cold := scope.coldProviders(cat, r.Registry.Available())
	scope.await(ctx, cat, cold, "cold", deadline)
	if len(cold) > 0 && errors.Is(ctx.Err(), context.Canceled) {
		scope.path("catalog")
		return false, ir.NewError(499, "request_canceled", "client canceled request")
	}

	// Check evidence after sampling catalog states so a newly published snapshot can disambiguate the model.
	stillCold := len(scope.coldProviders(cat, r.Registry.Available())) > 0
	prefix, decided := r.providerPrefixEvidence(ctx, rawModel, pfx, rest, lookup)
	if !decided && stillCold {
		scope.path("catalog")
		return false, CatalogUnavailable()
	}
	return prefix, nil
}

func (r *Router) discover(ctx context.Context, providers []*provider.Provider, scope Scope, deadline time.Time, find func(bool) (*Plan, *ir.GatewayError)) (*Plan, *ir.GatewayError) {
	cat := r.Registry.Catalog()
	var eligible, cold, stale []*provider.Provider
	for _, p := range providers {
		if !scope.allows(p) {
			continue
		}
		eligible = append(eligible, p)
		switch cat.State(p) {
		case provider.CatalogCold:
			cold = append(cold, p)
		case provider.CatalogStale:
			stale = append(stale, p)
		}
	}
	if len(stale) > 0 && scope.Wait > 0 {
		defer func() {
			for _, p := range stale {
				cat.RefreshStale(p)
			}
		}()
	}
	if plan, ge := find(true); plan != nil || ge != nil {
		return plan, ge
	}
	scope.await(ctx, cat, cold, "cold", deadline)
	if len(cold) > 0 {
		if plan, ge := find(true); plan != nil || ge != nil {
			return plan, ge
		}
	}
	if plan, ge := find(false); plan != nil || ge != nil {
		return plan, ge
	}
	var miss []*provider.Provider
	for _, p := range eligible {
		if !slices.Contains(cold, p) {
			miss = append(miss, p)
		}
	}
	scope.await(ctx, cat, miss, "miss", deadline)
	if len(miss) > 0 && scope.Wait > 0 {
		if plan, ge := find(true); plan != nil || ge != nil {
			return plan, ge
		}
		if plan, ge := find(false); plan != nil || ge != nil {
			return plan, ge
		}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, ir.NewError(499, "request_canceled", "client canceled request")
	}
	for _, p := range eligible {
		if cat.State(p) == provider.CatalogCold {
			return nil, CatalogUnavailable()
		}
	}
	return nil, nil
}

func CatalogUnavailable() *ir.GatewayError {
	return ir.NewError(503, "model_catalog_unavailable", "provider model discovery is still in progress")
}

func unavailableCatalogs(cat *provider.Catalog, providers []*provider.Provider, scope Scope) string {
	var eligible []*provider.Provider
	for _, p := range providers {
		if scope.allows(p) {
			eligible = append(eligible, p)
		}
	}
	if ids := cat.UnavailableProviders(eligible); ids != "" {
		return " (catalogs unavailable: " + ids + ")"
	}
	return ""
}
