// Package routing compiles catalog bindings and plans gateway requests.
package routing

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/modelmeta"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

type Cooldown interface {
	IsCoolingDown(string) (bool, time.Duration, string)
	PeekProbe(string) (bool, time.Duration)
	ProbeCandidate(string) (bool, time.Duration)
}
type Dependencies struct {
	Cooldown Cooldown
	// Missing tells that a backend recently answered that it does not have the model.
	Missing  func(providerID, model string) bool
	Rotate   func(string, bool) uint64
	Usage    func(string) float64
	Latency  func(string) int64
	Meta     func(string, string) (modelmeta.Meta, bool)
	Affinity func(string, *ir.Request, bool) (string, bool)
}

// Candidate represents a resolved upstream backend attempt target for a request.
type Candidate struct {
	Provider        *provider.Provider
	UpstreamModel   string
	ReasoningEffort string
	Source          string // "header", "prefix", "db", "catalog"
	Priority        int
	Cooling         bool // provider or all of its keys cooling: tried only after every healthy candidate
	KeysCooling     bool // every configured key is cooling; still worth a try before a cooling provider
	Missing         bool // the backend recently said it does not have the model: tried only after those that may
}

// Plan holds ordered gateway candidates for a model.
type Plan struct {
	Path           string
	ClientModel    string
	Strategy       string
	Forced         bool
	Candidates     []Candidate
	SkippedReasons []string
	Trace          []Decision
	// SearchDropped: no candidate can search the web, and the request goes out without that tool.
	SearchDropped bool
}

// KeysCooling reports whether every configured key of p is cooling down. Such a backend would
// only replay the failure that cooled its keys, so it goes behind every healthy candidate.
func KeysCooling(p *provider.Provider) bool {
	return keysCooling(p, true)
}
func keysCooling(p *provider.Provider, dry bool) bool {
	if p.Keys == nil || p.Keys.IsNoKey() || p.Keys.Count() == 0 {
		return false
	}
	if dry {
		return p.Keys.PeekHealthyCount() == 0
	}
	return p.Keys.HealthyCount() == 0
}

func bucket(cd Cooldown, plan *Plan, cand Candidate, avail, keysCool, cool []Candidate, dry bool) ([]Candidate, []Candidate, []Candidate) {
	p := cand.Provider
	if cd != nil {
		if cooling, rem, reason := cd.IsCoolingDown(p.ID); cooling {
			plan.SkippedReasons = append(plan.SkippedReasons,
				fmt.Sprintf("%s: cooling down (%ds, %s)", p.ID, int(rem.Seconds()), reason))
			cand.Cooling = true
			return avail, keysCool, append(cool, cand)
		}
	}
	if keysCooling(p, dry) {
		plan.SkippedReasons = append(plan.SkippedReasons, p.ID+": all keys cooling down")
		cand.Cooling = true
		cand.KeysCooling = true
		return avail, append(keysCool, cand), cool
	}
	return append(avail, cand), keysCool, cool
}

func PickCoolingProbe(cd Cooldown, cooling []Candidate, dryRun bool) (Candidate, bool) {
	probe := cd.ProbeCandidate
	if dryRun {
		probe = cd.PeekProbe
	}
	for _, cand := range cooling {
		if ok, _ := probe(cand.Provider.ID); ok {
			return cand, true
		}
	}
	return Candidate{}, false
}

