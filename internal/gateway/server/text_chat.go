package server

import (
	"context"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"net/http"
	"slices"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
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

func (s *Server) supportsTextChat(candidate routing.Candidate, today string) bool {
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
	candidate routing.Candidate
	chatExclusion
}
