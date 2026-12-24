package routing

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

type LookupMode int

const (
	Full LookupMode = iota
	Published
	Inventory
)

type Request struct {
	Name, ProviderOverride, Session string
	Kind                            provider.ModelKind
	Protocol                        ir.Protocol
	Mode                            LookupMode
	AllowsModel, AllowsProvider     func(string) bool
	TextChat                        func(Candidate) string
	Input                           *ir.Request
	FirstParty, DryRun              bool
	Wait                            time.Duration
	OnWait                          func(provider.WaitEvent)
	BeforeSearch                    func() *ir.GatewayError
	Forced                          *Candidate
}
type Decision struct {
	Target                  Target
	Stage                   int
	Outcome, Reason, Detail string
}
type Planner struct {
	Compiler *Compiler
	Dependencies
}

// A query pins one table until a bounded Await completes.
type query struct {
	*Planner
	Request
	ctx      context.Context
	table    *Table
	deadline time.Time
	out      *Plan
}

func (p *Planner) Plan(ctx context.Context, r Request) (*Plan, *ir.GatewayError) {
	if r.Kind == "" {
		r.Kind = provider.Chat
	}
	out := &Plan{ClientModel: strings.TrimSpace(r.Name), Strategy: models.StrategyFailover}
	q := query{p, r, ctx, p.Compiler.Latest(), time.Now().Add(r.Wait), out}
	ge := q.run()
	if ge != nil {
		out.Candidates = nil
		if len(out.Trace) == 0 {
			stage := 1
			if ge.HTTPStatus == 403 {
				stage = 0
			}
			out.Trace = append(out.Trace, Decision{Stage: stage, Outcome: "skipped", Reason: ge.Code})
		}
	}
	return out, ge
}

func (q *query) run() *ir.GatewayError {
	if !q.table.Allows(q.AllowsModel, q.Name) {
		return denied()
	}
	q.Name = q.out.ClientModel
	if q.Name == "" {
		return ir.NewError(400, "missing_model", "model is required")
	}
	if q.Forced != nil {
		if !q.allowed(q.Forced.Provider.ID) {
			q.out.Trace = append(q.out.Trace, Decision{Target: Target{Provider: q.Forced.Provider.ID, Upstream: q.Forced.UpstreamModel}, Stage: 5, Outcome: "skipped", Reason: "caller_denied"})
			return denied()
		}
		q.out.Forced = true
		q.out.Candidates = []Candidate{*q.Forced}
	} else if q.Kind == provider.Chat {
		if q.Mode == Published {
			q.ProviderOverride = ""
		}
		if ge := q.resolve(); ge != nil {
			return ge
		}
	} else if ge := q.aux(); ge != nil {
		return ge
	}

	if q.Kind != provider.Chat {
		return nil
	}
	if q.TextChat != nil {
		var cold []*provider.Provider
		for _, c := range q.out.Candidates {
			if c.Source == "db" && q.table.byID[c.Provider.ID].State == provider.CatalogCold {
				cold = append(cold, c.Provider)
			}
		}
		q.await(cold, "cold")
		capable := false
		if !q.out.keep(4, func(c Candidate) string {
			reason := q.TextChat(c)
			capable = capable || reason != "capability"
			return reason
		}) {
			if capable {
				return ir.NewError(400, "chat_catalog_hidden", "a Nexus chat catalog rule hides every text-chat route of this model")
			}
			return ir.NewError(400, "text_chat_not_supported", "the published model has no permitted text-chat route")
		}
	}
	if q.BeforeSearch != nil {
		if ge := q.BeforeSearch(); ge != nil {
			return ge
		}
	}
	if ge := q.out.FilterSearch(q.Input, q.Protocol, q.FirstParty); ge != nil {
		return ge
	}
	Order(q.out, q.Input, q.Session, q.Dependencies, q.DryRun)
	return nil
}

func denied() *ir.GatewayError {
	ge := ir.NewError(403, "forbidden_by_key_policy", "model or provider denied by key policy")
	ge.Type = "permission_error"
	return ge
}

func (q *query) allowed(id string) bool { return q.AllowsProvider == nil || q.AllowsProvider(id) }
func (p *Plan) keep(stage int, reject func(Candidate) string) bool {
	kept := p.Candidates[:0]
	for _, c := range p.Candidates {
		if reason := reject(c); reason != "" {
			p.mark(c, stage, "skipped", reason)
		} else {
			kept = append(kept, c)
		}
	}
	p.Candidates = kept
	return len(kept) > 0
}

func (p *Plan) mark(c Candidate, stage int, outcome, reason string) {
	if p.Trace == nil {
		return
	}
	for i := range p.Trace {
		d := &p.Trace[i]
		if d.Target.Provider == c.Provider.ID && d.Target.Upstream == c.UpstreamModel && d.Outcome != "skipped" {
			// Ordering decisions supplement rather than replace eligibility and health.
			if stage > 7 {
				p.Trace = append(p.Trace, Decision{Target: d.Target, Stage: stage, Outcome: outcome, Reason: reason})
			} else {
				d.Stage, d.Outcome, d.Reason = stage, outcome, reason
			}
			return
		}
	}
}

