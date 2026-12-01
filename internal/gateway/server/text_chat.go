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

func (s *Server) resolveTextChat(ctx context.Context, model string, caller *clientkey.Caller, today string) (*router.Plan, *ir.GatewayError) {
	if ge := checkCallerModel(caller, model); ge != nil {
		return nil, ge
	}
	lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	plan, ge := s.Router.ResolvePublished(lookup, model)
	if ge != nil {
		return nil, ge
	}
	if ge = applyCallerPolicy(caller, plan); ge != nil {
		return nil, ge
	}
	plan.Candidates = slices.DeleteFunc(plan.Candidates, func(candidate router.Candidate) bool {
		// An explicit binding can resolve before the provider inventory has been read.
		if candidate.Source == "db" {
			s.Registry.Catalog().EnsureFresh(lookup, candidate.Provider)
		}
		return !s.supportsTextChat(candidate, today)
	})
	if len(plan.Candidates) == 0 {
		return nil, ir.NewError(http.StatusBadRequest, "text_chat_not_supported", "the published model has no permitted text-chat route")
	}
	return plan, nil
}
