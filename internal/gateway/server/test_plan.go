package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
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

func (s *Server) modelTestPlan(ctx context.Context, model, pin string, native bool) (*modelTestPlan, *ir.GatewayError) {
	caller := clientkey.FromContext(ctx)
	if ge := checkCallerModel(caller, model); ge != nil {
		return nil, ge
	}
	plan, ge := s.Router.ResolveTest(ctx, model, pin)
	if ge != nil {
		return nil, ge
	}
	if ge = applyCallerPolicy(caller, plan); ge != nil {
		return nil, ge
	}
	cand := plan.Candidates[0]
	cat := s.Registry.Catalog()
	if native || cand.Provider.IsFreeOnly() {
		if native && pin == "" {
			return nil, ir.NewError(400, "missing_provider", "a backend is required for a native model ID")
		}
		id := cand.UpstreamModel
		if native {
			id = model
		}
		if !(provider.InventoryLookup{Catalog: cat}).HasExactModel(ctx, cand.Provider, id) {
			return nil, ir.NewError(404, "model_not_found", "the backend does not list this native model ID")
		}
		if native {
			cand.UpstreamModel, cand.Source = model, "catalog"
		}
	} else {
		cat.EnsureFresh(ctx, cand.Provider)
	}
	m := cat.ModelDetails(cand.Provider, cand.UpstreamModel)
	return &modelTestPlan{Model: model, Provider: cand.Provider.ID, UpstreamModel: cand.UpstreamModel, Kind: m.Kind, Profiles: m.TestProfiles, candidate: cand}, nil
}

// HandleGatewayTestPlan resolves aliases and returns available probes without inference.
func (s *Server) HandleGatewayTestPlan(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	plan, ge := s.modelTestPlan(ctx, strings.TrimSpace(r.URL.Query().Get("model")), r.URL.Query().Get("provider"), r.URL.Query().Get("native") == "true")
	if ge != nil {
		writeJSON(w, ge.HTTPStatus, map[string]string{"error": ge.Message, "code": ge.Code})
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

type probeTargetKey struct{}

// Keep the validated native model fixed through dispatch, even when aliases, cooldowns
// or candidate priorities change between planning and inference.
func resolveRequestPlan(r *http.Request, model string, resolve func(context.Context, string, string) (*router.Plan, *ir.GatewayError)) (*router.Plan, *ir.GatewayError) {
	if probe, ok := r.Context().Value(probeTargetKey{}).(*modelTestPlan); ok {
		if model != probe.Model || !probe.candidate.Provider.Available() {
			return nil, ir.NewError(409, "test_target_changed", "the selected test target changed")
		}
		return &router.Plan{ClientModel: model, Forced: true, Candidates: []router.Candidate{probe.candidate}}, nil
	}
	return resolve(r.Context(), model, r.Header.Get("X-Nexus-Provider"))
}
