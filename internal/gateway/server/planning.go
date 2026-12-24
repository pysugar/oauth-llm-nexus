package server

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

func (s *Server) planner() *routing.Planner {
	deps := s.orderDependencies()
	deps.Cooldown = s.Cooldown
	return &routing.Planner{Compiler: s.Compiler, Dependencies: deps}
}

func (s *Server) textFilter(name, today string, view *chatCatalogView) func(routing.Candidate) string {
	return func(c routing.Candidate) string {
		if !s.supportsTextChat(c, today) {
			return "capability"
		}
		return view.exclude(name, c).Reason
	}
}

func (s *Server) planExecution(w http.ResponseWriter, r *http.Request, kind provider.ModelKind, name string, input *ir.Request) (*routing.Plan, *ir.GatewayError) {
	started := time.Now()
	ci := callFrom(r)
	caller := clientkey.FromContext(r.Context())
	req := routing.Request{Name: name, Kind: kind, ProviderOverride: r.Header.Get("X-Nexus-Provider"), Input: input, Protocol: ci.Proto, Session: ci.Session, FirstParty: firstPartyChat(r), Wait: s.catalogWait, OnWait: ci.noteCatalogWait}
	if r.Context().Value(textChatKey{}) == true {
		view, err := s.chatCatalogView(r.Context())
		if err != nil {
			ge := chatCatalogUnavailable()
			noteRoute(r, started, ge)
			return nil, ge
		}
		caller = textChatCaller(caller)
		req.Mode = routing.Published
		req.TextChat = s.textFilter(name, time.Now().UTC().Format(time.DateOnly), view)
	} else if probe, ok := r.Context().Value(probeTargetKey{}).(*modelTestPlan); ok {
		probe.call = ci
		if ge := s.checkCallerModel(caller, name); ge != nil {
			noteRoute(r, started, ge)
			return nil, ge
		}
		if name != probe.Model || !probe.candidate.Provider.Available() {
			ge := ir.NewError(409, "test_target_changed", "the selected test target changed")
			noteRoute(r, started, ge)
			return nil, ge
		}
		req.Forced = &probe.candidate
	}
	req.AllowsModel, req.AllowsProvider = caller.AllowsModel, caller.AllowsProvider
	// Caps belong to the server and must run after authorization but before
	// search validation or any rotation of the selected candidates.
	if kind == provider.Chat {
		req.BeforeSearch = func() *ir.GatewayError {
			noteRoute(r, started, nil)
			return s.checkCallerCap(w, r)
		}
	}
	plan, ge := s.planner().Plan(r.Context(), req)
	if ge != nil && ge.Code == "forbidden_by_key_policy" {
		if modelError := s.checkCallerModel(caller, name); modelError != nil {
			ge = modelError
		} else {
			var denied []string
			for _, decision := range plan.Trace {
				if decision.Reason == "caller_denied" && !slices.Contains(denied, decision.Target.Provider) {
					denied = append(denied, decision.Target.Provider)
				}
			}
			ge = callerDenied(fmt.Sprintf("API key %q is not allowed to use any backend resolved for model %q (resolved: %s; allowed: %s)", caller.Name, plan.ClientModel, strings.Join(denied, ", "), strings.Join(caller.AllowedProviders, ", ")))
		}
	}
	ci.routing = routeTrace(plan)
	if plan.Path != "" {
		ci.routePath = plan.Path
	}
	if ci.routeDuration == nil {
		noteRoute(r, started, ge)
	}
	if ge == nil && kind != provider.Chat {
		ge = s.checkCallerCap(w, r)
	}
	return plan, ge
}
