package router

import (
	"context"
	"fmt"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// Candidate represents a resolved upstream backend attempt target for a request.
type Candidate struct {
	Provider        *provider.Provider
	UpstreamModel   string
	ReasoningEffort string
	Source          string // "header", "prefix", "db", "catalog"
	Priority        int
	Cooling         bool // provider is in cooldown: tried only after every healthy candidate
}

// Plan holds ordered gateway candidates for a model.
type Plan struct {
	ClientModel    string
	Strategy       string
	Forced         bool
	Candidates     []Candidate
	SkippedReasons []string
}

// Router resolves incoming model identifiers into ordered upstream Candidates and failover Plans.
type Router struct {
	Registry *provider.Registry
	Cooldown *Cooldown
}

// New constructs a Router over registered API providers.
func New(reg *provider.Registry, cd *Cooldown) *Router {
	if cd == nil {
		cd = NewCooldown()
	}
	return &Router{Registry: reg, Cooldown: cd}
}

// ConfiguredRoutes returns the bindings eligible under the strategy and whether discovery
// may supply candidates when none of those bindings is usable.
func (r *Router) ConfiguredRoutes(routes []models.ModelRoute, strategy string) ([]models.ModelRoute, bool) {
	if len(routes) == 0 {
		return nil, true
	}
	if strategy == models.StrategyPinned {
		return routes[:1], false
	}
	for _, route := range routes {
		if r.Registry.Has(route.TargetProvider) {
			return routes, false
		}
	}
	return routes, true
}

// Resolve builds an execution Plan for clientModel, honoring explicit header/prefix overrides,
// DB route priorities + policy ("failover" | "pinned"), and exact catalog model discovery.
func (r *Router) Resolve(ctx context.Context, clientModel, headerProvider string) (*Plan, *ir.GatewayError) {
	return r.resolve(ctx, clientModel, headerProvider, r.Registry.Catalog(), false)
}

// ResolvePublished uses explicit bindings and exact catalog names, without accepting routing overrides or shorthand.
func (r *Router) ResolvePublished(ctx context.Context, clientModel string) (*Plan, *ir.GatewayError) {
	return r.resolve(ctx, clientModel, "", r.Registry.Catalog(), true)
}

// ResolveTest applies normal route precedence to the complete provider inventory, including auxiliary models.
func (r *Router) ResolveTest(ctx context.Context, clientModel, headerProvider string) (*Plan, *ir.GatewayError) {
	return r.resolve(ctx, clientModel, headerProvider, provider.InventoryLookup{Catalog: r.Registry.Catalog()}, false)
}

type modelLookup interface {
	HasExactModel(context.Context, *provider.Provider, string) bool
	MatchCanonicalModel(context.Context, *provider.Provider, string) (string, bool)
}

func (r *Router) resolve(ctx context.Context, clientModel, headerProvider string, catalog modelLookup, publishedOnly bool) (*Plan, *ir.GatewayError) {
	rawModel := strings.TrimSpace(clientModel)
	if rawModel == "" {
		return nil, ir.NewError(400, "missing_model", "model is required")
	}

	overrideProvider := strings.ToLower(strings.TrimSpace(headerProvider))
	overrideSource := "header"
	bareModel := rawModel

	if overrideProvider == "" && !publishedOnly {
		if pfx, rest, ok := r.splitProviderPrefix(rawModel); ok && r.shouldTreatAsProviderPrefix(ctx, rawModel, pfx, rest, catalog) {
			overrideProvider = pfx
			bareModel = rest
			overrideSource = "prefix"
		}
	}

	// 1. Explicit provider override via X-Nexus-Provider or <provider>/<model>.
	if overrideProvider != "" {
		return r.resolveExplicit(ctx, rawModel, bareModel, overrideProvider, overrideSource, catalog)
	}

	// 2. Explicit DB ModelRoute candidates sorted by (priority ASC, id ASC).
	routing := db.GetModelRouting(rawModel)
	strategy := routing.Strategy
	plan := &Plan{
		ClientModel: rawModel,
		Strategy:    strategy,
	}

	routes, useCatalog := r.ConfiguredRoutes(routing.Candidates, strategy)
	if len(routes) > 0 {
		var availableCandidates []Candidate
		var coolingCandidates []Candidate

		for _, route := range routes {
			provID := db.NormalizeProvider(route.TargetProvider)
			p, ok := r.Registry.Get(provID)
			if !ok {
				plan.SkippedReasons = append(plan.SkippedReasons, provID+": not registered")
				continue
			}
			if !p.Available() {
				plan.SkippedReasons = append(plan.SkippedReasons, provID+": disabled or missing endpoint/credentials")
				continue
			}

			targetModel := strings.TrimSpace(route.TargetModel)
			if targetModel == "" {
				targetModel = p.MapModel(rawModel)
			}
			cand := Candidate{
				Provider:        p,
				UpstreamModel:   targetModel,
				ReasoningEffort: route.ReasoningEffort,
				Source:          "db",
				Priority:        route.Priority,
			}

			if strategy == models.StrategyPinned {
				// Pin exclusively to the primary configured candidate (priority 0).
				plan.Forced = true
				plan.Candidates = []Candidate{cand}
				return plan, nil
			}

			if cooling, rem, reason := r.Cooldown.IsCoolingDown(p.ID); cooling {
				plan.SkippedReasons = append(plan.SkippedReasons,
					fmt.Sprintf("%s: cooling down (%ds, %s)", p.ID, int(rem.Seconds()), reason))
				cand.Cooling = true
				coolingCandidates = append(coolingCandidates, cand)
				continue
			}
			availableCandidates = append(availableCandidates, cand)
		}

		if len(availableCandidates) > 0 {
			// Cooling backends stay as a last resort behind every healthy one.
			plan.Candidates = append(availableCandidates, coolingCandidates...)
			return plan, nil
		}
		if len(coolingCandidates) > 0 {
			return nil, ir.NewError(503, "all_backends_cooling_down",
				fmt.Sprintf("all configured backends for %q are temporarily in cooldown (%s)", rawModel, strings.Join(plan.SkippedReasons, "; ")))
		}
		// A stale failover binding may still name a model in a registered provider's catalog.
		if !useCatalog {
			return nil, ir.NewError(503, "no_available_backend",
				fmt.Sprintf("no configured backend available for %q (%s)", rawModel, strings.Join(plan.SkippedReasons, "; ")))
		}
	}

	// 3. Implicit catalog discovery across available gateway providers in providers.yaml order.
	// Exact model ID matches are preferred; canonical normalization (CanonicalModelID) kicks in
	// when the caller passes an un-namespaced alias such as "deepseek-r1".
	if r.Registry != nil && r.Registry.Catalog() != nil {
		resolved, ge := r.resolveCatalogCandidates(ctx, rawModel, plan, catalog, publishedOnly)
		if ge != nil {
			return nil, ge
		}
		if resolved != nil {
			return resolved, nil
		}
	}

	if len(plan.SkippedReasons) > 0 {
		return nil, ir.NewError(503, "no_available_backend",
			fmt.Sprintf("no configured backend available for %q (%s)", rawModel, strings.Join(plan.SkippedReasons, "; ")))
	}

	return nil, ir.NewError(404, "model_not_found",
		fmt.Sprintf("model %q was not found in configured routes or discovered provider catalogs", rawModel))
}

func (r *Router) resolveCatalogCandidates(ctx context.Context, rawModel string, plan *Plan, cat modelLookup, publishedOnly bool) (*Plan, *ir.GatewayError) {
	providers := r.Registry.Available()

	var exactAvail, exactCool []Candidate
	for _, p := range providers {
		if !cat.HasExactModel(ctx, p, rawModel) {
			continue
		}
		cand := Candidate{
			Provider:      p,
			UpstreamModel: p.MapModel(rawModel),
			Source:        "catalog",
		}
		if coolingFlag, rem, reason := r.Cooldown.IsCoolingDown(p.ID); coolingFlag {
			plan.SkippedReasons = append(plan.SkippedReasons,
				fmt.Sprintf("%s: cooling down (%ds, %s)", p.ID, int(rem.Seconds()), reason))
			cand.Cooling = true
			exactCool = append(exactCool, cand)
			continue
		}
		exactAvail = append(exactAvail, cand)
	}
	if len(exactAvail) > 0 {
		plan.Candidates = append(exactAvail, exactCool...)
		return plan, nil
	}
	if len(exactCool) > 0 {
		return nil, ir.NewError(503, "all_backends_cooling_down",
			fmt.Sprintf("all matched backends for %q are cooling down (%s)", rawModel, strings.Join(plan.SkippedReasons, "; ")))
	}
	if publishedOnly {
		return nil, nil
	}

	var canonAvail, canonCool []Candidate
	for _, p := range providers {
		upstreamID, ok := cat.MatchCanonicalModel(ctx, p, rawModel)
		if !ok {
			continue
		}
		cand := Candidate{
			Provider:      p,
			UpstreamModel: p.MapModel(upstreamID),
			Source:        "catalog",
		}
		if coolingFlag, rem, reason := r.Cooldown.IsCoolingDown(p.ID); coolingFlag {
			plan.SkippedReasons = append(plan.SkippedReasons,
				fmt.Sprintf("%s: cooling down (%ds, %s)", p.ID, int(rem.Seconds()), reason))
			cand.Cooling = true
			canonCool = append(canonCool, cand)
			continue
		}
		canonAvail = append(canonAvail, cand)
	}
	if len(canonAvail) > 0 {
		plan.Candidates = append(canonAvail, canonCool...)
		return plan, nil
	}
	if len(canonCool) > 0 {
		return nil, ir.NewError(503, "all_backends_cooling_down",
			fmt.Sprintf("all canonical backends for %q are cooling down (%s)", rawModel, strings.Join(plan.SkippedReasons, "; ")))
	}
	return nil, nil
}

func (r *Router) resolveExplicit(ctx context.Context, rawModel, bareModel, provID, source string, catalog modelLookup) (*Plan, *ir.GatewayError) {
	p, ok := r.Registry.Get(provID)
	if !ok {
		return nil, ir.NewError(404, "unknown_provider", fmt.Sprintf("unknown provider %q", provID))
	}
	if !p.Available() {
		return nil, ir.NewError(503, "provider_unavailable",
			fmt.Sprintf("provider %q is disabled or lacks an endpoint or credentials", p.ID))
	}

	route := db.GetProviderModelRoute(rawModel, p.ID)
	if route.TargetModel == "" && bareModel != rawModel {
		route = db.GetProviderModelRoute(bareModel, p.ID)
	}
	targetModel := route.TargetModel
	if targetModel == "" {
		candidateModel := bareModel
		if bareModel == rawModel {
			if pfx, rest, hasPfx := r.splitProviderPrefix(rawModel); hasPfx && pfx == p.ID && r.Registry.Catalog() != nil {
				if !catalog.HasExactModel(ctx, p, rawModel) && catalog.HasExactModel(ctx, p, rest) {
					candidateModel = rest
				}
			}
		}
		targetModel = p.MapModel(candidateModel)
	}

	return &Plan{
		ClientModel: rawModel,
		Strategy:    models.StrategyPinned,
		Forced:      true,
		Candidates: []Candidate{{
			Provider:        p,
			UpstreamModel:   targetModel,
			ReasoningEffort: route.ReasoningEffort,
			Source:          source,
		}},
	}, nil
}

// shouldTreatAsProviderPrefix disambiguates explicit `<provider>/<model>` routing prefixes
// from upstream vendor-namespaced model IDs (such as `nvidia/nemotron-...`, `nvidia/...:free`,
// `google/gemma-...`, `openai/gpt-oss-...`, or `deepseek/...`).
func (r *Router) shouldTreatAsProviderPrefix(ctx context.Context, rawModel, pfx, rest string, catalog modelLookup) bool {
	if len(db.GetModelCandidates(rawModel)) > 0 {
		return false
	}

	if r.Registry == nil {
		return false
	}
	p, ok := r.Registry.Get(pfx)
	if !ok {
		return false
	}
	if db.GetModelRoute(rawModel, p.ID) != "" || db.GetModelRoute(rest, p.ID) != "" {
		return true
	}
	if !p.Available() {
		if r.hasCatalogModel(ctx, rawModel, catalog) {
			return false
		}
		return true
	}
	if r.Registry.Catalog() != nil {
		if catalog.HasExactModel(ctx, p, rawModel) {
			return false
		}
		if catalog.HasExactModel(ctx, p, rest) {
			return true
		}
		if r.hasCatalogModel(ctx, rawModel, catalog) {
			return false
		}
	}
	return true
}

func (r *Router) hasCatalogModel(ctx context.Context, modelID string, catalog modelLookup) bool {
	if r.Registry == nil || r.Registry.Catalog() == nil {
		return false
	}
	for _, p := range r.Registry.Available() {
		if catalog.HasExactModel(ctx, p, modelID) {
			return true
		}
	}
	return false
}

func (r *Router) splitProviderPrefix(model string) (providerID, bareModel string, ok bool) {
	idx := strings.IndexByte(model, '/')
	if idx <= 0 || idx >= len(model)-1 {
		return "", "", false
	}
	prefix := strings.ToLower(strings.TrimSpace(model[:idx]))
	rest := strings.TrimSpace(model[idx+1:])
	if rest == "" {
		return "", "", false
	}
	if r.Registry != nil && r.Registry.Has(prefix) {
		return prefix, rest, true
	}
	return "", "", false
}