func (q *query) targets(ts []Target, pinned bool) *ir.GatewayError {
	var healthy, missing, keys, cooling []Candidate
	// Auxiliary requests first inspect chat bindings. When none can serve
	// this kind, preserve the legacy fallback errors without spending a probe.
	compatible := q.Kind == provider.Chat
	permitted := compatible
	if !compatible {
		for _, t := range ts {
			if p := q.table.byID[t.Provider].P; p.Available() && supports(p, q.Kind) {
				compatible = true
				if q.allowed(t.Provider) {
					permitted = true
					break
				}
			}
		}
	}
	dry := q.DryRun || !compatible
	blocked := false
	for _, t := range ts {
		v := q.table.byID[t.Provider]
		p := v.P
		d := Decision{Target: t, Stage: 2, Outcome: "skipped"}
		switch {
		case p == nil:
			d.Reason = "not_registered"
		case !p.IsEnabled():
			d.Reason = "disabled"
		case !p.HasCredentials():
			d.Reason = "no_credentials"
		case p.BaseURL() == "":
			d.Stage, d.Reason = 3, "protocol_unsupported"
		case compatible && !permitted && !supports(p, q.Kind):
			d.Stage, d.Reason = 3, "kind_unsupported"
		case compatible && !q.allowed(t.Provider):
			d.Stage, d.Reason = 5, "caller_denied"
			blocked = true
		default:
			c := Candidate{Provider: p, UpstreamModel: t.Upstream, ReasoningEffort: t.Effort, Source: t.Source, Priority: t.Priority}
			d.Stage, d.Outcome, d.Reason = 7, "selected", "healthy"
			// Regular chat defers protocol rejection to the executor. Preserve the
			// candidate and expose this diagnostic without changing failover.
			if q.Kind == provider.Chat && q.Protocol != "" {
				if _, _, ok := p.TargetFor(q.Protocol); !ok {
					d.Detail = "protocol_unsupported"
				}
			}
			if pinned {
				q.out.Forced = true
				q.out.Candidates = []Candidate{c}
				d.Reason = "forced"
				q.out.Trace = append(q.out.Trace, d)
				return nil
			}
			nh, nk, nc := len(healthy), len(keys), len(cooling)
			healthy, keys, cooling = bucket(q.Cooldown, q.out, c, healthy, keys, cooling, dry)
			if len(keys) > nk {
				d.Outcome, d.Reason = "demoted", "keys_cooling"
			}
			if len(cooling) > nc {
				d.Outcome, d.Reason = "demoted", "cooling"
			}
			if len(healthy) > nh && q.Missing != nil && q.Missing(p.ID, t.Upstream) {
				c.Missing = true
				healthy, missing = healthy[:nh], append(missing, c)
				d.Outcome, d.Reason = "demoted", "model_missing"
			}
		}
		q.out.Trace = append(q.out.Trace, d)
	}
	if len(healthy)+len(missing)+len(keys) > 0 {
		q.out.Candidates = slices.Concat(healthy, missing, keys, cooling)
	} else if len(cooling) > 0 {
		probe, ok := PickCoolingProbe(q.Cooldown, cooling, dry)
		if !ok {
			for i := range q.out.Trace {
				if q.out.Trace[i].Reason == "cooling" {
					q.out.Trace[i].Outcome = "skipped"
				}
			}
			return coolingError()
		}
		q.out.mark(probe, 7, "selected", "probe")
		for i := range q.out.Trace {
			if q.out.Trace[i].Reason == "cooling" {
				q.out.Trace[i].Outcome = "skipped"
			}
		}
		q.out.Candidates = []Candidate{probe}
	} else if blocked {
		return denied()
	}
	return nil
}

func coolingError() *ir.GatewayError {
	return ir.NewError(503, "all_backends_cooling_down", "all matched backends are cooling down")
}

// searchIsOptional reports a web search that is only one of the tools on offer. Coding agents list
// it on every request, whether or not the task needs it.
func searchIsOptional(req *ir.Request) bool {
	switch req.ToolChoice.Mode {
	case "", "auto", "none":
	default:
		return false
	}
	return len(req.Tools) > 0 && !req.WebSearch.Forced && slices.Contains([]string{"openai", "anthropic"}, req.WebSearch.SourceDialect)
}

// FilterSearch keeps the candidates that can search the web when input asks for it. When none can,
// an optional search is dropped and any other is refused.
func (p *Plan) FilterSearch(input *ir.Request, proto ir.Protocol, firstParty bool) *ir.GatewayError {
	if input == nil || input.WebSearch == nil {
		return nil
	}
	supports := func(c Candidate) bool {
		return SupportsWebSearch(c, proto, input.WebSearch, firstParty, len(input.Tools) > 0)
	}
	if searchIsOptional(input) && !slices.ContainsFunc(p.Candidates, supports) {
		p.SearchDropped = true
		return nil
	}
	if !p.keep(6, func(c Candidate) string {
		if supports(c) {
			return ""
		}
		return "web_search_unsupported"
	}) {
		return ir.NewError(400, "web_search_not_supported", "no available backend for model "+p.ClientModel+" supports web search")
	}
	return nil
}
