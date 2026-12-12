package provider_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

func TestCatalogColdAndMissShareDeadline(t *testing.T) {
	for _, tc := range []struct {
		name           string
		age            time.Duration
		coldReplyAfter time.Duration
		code           string
		status         int
	}{
		{"cold-exhausts-budget", 11 * time.Minute, 0, "model_catalog_unavailable", http.StatusServiceUnavailable},
		{"miss-uses-remaining-budget", 2 * time.Minute, 150 * time.Millisecond, "model_not_found", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			budget := 200 * time.Millisecond
			if tc.coldReplyAfter > 0 {
				budget = 400 * time.Millisecond
			}
			var coldCalls, warmCalls atomic.Int32
			warmRefresh := make(chan struct{}, 1)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/cold/models":
					coldCalls.Add(1)
					if tc.coldReplyAfter > 0 {
						timer := time.NewTimer(tc.coldReplyAfter)
						defer timer.Stop()
						select {
						case <-timer.C:
							fmt.Fprint(w, `{"data":[{"id":"known-cold-model"}]}`)
						case <-ctx.Done():
						}
						return
					}
					<-ctx.Done()
				case "/warm/models":
					if warmCalls.Add(1) == 1 {
						fmt.Fprint(w, `{"data":[{"id":"known-warm-model"}]}`)
						return
					}
					select {
					case warmRefresh <- struct{}{}:
					default:
					}
					<-ctx.Done()
				}
			}))
			defer upstream.Close()
			defer cancel()
			cold := &provider.Provider{ID: "cold", Enabled: true, NoKey: true,
				Endpoints: provider.Endpoints{OpenAIChat: upstream.URL + "/cold"}}
			warm := &provider.Provider{ID: "warm", Enabled: true, NoKey: true,
				Endpoints: provider.Endpoints{OpenAIChat: upstream.URL + "/warm"}}
			reg := provider.NewRegistryWithProviders(upstream.Client(), cold, warm)
			cat := reg.Catalog()
			var clock atomic.Int64
			clock.Store(time.Now().UnixNano())
			provider.SetCatalogClockForTest(cat, func() time.Time { return time.Unix(0, clock.Load()) })
			if _, err := cat.Refresh(ctx, warm); err != nil {
				t.Fatal(err)
			}
			clock.Add(int64(tc.age))
			var waits []provider.WaitEvent
			scope := routing.Request{Name: "absent-from-both-catalogs", Wait: budget, OnWait: func(event provider.WaitEvent) { waits = append(waits, event) }}
			started := time.Now()
			plan, ge := (&routing.Planner{Compiler: routing.NewCompiler(reg, nil)}).Plan(ctx, scope)
			if elapsed := time.Since(started); elapsed >= budget+100*time.Millisecond {
				t.Fatalf("cold and miss exceeded the single deadline: %v", elapsed)
			}
			if len(plan.Candidates) != 0 || ge == nil || ge.HTTPStatus != tc.status || ge.Code != tc.code {
				t.Fatalf("got plan=%+v error=%v, want %d %s", plan, ge, tc.status, tc.code)
			}
			select {
			case <-warmRefresh:
			case <-ctx.Done():
				t.Fatal("expected one refresh of the aged snapshot")
			}
			if coldCalls.Load() != 1 || warmCalls.Load() != 2 {
				t.Fatalf("expected one refresh each after seeding, got cold=%d warm=%d", coldCalls.Load(), warmCalls.Load()-1)
			}
			if tc.coldReplyAfter == 0 {
				if len(waits) != 1 || waits[0].Reason != "cold" || waits[0].Outcome != "budget_exceeded" {
					t.Fatalf("expected only the exhausted cold wait, got %+v", waits)
				}
			} else if len(waits) != 2 || waits[0].Reason != "cold" || waits[0].Outcome != "completed" ||
				waits[1].Reason != "miss" || waits[1].Outcome != "budget_exceeded" {
				t.Fatalf("expected cold success followed by miss timeout, got %+v", waits)
			}
		})
	}
}
