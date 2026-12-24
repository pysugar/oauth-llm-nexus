package server

import (
	"cmp"
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/usage"
)

const (
	issueWindow   = 24 * time.Hour
	issueFailures = 3   // failures of one kind before they are worth attention
	issueCapShare = 0.8 // of a spend cap
)

// issue is one thing on the overview that asks for attention. Kind says which fields it has:
//
//	failures  a backend keeps answering Status: Requests, Recovered, Models
//	cooling   a backend is passed over: Detail, Seconds
//	keys      every key of a backend was refused: Detail, Seconds
//	catalog   a backend's model list cannot be read: Detail
//	route     the routing name Name cannot work as saved: Problem, Target
//	lost      translation left out content: Requests, Losses
//	cap       a spend cap is nearly or fully used: Cap
type issue struct {
	Kind      string          `json:"kind"`
	Level     string          `json:"level"` // err: requests fail because of it; warn: they may, or did
	Provider  string          `json:"provider,omitempty"`
	Status    int             `json:"status,omitempty"`
	Requests  int64           `json:"requests,omitempty"`
	Recovered int64           `json:"recovered,omitempty"`
	Models    []failingModel  `json:"models,omitempty"`
	Detail    string          `json:"detail,omitempty"`
	Seconds   int             `json:"seconds,omitempty"`
	Name      string          `json:"name,omitempty"`
	Problem   string          `json:"problem,omitempty"`
	Target    *routing.Target `json:"target,omitempty"`
	Losses    []usage.Loss    `json:"losses,omitempty"`
	Cap       *capView        `json:"cap,omitempty"`
}

type failingModel struct {
	usage.Failure
	Listed   bool   `json:"listed,omitempty"`    // clients see it, so it can be hidden from them
	Replace  string `json:"replace,omitempty"`   // the model of the same backend its error names instead
	NoAccess bool   `json:"no_access,omitempty"` // the error does not tell a model that is gone from one the account may not use
}

// lasting tells the answers that stay the same until someone changes something.
func lasting(status int) bool {
	return status == http.StatusPaymentRequired || status == http.StatusNotFound || status == http.StatusGone
}

// issues applies the overview's rules to the last day and to the current state, worst first.
func (s *Server) issues(ctx context.Context) ([]issue, error) {
	failures, losses, err := usage.ListTrouble(s.DB, usage.Filter{From: time.Now().Add(-issueWindow)})
	if err != nil {
		return nil, err
	}
	out := s.backendIssues()
	failing, err := s.failureIssues(ctx, failures)
	if err != nil {
		return nil, err
	}
	out = append(out, failing...)
	out = append(out, s.routeIssues()...)
	if len(losses) > 0 {
		is := issue{Kind: "lost", Level: "warn", Losses: losses}
		for _, l := range losses {
			is.Requests += l.Requests
		}
		out = append(out, is)
	}
	for _, c := range s.capViews() {
		share := 0.0
		if c.USD > 0 {
			share = c.SpentUSD / c.USD
		}
		if c.Tokens > 0 {
			share = max(share, float64(c.SpentTokens)/float64(c.Tokens))
		}
		if share >= issueCapShare {
			is := issue{Kind: "cap", Level: "warn", Cap: &c}
			if share >= 1 {
				is.Level = "err"
			}
			out = append(out, is)
		}
	}
	slices.SortStableFunc(out, func(a, b issue) int { return strings.Compare(a.Level, b.Level) })
	return out, nil
}

// backendIssues lists the configured backends that cannot take a request right now.
func (s *Server) backendIssues() []issue {
	var out []issue
	cooldowns := s.Cooldown.Snapshot()
	catalogs := map[string]provider.CatalogStats{}
	for _, c := range s.Registry.Catalog().Stats() {
		catalogs[c.Provider] = c
	}
	for _, p := range s.Registry.List() {
		if !p.Available() {
			continue
		}
		if cd, ok := cooldowns[p.ID]; ok {
			out = append(out, issue{Kind: "cooling", Level: "warn", Provider: p.ID, Detail: cd.Reason, Seconds: cd.RemainingS})
		} else if state, detail, seconds := candidateState(p, nil); state == stateKeysCooling {
			out = append(out, issue{Kind: "keys", Level: "err", Provider: p.ID, Detail: detail, Seconds: seconds})
		}
		if c := catalogs[p.ID]; c.Discoverable && c.State == provider.CatalogUnavailable {
			out = append(out, issue{Kind: "catalog", Level: "warn", Provider: p.ID, Detail: c.LastError})
		}
	}
	return out
}

