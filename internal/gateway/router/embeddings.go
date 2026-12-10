package router

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// ResolveEmbedding builds an execution Plan for an embeddings request.
//
// Header/prefix overrides and DB ModelRoute aliases resolve exactly like chat models; when those
// yield no gateway candidate, the per-provider embedding catalogs are scanned (exact matches first,
// then canonical matches). Legacy OAuth backends never serve embeddings. Candidates without an
// embeddings-capable endpoint are dropped so failover only crosses compatible backends.
func (r *Router) ResolveEmbedding(ctx context.Context, clientModel, headerProvider string) (*Plan, *ir.GatewayError) {
	return r.ResolveEmbeddingScoped(ctx, clientModel, headerProvider, Scope{Wait: provider.DefaultCatalogWait})
}

// ResolveRerank is ResolveEmbedding for `/v1/rerank` models.
func (r *Router) ResolveRerank(ctx context.Context, clientModel, headerProvider string) (*Plan, *ir.GatewayError) {
	return r.ResolveRerankScoped(ctx, clientModel, headerProvider, Scope{Wait: provider.DefaultCatalogWait})
}

func (r *Router) ResolveEmbeddingScoped(ctx context.Context, model, override string, scope Scope) (*Plan, *ir.GatewayError) {
	return r.resolveAux(ctx, model, override, embeddingKind, scope)
}

func (r *Router) ResolveRerankScoped(ctx context.Context, model, override string, scope Scope) (*Plan, *ir.GatewayError) {
	return r.resolveAux(ctx, model, override, rerankKind, scope)
}

// auxKind describes a non-chat API (embeddings, rerank) for resolveAux.
type auxKind struct {
	name     string
	supports func(*provider.Provider) bool
	match    func(*provider.Catalog, context.Context, *provider.Provider, string) (string, bool, bool)
}

var embeddingKind = auxKind{
	name:     "embedding",
	supports: (*provider.Provider).SupportsEmbeddings,
	match:    (*provider.Catalog).MatchEmbeddingModel,
}

var rerankKind = auxKind{
	name:     "rerank",
	supports: (*provider.Provider).SupportsRerank,
	match:    (*provider.Catalog).MatchRerankModel,
}

func (r *Router) resolveAux(ctx context.Context, clientModel, headerProvider string, kind auxKind, scope Scope) (*Plan, *ir.GatewayError) {
	rawModel := strings.TrimSpace(clientModel)
	if rawModel == "" {
		return nil, ir.NewError(400, "missing_model", "model is required")
	}

	deadline := time.Now().Add(scope.Wait)
	chatScope := scope
	if pfx, _, prefixed := r.splitProviderPrefix(rawModel); prefixed {
		p, _ := r.Registry.Get(pfx)
		if _, exact, _ := kind.match(r.Registry.Catalog(), ctx, p, rawModel); exact && strings.TrimSpace(headerProvider) == "" {
			chatScope.Wait = 0
		}
	} else if strings.TrimSpace(headerProvider) == "" {
		// An exact auxiliary match must not wait for unrelated chat catalogs.
		chatScope.Wait = 0
	}
	plan, ge := r.ResolveScoped(ctx, rawModel, headerProvider, chatScope)
	if ge != nil && ge.Code != "model_not_found" && ge.Code != "model_catalog_unavailable" {
		return nil, ge
	}
	if plan != nil {
		if len(plan.Candidates) > 0 {
			kept := plan.Candidates[:0:0]
			for _, c := range plan.Candidates {
				if c.Source == "prefix" && r.Registry != nil && r.Registry.Catalog() != nil {
					// Chat catalogs exclude embedding models, so vendor-namespaced IDs such as
					// `nvidia/nv-embedqa-e5-v5` look like provider prefixes; keep the full ID
					// when the provider's embedding catalog advertises it verbatim.
					if id, isExact, ok := kind.match(r.Registry.Catalog(), ctx, c.Provider, rawModel); ok && isExact {
						c.UpstreamModel = c.Provider.MapModel(id)
					}
				}
				if kind.supports(c.Provider) {
					kept = append(kept, c)
				} else {
					plan.SkippedReasons = append(plan.SkippedReasons, c.Provider.ID+": no "+kind.name+" endpoint")
				}
			}
			if len(kept) > 0 {
				plan.Candidates = kept
				return plan, nil
			}
			if plan.Forced {
				return nil, ir.NewError(400, kind.name+"_unsupported",
					fmt.Sprintf("provider %q has no %s-capable endpoint", plan.Candidates[0].Provider.ID, kind.name))
			}
		}
	}

	out := &Plan{ClientModel: rawModel, Strategy: "failover"}
	if plan != nil {
		out.Strategy = plan.Strategy
		out.SkippedReasons = plan.SkippedReasons
	}
	if r.Registry == nil || r.Registry.Catalog() == nil {
		return nil, auxNotFound(kind, rawModel)
	}

	scope.path("aux")
	cat := r.Registry.Catalog()
	var providers []*provider.Provider
	for _, p := range r.Registry.Available() {
		if kind.supports(p) {
			providers = append(providers, p)
		}
	}
	found, ge := r.discover(ctx, providers, scope, deadline, func(exactTier bool) (*Plan, *ir.GatewayError) {
		var exact, canonical, cooling []Candidate
		reasons := slices.Clone(out.SkippedReasons)
		for _, p := range providers {
			id, isExact, ok := kind.match(cat, ctx, p, rawModel)
			if !ok {
				continue
			}
			cand := Candidate{Provider: p, UpstreamModel: p.MapModel(id), Source: "catalog"}
			if cool, rem, reason := r.Cooldown.IsCoolingDown(p.ID); cool {
				reasons = append(reasons, fmt.Sprintf("%s: cooling down (%ds, %s)", p.ID, int(rem.Seconds()), reason))
				if !exactTier || isExact {
					cooling = append(cooling, cand)
				}
				continue
			}
			if isExact {
				exact = append(exact, cand)
			} else {
				canonical = append(canonical, cand)
			}
		}
		if len(exact) > 0 || !exactTier && len(canonical) > 0 {
			out.Candidates = append(exact, canonical...)
			out.SkippedReasons = reasons
			return out, nil
		}
		if !exactTier && len(cooling) > 0 {
			return nil, ir.NewError(503, "all_backends_cooling_down",
				fmt.Sprintf("all %s backends for %q are cooling down (%s)", kind.name, rawModel, strings.Join(reasons, "; ")))
		}
		return nil, nil
	})
	if found != nil || ge != nil {
		return found, ge
	}
	ge = auxNotFound(kind, rawModel)
	ge.Message += unavailableCatalogs(cat, providers, scope)
	return nil, ge
}

func auxNotFound(kind auxKind, model string) *ir.GatewayError {
	return ir.NewError(404, "model_not_found",
		fmt.Sprintf("%s model %q was not found in configured routes or provider %s catalogs "+
			"(add a model route or use the <provider>/<model> prefix)", kind.name, model, kind.name))
}
