package server

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

// Affinity tuning: a conversation stays on the backend that answered it while that backend's
// prompt cache is worth keeping.
const (
	affinityMinCacheTokens = 1024
	affinityColdDefault    = 5 * time.Minute
	affinityColdLong       = time.Hour // vendors with long-lived caches (DeepSeek)
	affinityMaxEntries     = 4096
	affinityKeep           = 30 * 24 * time.Hour
	usageHalfLife          = time.Hour
)

type stick struct {
	provider    string
	cacheTokens int
	at          time.Time
}

type affinityStore struct {
	mu      sync.Mutex
	entries map[string]stick
}

func (a *affinityStore) get(key string) (stick, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, ok := a.entries[key]
	if ok && time.Since(st.at) > affinityKeep {
		delete(a.entries, key)
		return stick{}, false
	}
	return st, ok
}

func (a *affinityStore) put(key string, st stick) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.entries == nil {
		a.entries = make(map[string]stick)
	}
	if len(a.entries) >= affinityMaxEntries {
		// Evict the oldest quarter.
		type kv struct {
			k  string
			at time.Time
		}
		all := make([]kv, 0, len(a.entries))
		for k, v := range a.entries {
			all = append(all, kv{k, v.at})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
		for _, e := range all[:len(all)/4] {
			delete(a.entries, e.k)
		}
	}
	a.entries[key] = st
}

// usageTracker keeps exponentially decayed token counts per provider (for StrategyUsage).
type usageTracker struct {
	mu   sync.Mutex
	vals map[string]decayed
}

type decayed struct {
	v  float64
	at time.Time
}

func decay(d decayed, now time.Time) float64 {
	if d.at.IsZero() {
		return 0
	}
	return d.v * math.Exp2(-now.Sub(d.at).Seconds()/usageHalfLife.Seconds())
}

func (u *usageTracker) add(provider string, tokens int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.vals == nil {
		u.vals = make(map[string]decayed)
	}
	now := time.Now()
	u.vals[provider] = decayed{v: decay(u.vals[provider], now) + float64(tokens), at: now}
}

func (u *usageTracker) score(provider string) float64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	return decay(u.vals[provider], time.Now())
}

type routingState struct {
	affinity affinityStore
	usage    usageTracker
	rot      sync.Map // client model -> *atomic.Uint64
}

func supportsWebSearch(c router.Candidate, clientProto ir.Protocol, ws *ir.WebSearchConfig, firstParty, hasTools bool) bool {
	if c.Provider == nil || ws == nil {
		return false
	}
	a, ok := websearch.For(c.Provider.Quirks.WebSearchMode)
	if !ok {
		return false
	}
	targetProto, passthrough, hasTarget := c.Provider.TargetFor(clientProto)
	if !hasTarget {
		return false
	}
	dec := a.Plan(websearch.RouteContext{
		ClientProto: clientProto,
		TargetProto: targetProto,
		Passthrough: passthrough,
		Model:       c.UpstreamModel,
		FirstParty:  firstParty,
		FreeOnly:    c.Provider.IsFreeOnly(),
		HasTools:    hasTools,
		HasEndpoint: func(p ir.Protocol) bool { return c.Provider.EndpointFor(p) != "" },
	}, ws)
	return dec.Supported
}

func filterWebSearchCandidates(plan *router.Plan, req *ir.Request, clientProto ir.Protocol, firstParty bool) *ir.GatewayError {
	if plan == nil || req == nil || req.WebSearch == nil {
		return nil
	}
	hasTools := len(req.Tools) > 0
	filtered := make([]router.Candidate, 0, len(plan.Candidates))
	for _, c := range plan.Candidates {
		if supportsWebSearch(c, clientProto, req.WebSearch, firstParty, hasTools) {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) == 0 {
		return ir.NewError(400, "web_search_not_supported",
			"no available backend for model "+plan.ClientModel+" supports web search")
	}
	plan.Candidates = filtered
	return nil
}

func (s *Server) orderPlan(plan *router.Plan, req *ir.Request, session string) {
	routing.Order(plan, req, session, s.orderDependencies(), false)
}

func (s *Server) orderDependencies() routing.Dependencies {
	d := routing.Dependencies{
		Usage: s.routing.usage.score,
		Rotate: func(name string, dry bool) uint64 {
			if dry {
				v, ok := s.routing.rot.Load(name)
				if !ok {
					return 0
				}
				return v.(*atomic.Uint64).Load()
			}
			v, _ := s.routing.rot.LoadOrStore(name, new(atomic.Uint64))
			return v.(*atomic.Uint64).Add(1) - 1
		},
		Latency: func(id string) int64 {
			if snap := s.Metrics.ProviderSnapshot(id); snap != nil {
				return snap.EWMALatencyMS
			}
			return 0
		},
		Affinity: func(key string, req *ir.Request, dry bool) (string, bool) {
			a := &s.routing.affinity
			if dry {
				a.mu.Lock()
				st, ok := a.entries[key]
				a.mu.Unlock()
				return st.provider, ok && time.Since(st.at) <= affinityKeep && s.shouldStick(st, req)
			}
			st, ok := a.get(key)
			return st.provider, ok && s.shouldStick(st, req)
		},
	}
	if s.Meta != nil {
		d.Meta = s.lookupMeta
	}
	return d
}

func (s *Server) shouldStick(st stick, req *ir.Request) bool {
	if routing.IsMidToolTurn(req) {
		return true // mid-turn (answering tool calls): always the same backend
	}
	if st.cacheTokens < affinityMinCacheTokens {
		return false
	}
	cold := affinityColdDefault
	if p, ok := s.Registry.Get(st.provider); ok && (p.Preset == "deepseek" || p.ID == "deepseek") {
		cold = affinityColdLong
	}
	return time.Since(st.at) <= cold
}

// observeRouting feeds affinity and the usage tracker after a successful call.
func (s *Server) observeRouting(session, clientModel, providerID string, u ir.Usage) {
	if providerID == "" {
		return
	}
	s.routing.usage.add(providerID, u.InputTokens+u.OutputTokens)
	if session != "" {
		s.routing.affinity.put(session+"|"+clientModel, stick{
			provider:    providerID,
			cacheTokens: u.CacheReadTokens + u.CacheWriteTokens,
			at:          time.Now(),
		})
	}
}