// failureIssues puts the failures of a backend with one status together, because one cause often
// hits many of its models a few times each. It leaves out what has been dealt with: a lasting answer
// the model no longer gives, a model the chat catalog hides, a target its routing name no longer has.
// Hiding a model does not settle an alias that still goes to it.
func (s *Server) failureIssues(ctx context.Context, failures []usage.Failure) ([]issue, error) {
	if len(failures) == 0 {
		return nil, nil
	}
	view, err := s.chatCatalogView(ctx)
	if err != nil {
		return nil, err
	}
	listed, _ := s.catalogIndex()
	table := s.Compiler.Latest()
	broken := map[catalogKey]bool{} // models that would fail as a replacement too
	for _, f := range failures {
		if lasting(f.Status) && !f.Working {
			broken[catalogKey{f.Provider, f.Model}] = true
		}
	}
	type group struct {
		provider string
		status   int
	}
	at := map[group]int{}
	var out []issue
	for _, f := range failures {
		hidden := view.exclude(f.ClientModel, routing.Candidate{Provider: &provider.Provider{ID: f.Provider}, UpstreamModel: f.Model}).Reason != ""
		e, _ := table.Lookup(f.ClientModel)
		if lasting(f.Status) && (f.Working || hidden && e.Origin != routing.Alias) || rerouted(table, f) {
			continue
		}
		row := failingModel{Failure: f, Listed: listed[catalogKey{f.Provider, f.Model}] != nil && !hidden}
		if f.Status == http.StatusGone || f.Status == http.StatusNotFound {
			row.NoAccess = noAccess.MatchString(f.Error)
			if v, ok := table.Provider(f.Provider); ok {
				if id := namedReplacement(f.Error, v); id != f.Model && !broken[catalogKey{f.Provider, id}] {
					row.Replace = id
				}
			}
		}
		g := group{f.Provider, f.Status}
		i, ok := at[g]
		if !ok {
			i = len(out)
			at[g] = i
			out = append(out, issue{Kind: "failures", Level: "warn", Provider: f.Provider, Status: f.Status})
		}
		out[i].Requests += f.Requests
		out[i].Recovered += f.Recovered
		out[i].Models = append(out[i].Models, row)
		if !f.Working && f.Requests > 0 {
			out[i].Level = "err"
		}
	}
	return slices.DeleteFunc(out, func(is issue) bool { return is.Requests+is.Recovered < issueFailures }), nil
}

// rerouted tells whether the saved routing of the name clients used no longer goes to the backend
// model that failed.
func rerouted(table *routing.Table, f usage.Failure) bool {
	e, ok := table.Lookup(f.ClientModel)
	if !ok || e.Origin != routing.Alias && e.Origin != routing.Mixed || f.Provider == "" {
		return false
	}
	return !slices.ContainsFunc(e.Targets, func(t routing.Target) bool { return t.Provider == f.Provider && t.Upstream == f.Model })
}

// noAccess matches a refusal that names the account. NVIDIA sends the same one for a model it took down.
var noAccess = regexp.MustCompile(`(?i)\bnot found for account\b|\b(account|project|organization)\b.*\bdoes not have access\b`)

var replacementHint = regexp.MustCompile("(?i)\\b(?:try|use|to|with|by|is)\\s+(?:the\\s+)?[`'\"]?([a-z0-9][a-z0-9._:/@-]*[a-z0-9])")

