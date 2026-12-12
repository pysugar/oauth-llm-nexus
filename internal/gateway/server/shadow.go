package server

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

type shadowLimiter struct {
	mu    sync.Mutex
	start time.Time
	count int
}

func (l *shadowLimiter) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.start) >= time.Minute {
		l.start = time.Now()
		l.count = 0
	}
	if l.count >= 5 {
		return false
	}
	l.count++
	return true
}

type shadowCheck struct {
	server     *Server
	kind, name string
	table      *routing.Table
	plan       *routing.Plan
	err        *ir.GatewayError
}

func (s *Server) beginShadow(r *http.Request, kind provider.ModelKind, name string, input *ir.Request, view *chatCatalogView, today string) (check *shadowCheck) {
	if !s.shadowEnabled {
		return nil
	}
	x := &shadowCheck{server: s, kind: string(kind), name: name}
	if view != nil {
		x.kind = "text_chat"
	}
	defer func() {
		if recover() != nil {
			x.failed()
			check = nil
		}
	}()
	if _, forced := r.Context().Value(probeTargetKey{}).(*modelTestPlan); forced {
		x.record("skipped_forced")
		return nil
	}
	x.table = s.Compiler.Load()
	if !s.Compiler.Current(x.table) {
		x.record("skipped_stale_table")
		return nil
	}
	caller := clientkey.FromContext(r.Context())
	ci := callFrom(r)
	req := routing.Request{Name: name, Kind: kind, ProviderOverride: r.Header.Get("X-Nexus-Provider"), Input: input, Protocol: ci.Proto, Session: ci.Session, FirstParty: firstPartyChat(r), DryRun: true, Wait: 0}
	if view != nil {
		caller = textChatCaller(caller)
		req.Mode = routing.Published
		req.TextChat = func(c routing.Candidate) string {
			if !s.supportsTextChat(c, today) {
				return "capability"
			}
			return view.exclude(name, c).Reason
		}
	}
	req.AllowsModel, req.AllowsProvider = caller.AllowsModel, caller.AllowsProvider
	deps := s.orderDependencies()
	deps.Cooldown = s.Router.Cooldown
	planner := routing.Planner{Compiler: s.Compiler, Dependencies: deps}
	x.plan, x.err = planner.Plan(r.Context(), req)
	return x
}

func (x *shadowCheck) record(result string) {
	x.server.exporter.shadow.WithLabelValues(x.kind, result).Inc()
}
func (x *shadowCheck) failed() {
	x.record("mismatch")
	// Neither panic payloads nor gateway error messages are safe to log.
	if x.server.shadowLogs.allow() {
		log.Printf("[RoutingShadow] panic kind=%s model=%.128q", x.kind, x.name)
	}
}
func (x *shadowCheck) finish(r *http.Request, old *routing.Plan, ge *ir.GatewayError) {
	if x == nil {
		return
	}
	defer func() {
		if recover() != nil {
			x.failed()
		}
	}()
	switch {
	case x.plan.NeedsWait || callFrom(r).catalogWait > 0:
		x.record("skipped_wait")
	case !x.server.Compiler.Current(x.table):
		x.record("skipped_stale_table")
	case routing.Equivalent(old, ge, x.plan, x.err):
		x.record("match")
	default:
		x.record("mismatch")
		if x.server.shadowLogs.allow() {
			log.Printf("[RoutingShadow] kind=%s model=%.128q old=%s new=%s trace=%s", x.kind, x.name, shadowSummary(old, ge), shadowSummary(x.plan, x.err), shadowTrace(x.plan))
		}
	}
}
func shadowSummary(p *routing.Plan, ge *ir.GatewayError) string {
	if ge != nil {
		return fmt.Sprintf("%d/%s", ge.HTTPStatus, ge.Code)
	}
	if p == nil {
		return "nil"
	}
	out := fmt.Sprintf("%s/forced=%t", p.Strategy, p.Forced)
	for _, c := range p.Candidates[:min(8, len(p.Candidates))] {
		out += fmt.Sprintf(" (%.64q,%.128q,%s,%.16q)", c.Provider.ID, c.UpstreamModel, c.Source, c.ReasoningEffort)
	}
	return out
}
func shadowTrace(p *routing.Plan) string {
	var out string
	for _, d := range p.Trace[:min(12, len(p.Trace))] {
		out += fmt.Sprintf(" %d/%s/%s", d.Stage, d.Outcome, d.Reason)
	}
	return out
}
