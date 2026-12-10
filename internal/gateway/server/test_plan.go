package server

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

type modelTestPlan struct {
	Model         string             `json:"model"`
	Provider      string             `json:"provider"`
	UpstreamModel string             `json:"upstream_model"`
	Kind          provider.ModelKind `json:"kind"`
	Profiles      []string           `json:"test_profiles"`
	candidate     router.Candidate
}

func (s *Server) modelTestPlan(ctx context.Context, model, pin string, native bool, candidateID uint) (*modelTestPlan, *ir.GatewayError) {
	caller := clientkey.FromContext(ctx)
	if ge := checkCallerModel(caller, model); ge != nil {
		return nil, ge
	}
	var selected models.ModelRoute
	if candidateID != 0 {
		if native || pin == "" {
			return nil, ir.NewError(400, "invalid_candidate", "a route candidate requires its backend and client model")
		}
		candidates := db.GetModelCandidates(model)
		i := slices.IndexFunc(candidates, func(route models.ModelRoute) bool {
			return route.ID == candidateID && route.TargetProvider == db.NormalizeProvider(pin)
		})
		if i < 0 {
			return nil, ir.NewError(409, "test_target_changed", "the selected route candidate is no longer available")
		}
		selected = candidates[i]
	}
	scope := router.Scope{AllowProvider: caller.AllowsProvider, Wait: testTimeout, DryRun: true}
	started := time.Now()
	plan, ge := s.Router.ResolveTestScoped(ctx, model, pin, scope)
	if ge != nil {
		return nil, ge
	}
	if ge = applyCallerPolicy(caller, plan); ge != nil {
		return nil, ge
	}
	cand := plan.Candidates[0]
	if selected.ID != 0 {
		cand.UpstreamModel, cand.Source, cand.Priority = selected.TargetModel, "db", selected.Priority
		cand.ReasoningEffort = selected.ReasoningEffort
		if cand.UpstreamModel == "" {
			cand.UpstreamModel = cand.Provider.MapModel(model)
		}
	}
	cat := s.Registry.Catalog()
	if cat.State(cand.Provider) == provider.CatalogCold && caller.AllowsProvider(cand.Provider.ID) {
		cat.Await(ctx, []*provider.Provider{cand.Provider}, "test", testTimeout-time.Since(started))
	}
	if native || cand.Provider.IsFreeOnly() {
		if native && pin == "" {
			return nil, ir.NewError(400, "missing_provider", "a backend is required for a native model ID")
		}
		id := cand.UpstreamModel
		if native {
			id = model
		}
		if !(provider.InventoryLookup{Catalog: cat}).HasExactModel(ctx, cand.Provider, id) {
			if cat.State(cand.Provider) == provider.CatalogCold {
				return nil, router.CatalogUnavailable()
			}
			return nil, ir.NewError(404, "model_not_found", "the backend does not list this native model ID")
		}
		if native {
			cand.UpstreamModel, cand.Source = model, "catalog"
			cand.ReasoningEffort = ""
		}
	}
	m := cat.ModelDetails(cand.Provider, cand.UpstreamModel)
	return &modelTestPlan{Model: model, Provider: cand.Provider.ID, UpstreamModel: cand.UpstreamModel, Kind: m.Kind, Profiles: m.TestProfiles, candidate: cand}, nil
}

// HandleGatewayTestPlan resolves aliases and returns available probes without inference.
func (s *Server) HandleGatewayTestPlan(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var candidateID uint64
	if raw := query.Get("candidate_id"); raw != "" {
		var err error
		candidateID, err = strconv.ParseUint(raw, 10, strconv.IntSize)
		if err != nil || candidateID == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid candidate ID", "code": "invalid_candidate"})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	plan, ge := s.modelTestPlan(ctx, strings.TrimSpace(query.Get("model")), query.Get("provider"), query.Get("native") == "true", uint(candidateID))
	if ge != nil {
		if ge.Code == "model_catalog_unavailable" {
			w.Header().Set("Retry-After", "2")
		}
		writeJSON(w, ge.HTTPStatus, map[string]string{"error": ge.Message, "code": ge.Code})
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

type probeTargetKey struct{}

// Keep the validated native model fixed through dispatch, even when aliases, cooldowns
// or candidate priorities change between planning and inference.
func resolveRequestPlan(r *http.Request, model string, scope router.Scope, resolve func(context.Context, string, string, router.Scope) (*router.Plan, *ir.GatewayError)) (*router.Plan, *ir.GatewayError) {
	if probe, ok := r.Context().Value(probeTargetKey{}).(*modelTestPlan); ok {
		if model != probe.Model || !probe.candidate.Provider.Available() {
			return nil, ir.NewError(409, "test_target_changed", "the selected test target changed")
		}
		return &router.Plan{ClientModel: model, Forced: true, Candidates: []router.Candidate{probe.candidate}}, nil
	}
	return resolve(r.Context(), model, r.Header.Get("X-Nexus-Provider"), scope)
}
