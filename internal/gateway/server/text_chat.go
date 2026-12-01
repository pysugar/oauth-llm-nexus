package server

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

type textChatKey struct{}

func (s *Server) HandleTextChat(w http.ResponseWriter, r *http.Request) {
	ctx := context.WithValue(r.Context(), textChatKey{}, true)
	s.HandleOpenAIChat(w, r.WithContext(ctx))
}

// Apply the wider grant to routing only. Keep the real caller in the request for accounting and limits.
func textChatCaller(caller *clientkey.Caller) *clientkey.Caller {
	if caller != nil && caller.FullChatCatalog {
		return nil
	}
	return caller
}

func (s *Server) supportsTextChat(candidate router.Candidate, today string) bool {
	p := candidate.Provider
	if _, _, ok := p.TargetFor(ir.ProtoOpenAIChat); !ok {
		return false
	}
	m := s.Registry.Catalog().ModelDetails(p, candidate.UpstreamModel)
	return m.StatusOn(today) != "retired" && slices.Contains(m.Operations, provider.Chat) &&
		(len(m.InputModalities) == 0 || slices.Contains(m.InputModalities, "text")) &&
		(len(m.OutputModalities) == 0 || slices.Contains(m.OutputModalities, "text"))
}

type chatRoute struct {
	candidate router.Candidate
	chatExclusion
}

// classifyTextChat resolves a published model for the caller and says, for every resolved route,
// whether the text-chat policy keeps it. Listing and sending share this decision.
func (s *Server) classifyTextChat(ctx context.Context, model string, caller *clientkey.Caller, today string, view *chatCatalogView) (*router.Plan, []chatRoute, *ir.GatewayError) {
	if ge := checkCallerModel(caller, model); ge != nil {
		return nil, nil, ge
	}
	lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	plan, ge := s.Router.ResolvePublished(lookup, model)
	if ge != nil {
		return nil, nil, ge
	}
	if ge = applyCallerPolicy(caller, plan); ge != nil {
		return nil, nil, ge
	}
	routes := make([]chatRoute, 0, len(plan.Candidates))
	for _, candidate := range plan.Candidates {
		// An explicit binding can resolve before the provider inventory has been read.
		if candidate.Source == "db" {
			s.Registry.Catalog().EnsureFresh(lookup, candidate.Provider)
		}
		route := chatRoute{candidate: candidate}
		if !s.supportsTextChat(candidate, today) {
			route.Reason = "capability"
		} else {
			route.chatExclusion = view.exclude(model, candidate)
		}
		routes = append(routes, route)
	}
	return plan, routes, nil
}

func (s *Server) resolveTextChat(ctx context.Context, model string, caller *clientkey.Caller, today string, view *chatCatalogView) (*router.Plan, *ir.GatewayError) {
	plan, routes, ge := s.classifyTextChat(ctx, model, caller, today, view)
	if ge != nil {
		return nil, ge
	}
	plan.Candidates = plan.Candidates[:0]
	capable := false
	for _, route := range routes {
		capable = capable || route.Reason != "capability"
		if route.Reason == "" {
			plan.Candidates = append(plan.Candidates, route.candidate)
		}
	}
	if len(plan.Candidates) == 0 {
		if capable {
			return nil, ir.NewError(http.StatusBadRequest, "chat_catalog_hidden", "a Nexus chat catalog rule hides every text-chat route of this model")
		}
		return nil, ir.NewError(http.StatusBadRequest, "text_chat_not_supported", "the published model has no permitted text-chat route")
	}
	return plan, nil
}
