package server

import (
	"fmt"
	"net/http"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// callerDenied builds the 403 returned when a client key's allowlist excludes a request.
func callerDenied(msg string) *ir.GatewayError {
	ge := ir.NewError(http.StatusForbidden, "forbidden_by_key_policy", msg)
	ge.Type = "permission_error"
	return ge
}

// checkCallerModel rejects client model aliases outside the caller's model allowlist.
func (s *Server) checkCallerModel(c *clientkey.Caller, model string) *ir.GatewayError {
	if s.Compiler.Latest().Allows(c.AllowsModel, model) {
		return nil
	}
	return callerDenied(fmt.Sprintf("API key %q is not allowed to use model %q", c.Name, model))
}

// checkCallerDirect gates gateway paths that bypass the router and always hit providerID
// (e.g. Gemini countTokens/embedContent forwarding).
func (s *Server) checkCallerDirect(c *clientkey.Caller, providerID, model string) *ir.GatewayError {
	if ge := s.checkCallerModel(c, model); ge != nil {
		return ge
	}
	if !c.AllowsProvider(providerID) {
		return callerDenied(fmt.Sprintf("API key %q is not allowed to use provider %q", c.Name, providerID))
	}
	return nil
}

func callerName(r *http.Request) string {
	if c := clientkey.FromContext(r.Context()); c != nil {
		return c.Name
	}
	return ""
}

// recordSuccess updates global/provider/model metrics and the calling key's counters.
func (s *Server) recordSuccess(r *http.Request, providerID, clientModel string, status int, latency time.Duration, usage ir.Usage) {
	s.recordPrometheus(r, providerID, status, latency)
	s.Metrics.recordTarget(callFrom(r), providerID, latency, true)
	s.Metrics.RecordSuccess(providerID, clientModel, status, latency, usage)
	s.Metrics.RecordKeySuccess(callerName(r), providerID, clientModel, status, latency, usage)
	s.recordUsage(r, providerID, clientModel, status, latency, usage, "")
}

// recordError updates global/provider/model metrics and the calling key's counters.
func (s *Server) recordError(r *http.Request, providerID, clientModel string, status int, latency time.Duration, errMsg string) {
	s.recordPrometheus(r, providerID, status, latency)
	if status != 499 { // the client leaving says nothing about the backend
		s.Metrics.recordTarget(callFrom(r), providerID, latency, false)
	}
	s.Metrics.RecordError(providerID, clientModel, status, latency, errMsg)
	s.Metrics.RecordKeyError(callerName(r), providerID, clientModel, status, latency, errMsg)
	s.recordUsage(r, providerID, clientModel, status, latency, ir.Usage{}, errMsg)
}
