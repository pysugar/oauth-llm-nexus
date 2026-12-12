package router

import (
	"context"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestCooldownRecoveryProbeAndExclusions(t *testing.T) {
	gdb := newRouterTestDB(t)
	now := time.Unix(1_700_000_000, 0)
	cd := NewCooldown()
	cd.nowFunc = func() time.Time { return now }

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		_, _ = rec.WriteString(`{"data":[{"id":"m"}]}`)
		return rec.Result(), nil
	})}
	p1 := &provider.Provider{
		ID: "p1", Enabled: true, Endpoints: provider.Endpoints{OpenAIChat: "http://p1.test/v1"},
		Native: []ir.Protocol{ir.ProtoOpenAIChat}, Prefer: ir.ProtoOpenAIChat,
		Keys: provider.NewKeyRing(false, "k1"),
	}
	r := routing.Planner{Compiler: routing.NewCompiler(provider.NewRegistryWithProviders(client, p1), gdb), Dependencies: routing.Dependencies{Cooldown: cd}}
	_ = db.CreateModelRoute(gdb, &models.ModelRoute{ClientModel: "m", TargetProvider: "p1", TargetModel: "m", Priority: 0, IsActive: true})

	// 1. Transient 502/429 outage -> immediately blocked with 503, probe denied before 15s.
	cd.MarkFailure("p1", 429, "rate limit")
	if _, ge := r.Plan(context.Background(), routing.Request{Name: "m"}); ge == nil || ge.Code != "all_backends_cooling_down" {
		t.Fatalf("expected immediate 503 all_backends_cooling_down, got %+v", ge)
	}

	now = now.Add(16 * time.Second)
	plan, ge := r.Plan(context.Background(), routing.Request{Name: "m"})
	if ge != nil || len(plan.Candidates) != 1 || !plan.Candidates[0].Cooling {
		t.Fatalf("expected 1 recovery probe candidate after 16s, got plan=%+v err=%+v", plan, ge)
	}

	// Second caller inside 30s probe interval is still held out.
	now = now.Add(5 * time.Second)
	if _, ge := r.Plan(context.Background(), routing.Request{Name: "m"}); ge == nil || ge.Code != "all_backends_cooling_down" {
		t.Fatalf("expected second probe within 30s to be denied, got %+v", ge)
	}

	// After >=30s since lastProbe, another probe is allowed, and RecordSuccess clears cooldown.
	now = now.Add(30 * time.Second)
	plan, ge = r.Plan(context.Background(), routing.Request{Name: "m"})
	if ge != nil || len(plan.Candidates) != 1 {
		t.Fatalf("expected second recovery probe after 30s, got plan=%+v err=%+v", plan, ge)
	}
	cd.RecordSuccess("p1")
	if cooling, _, _ := cd.IsCoolingDown("p1"); cooling {
		t.Fatalf("expected RecordSuccess to clear cooldown")
	}

	// 2. Auth/credit errors (401/402/403) and explicit Retry-After must NEVER probe early.
	for _, status := range []int{401, 402, 403} {
		cd.Clear("p1")
		cd.MarkFailure("p1", status, "auth/credit")
		now = now.Add(40 * time.Second)
		if ok, _ := cd.ProbeCandidate("p1"); ok {
			t.Fatalf("status %d must never probe early", status)
		}
	}

	cd.Clear("p1")
	cd.MarkFailureWithRetry("p1", 429, "retry-after", 120*time.Second)
	now = now.Add(60 * time.Second)
	if ok, _ := cd.ProbeCandidate("p1"); ok {
		t.Fatalf("explicit Retry-After must never probe early")
	}
}