// namedReplacement finds the model of v an error about a retired one points to ("Try glm-5.3-flash.").
func namedReplacement(message string, v provider.RoutingView) string {
	for _, m := range replacementHint.FindAllStringSubmatch(message, -1) {
		if id, exact, ok := v.MatchInventory(m[1]); ok && exact {
			return id
		}
	}
	return ""
}

// routeIssues lists the saved routing names that have nowhere to go, or a target its backend no
// longer lists.
func (s *Server) routeIssues() []issue {
	var out []issue
	table := s.Compiler.Latest()
	today := time.Now().UTC().Format(time.DateOnly)
	discovered := map[string]bool{} // backends whose own model list is known
	for _, c := range s.Registry.Catalog().Stats() {
		discovered[c.Provider] = c.Discoverable && !c.FetchedAt.IsZero()
	}
	for _, name := range table.AllNames() {
		e, _ := table.Lookup(name)
		if e.Origin == routing.Discovered {
			continue
		}
		if problem := s.nameProblem(e); problem != "" {
			out = append(out, issue{Kind: "route", Level: "err", Name: name, Problem: problem})
			continue
		}
		for i, t := range e.Eligible() {
			v, ok := table.Provider(t.Provider)
			if !ok || t.Source != "db" || !v.P.Available() || !discovered[t.Provider] {
				continue
			}
			problem := ""
			if _, _, ok := v.MatchInventory(t.Upstream); !ok {
				problem = "unlisted_target"
			} else if s.Registry.Catalog().ModelDetails(v.P, t.Upstream).StatusOn(today) == "retired" {
				problem = "retired_target"
			}
			if problem != "" {
				is := issue{Kind: "route", Level: "warn", Name: name, Problem: problem, Target: &t}
				if i == 0 {
					is.Level = "err"
				}
				out = append(out, is)
			}
		}
	}
	return out
}

// overviewBackend is a backend that is set up, with its use in the overview's time range.
type overviewBackend struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	Seconds  int    `json:"seconds,omitempty"`
	Requests int64  `json:"requests"`
	Errors   int64  `json:"errors"`
	TTFTP50  int64  `json:"ttft_p50_ms,omitempty"`
}

// HandleOverview serves GET /api/gateway/overview?from=&tz=: what needs attention, the days since
// from (a week by default), the models that cost most and how each configured backend did.
func (s *Server) HandleOverview(w http.ResponseWriter, r *http.Request) {
	f, ok := s.requestFilter(w, r)
	if !ok {
		return
	}
	if f.From.IsZero() {
		f.From = time.Now().Add(-7 * 24 * time.Hour)
	}
	query := usage.Query{Filter: usage.Filter{From: f.From}}
	if tz := r.URL.Query().Get("tz"); tz != "" {
		zone, err := time.LoadLocation(tz)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown time zone " + tz})
			return
		}
		query.Zone = zone
	}
	var err error
	sums := map[string]usage.Summary{}
	for _, group := range []string{"day", "model", "provider"} {
		query.GroupBy = group
		if sums[group], err = usage.Summarize(s.DB, query, s.priceUsage); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	issues, err := s.issues(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	used := map[string]usage.Row{}
	for _, row := range sums["provider"].Rows {
		used[row.Key] = row
	}
	backends, off := []overviewBackend{}, []overviewBackend{}
	cooldowns := s.Cooldown.Snapshot()
	for _, p := range s.Registry.List() {
		row := overviewBackend{ID: p.ID, Name: cmp.Or(p.DisplayName, p.ID), Requests: used[p.ID].Requests, Errors: used[p.ID].Errors, TTFTP50: used[p.ID].TTFTP50}
		var cooling *router.CooldownInfo
		if cd, ok := cooldowns[p.ID]; ok {
			cooling = &cd
		}
		var detail string
		if row.State, detail, row.Seconds = candidateState(p, cooling); row.State == stateDisabled {
			row.State = detail // off or no_credentials
			off = append(off, row)
			continue
		}
		backends = append(backends, row)
	}
	models := sums["model"].Rows
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"issues": append([]issue{}, issues...), "days": sums["day"],
		"models": models[:min(5, len(models))], "backends": backends, "off": off})
}
