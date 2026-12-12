package server

import (
	"maps"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

func TestPlannerDryRunState(t *testing.T) {
	s := setupStreamServer(t, okScript, okScript, nil)
	sql, _ := s.DB.DB()
	defer sql.Close()
	if err := routingtest.Policy(s.DB, "m", "rotate"); err != nil {
		t.Fatal(err)
	}
	s.Compiler.Rebuild()
	now := time.Now()
	cd := router.NewCooldownWithClock(func() time.Time { return now })
	deps := s.orderDependencies()
	deps.Cooldown = cd
	p := routing.Planner{Compiler: s.Compiler, Dependencies: deps}
	s.observeRouting("session", "m", "a", ir.Usage{CacheReadTokens: 4096})
	var count atomic.Uint64
	count.Store(1)
	s.routing.rot.Store("m", &count)
	affinity, usage := maps.Clone(s.routing.affinity.entries), maps.Clone(s.routing.usage.vals)
	for _, cool := range []bool{false, true} {
		if cool {
			cd.MarkFailure("a", 429, "busy")
			cd.MarkFailure("b", 429, "busy")
			now = now.Add(16 * time.Second)
		}
		before := cd.Snapshot()
		plan, ge := p.Plan(t.Context(), routing.Request{Name: "m", Session: "session", DryRun: true})
		if ge != nil || len(plan.Candidates) == 0 || plan.Candidates[0].Provider.ID != "a" {
			t.Fatal(plan, ge)
		}
		if !maps.Equal(before, cd.Snapshot()) || count.Load() != 1 || !maps.Equal(affinity, s.routing.affinity.entries) || !maps.Equal(usage, s.routing.usage.vals) {
			t.Fatal("dry run mutated routing state")
		}
		if cool {
			if ok, _ := cd.PeekProbe("a"); !ok {
				t.Fatal("probe consumed")
			}
		}
		if !cool && (plan.Trace[0].Reason != "healthy" || plan.Trace[len(plan.Trace)-1].Reason != "affinity") {
			t.Fatal(plan.Trace)
		}
	}
}