// Order reorders a non-pinned plan's candidates: the model's strategy first, then capability
// filters (too-small context windows and non-vision models for image requests go to the back),
// then the conversation's sticky backend to the front. Backends without the model and cooling ones
// stay last.
func Order(plan *Plan, req *ir.Request, session string, deps Dependencies, dry bool) {
	if plan == nil || plan.Forced || plan.Strategy == models.StrategyPinned || len(plan.Candidates) < 2 {
		return
	}
	var avail, last []Candidate
	for _, c := range plan.Candidates {
		if c.Cooling || c.Missing {
			last = append(last, c)
		} else {
			avail = append(avail, c)
		}
	}

	switch plan.Strategy {
	case models.StrategyRotate:
		if len(avail) > 1 {
			if deps.Rotate == nil {
				break
			}
			n := int(deps.Rotate(plan.ClientModel, dry)) % len(avail)
			avail = append(avail[n:], avail[:n]...)
		}
	case models.StrategyUsage:
		if deps.Usage == nil {
			break
		}
		sort.SliceStable(avail, func(i, j int) bool {
			return deps.Usage(avail[i].Provider.ID) < deps.Usage(avail[j].Provider.ID)
		})
	case models.StrategyFastest:
		if deps.Latency == nil {
			break
		}
		lat := func(c Candidate) int64 {
			if snap := deps.Latency(c.Provider.ID); snap > 0 {
				return snap
			}
			return math.MaxInt64 // unmeasured after measured
		}
		sort.SliceStable(avail, func(i, j int) bool { return lat(avail[i]) < lat(avail[j]) })
	}

	if plan.Trace != nil {
		for _, c := range avail {
			plan.mark(c, 8, "selected", plan.Strategy)
		}
	}
	if req != nil && deps.Meta != nil {
		est := EstimateTokens(req)
		images := hasImages(req)
		rank := func(c Candidate) int {
			meta, ok := deps.Meta(c.Provider.ID, c.UpstreamModel)
			if !ok {
				return 1
			}
			r := 0
			if meta.Context > 0 && meta.Context < est {
				r += 4 // too small for this conversation: last resort
			}
			if images && meta.Vision != nil {
				if !*meta.Vision {
					r += 2
				}
			} else if images {
				r++
			}
			return r
		}
		if plan.Trace != nil {
			for _, c := range avail {
				r := rank(c)
				if r >= 4 {
					plan.mark(c, 9, "demoted", "context")
				} else if r >= 2 {
					plan.mark(c, 9, "demoted", "vision")
				}
			}
		}
		sort.SliceStable(avail, func(i, j int) bool { return rank(avail[i]) < rank(avail[j]) })
	}

	if req != nil && req.WebSearch != nil && req.WebSearch.Engine == "native" {
		sort.SliceStable(avail, func(i, j int) bool {
			return websearch.TierOf(avail[i].Provider.Quirks.WebSearchMode) <
				websearch.TierOf(avail[j].Provider.Quirks.WebSearchMode)
		})
	}

	if plan.Trace != nil && req != nil && req.WebSearch != nil && req.WebSearch.Engine == "native" {
		for _, c := range avail {
			if websearch.TierOf(c.Provider.Quirks.WebSearchMode) > websearch.TierOf(avail[0].Provider.Quirks.WebSearchMode) {
				plan.mark(c, 10, "demoted", "web_tier")
			}
		}
	}
	if deps.Affinity != nil && session != "" {
		if st, ok := deps.Affinity(session+"|"+plan.ClientModel, req, dry); ok {
			for i, c := range avail {
				if c.Provider.ID == st && i > 0 {
					if !IsMidToolTurn(req) && req != nil && req.WebSearch != nil && req.WebSearch.Engine == "native" &&
						websearch.TierOf(c.Provider.Quirks.WebSearchMode) > websearch.TierOf(avail[0].Provider.Quirks.WebSearchMode) {
						break
					}
					plan.mark(c, 11, "promoted", "affinity")
					avail = append([]Candidate{c}, append(avail[:i:i], avail[i+1:]...)...)
					break
				}
			}
		}
	}
	plan.Candidates = append(avail, last...)
}

func IsMidToolTurn(req *ir.Request) bool {
	return req != nil && len(req.Messages) > 0 && req.Messages[len(req.Messages)-1].Role == ir.RoleTool
}

// EstimateTokens approximates the prompt size: text bytes/4 plus ~1200 per image.
func EstimateTokens(req *ir.Request) int {
	if req.InputTokenHint > 0 {
		return req.InputTokenHint
	}
	n := 0
	for _, p := range req.System {
		n += len(p.Text)
	}
	for _, m := range req.Messages {
		for _, p := range m.Parts {
			n += len(p.Text) + len(p.Args) + len(p.Result)
			for _, rp := range p.ResultParts {
				n += len(rp.Text)
				if rp.Kind == ir.KindImage {
					n += 4800
				}
			}
			if p.Kind == ir.KindImage {
				n += 4800
			}
		}
	}
	for _, t := range req.Tools {
		n += len(t.Description) + len(t.Schema)
	}
	return n / 4
}

func hasImages(req *ir.Request) bool {
	for _, m := range req.Messages {
		for _, p := range m.Parts {
			if p.Kind == ir.KindImage {
				return true
			}
			for _, rp := range p.ResultParts {
				if rp.Kind == ir.KindImage {
					return true
				}
			}
		}
	}
	return false
}

func SupportsWebSearch(c Candidate, clientProto ir.Protocol, ws *ir.WebSearchConfig, firstParty, hasTools bool) bool {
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
