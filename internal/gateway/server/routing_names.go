package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"gorm.io/gorm"
)

type nameMember struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"reasoning_effort"`
}
type nameConfig struct {
	Strategy  string       `json:"strategy"`
	Discovery *string      `json:"discovery"`
	Members   []nameMember `json:"members"`
	Excludes  []string     `json:"excludes"`
}

func configOf(cfg db.ModelRouting) nameConfig {
	out := nameConfig{cfg.Strategy, cfg.Discovery, []nameMember{}, slices.Sorted(maps.Keys(cfg.Excludes))}
	if out.Excludes == nil {
		out.Excludes = []string{}
	}
	for _, m := range cfg.Members {
		out.Members = append(out.Members, nameMember{m.TargetProvider, m.TargetModel, m.ReasoningEffort})
	}
	return out
}

func (s *Server) validateName(in nameConfig) (*db.ModelRouting, error) {
	if !models.ValidStrategy(in.Strategy) {
		return nil, errors.New("invalid strategy")
	}
	if in.Discovery != nil && *in.Discovery != routing.Auto && *in.Discovery != routing.Manual {
		return nil, errors.New("invalid discovery")
	}
	cfg := &db.ModelRouting{Strategy: in.Strategy, Discovery: in.Discovery, Excludes: map[string]bool{}}
	seen := map[[2]string]bool{}
	for i, m := range in.Members {
		id, model := db.NormalizeProvider(m.Provider), strings.TrimSpace(m.Model)
		p, ok := s.Registry.Get(id)
		if !ok || model == "" {
			return nil, fmt.Errorf("member %d requires a registered provider and model", i)
		}
		pair := [2]string{id, model}
		if seen[pair] {
			return nil, errors.New("duplicate member")
		}
		seen[pair] = true
		if m.Effort != "" {
			family := openAIReasoningFamily(p, model)
			if family == "" || !slices.Contains(effortOptions(family), m.Effort) {
				return nil, fmt.Errorf("invalid reasoning_effort for member %d", i)
			}
		}
		cfg.Members = append(cfg.Members, models.ModelRoute{TargetProvider: id, TargetModel: model, ReasoningEffort: m.Effort})
	}
	for _, raw := range in.Excludes {
		id := db.NormalizeProvider(raw)
		if slices.ContainsFunc(cfg.Members, func(m models.ModelRoute) bool { return m.TargetProvider == id }) {
			return nil, errors.New("member provider cannot also be excluded")
		}
		if !s.Registry.Has(id) || cfg.Excludes[id] {
			return nil, errors.New("unknown or duplicate exclusion")
		}
		cfg.Excludes[id] = true
	}
	return cfg, nil
}

func (s *Server) nameProblem(e routing.Entry) string {
	for id := range e.Excludes {
		if !s.Registry.Has(id) {
			return "stale_bindings"
		}
	}
	switch {
	case len(e.Stale) > 0 || e.Origin == routing.StaleFallback:
		return "stale_bindings"
	case e.Mode == routing.Manual && len(e.Targets) == 0:
		return "empty_manual"
	case len(e.Targets) == 0 && len(e.Excludes) > 0:
		return "excluded"
	}
	for _, t := range e.Eligible() {
		if p, ok := s.Registry.Get(t.Provider); ok && p.Available() {
			return ""
		}
	}
	return "unavailable"
}

type nameSummary struct {
	Name      string          `json:"name"`
	Mode      string          `json:"mode"`
	Explicit  bool            `json:"explicit"`
	Strategy  string          `json:"strategy"`
	Origin    routing.Origin  `json:"origin"`
	Targets   int             `json:"targets"`
	Preferred *routing.Target `json:"preferred"`
	Problem   string          `json:"problem"`
	Providers []string        `json:"providers"`
	// Spellings are the names backends list a shared model under.
	Spellings []string `json:"spellings,omitempty"`
}

func (s *Server) HandleRoutingNames(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	view, q := query.Get("view"), strings.ToLower(strings.TrimSpace(query.Get("q")))
	if !slices.Contains([]string{"", "all", "aliases", "auto", "multi", "problems"}, view) {
		routingError(w, 400, "invalid view")
		return
	}
	table := s.Compiler.Latest()
	out := []nameSummary{}
	for _, name := range table.AllNames() {
		e, _ := table.Lookup(name)
		providers := []string{}
		for _, target := range e.Targets {
			if !slices.Contains(providers, target.Provider) {
				providers = append(providers, target.Provider)
			}
		}
		matches := func(value string) bool { return strings.Contains(strings.ToLower(value), q) }
		if !matches(name) && !slices.ContainsFunc(providers, matches) {
			continue
		}
		switch view {
		case "":
			if e.Origin == routing.Discovered {
				continue
			}
		case "aliases":
			if e.Mode != routing.Manual || e.Shared() {
				continue
			}
		case "auto":
			if e.Mode != routing.Auto && !e.Shared() || e.Origin == routing.Discovered {
				continue
			}
		case "multi":
			if len(e.Targets) < 2 {
				continue
			}
		}
		problem := s.nameProblem(e)
		if view == "problems" && problem == "" {
			continue
		}
		summary := nameSummary{name, e.Mode, e.Explicit, e.Strategy, e.Origin, len(e.Targets), nil, problem, providers, e.Spellings}
		if len(e.Targets) > 0 {
			summary.Preferred = &e.Targets[0]
		}
		out = append(out, summary)
	}
	writeJSON(w, 200, map[string]any{"names": out})
}

func routingError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func decodeRouting(w http.ResponseWriter, r *http.Request, body any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(body) != nil || decoder.Decode(new(any)) != io.EOF {
		routingError(w, 400, "invalid JSON document")
		return false
	}
	return true
}

func (s *Server) HandleRoutingName(w http.ResponseWriter, r *http.Request) {
	// URL.Path is decoded exactly once, including encoded slashes.
	_, name, ok := strings.Cut(r.URL.Path, "/routing/names/")
	if !ok || strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) {
		routingError(w, 400, "invalid name")
		return
	}
	if s.DB == nil {
		routingError(w, 503, "routing database unavailable")
		return
	}
	database := s.DB.WithContext(r.Context())
	doc := s.Compiler.Latest().Doc(name)
	if r.Method != http.MethodGet {
		match := r.Header.Get("If-Match")
		if match == "" {
			routingError(w, 428, "If-Match required")
			return
		}
		if len(match) != 18 || match[0] != '"' || match[17] != '"' {
			routingError(w, 412, "invalid revision")
			return
		}
		var cfg *db.ModelRouting
		if r.Method == http.MethodPut {
			var input nameConfig
			if !decodeRouting(w, r, &input) {
				return
			}
			var err error
			cfg, err = s.validateName(input)
			if err != nil {
				routingError(w, 422, err.Error())
				return
			}
		}
		s.routingDocs.Lock()
		defer s.routingDocs.Unlock()
		err := db.ReplaceRoutingName(database, doc, match[1:17], cfg)
		if errors.Is(err, db.ErrRoutingRevision) {
			routingError(w, 412, err.Error())
			return
		}
		if err != nil {
			routingError(w, 500, "could not save routing document")
			return
		}
		table := s.Compiler.Latest()
		saved, _ := table.Lookup(name)
		s.routing.affinity.release(func(model string) bool {
			e, ok := table.Lookup(model)
			return model == name || ok && e.Name == saved.Name
		})
		if r.Method == http.MethodDelete {
			w.WriteHeader(204)
			return
		}
	} else {
		s.routingDocs.RLock()
		defer s.routingDocs.RUnlock()
	}
	var rev string
	err := database.Transaction(func(tx *gorm.DB) error {
		var err error
		rev, err = db.RoutingRevision(tx, doc)
		return err
	})
	if err != nil {
		routingError(w, 500, "could not read routing document")
		return
	}
	w.Header().Set("ETag", `"`+rev+`"`)
	table := s.Compiler.Latest()
	entry, found := table.Lookup(name)
	if !found {
		writeJSON(w, 404, map[string]string{"error": "model_not_found", "rev": rev})
		return
	}
	out := s.dryPlan(r, routing.Request{Name: name})
	out["similar"], out["problem"] = table.Similar(entry), s.nameProblem(entry)
	options := map[string]map[string][]string{}
	for _, target := range entry.Targets {
		if p, ok := s.Registry.Get(target.Provider); ok {
			if family := openAIReasoningFamily(p, target.Upstream); family != "" {
				if options[p.ID] == nil {
					options[p.ID] = map[string][]string{}
				}
				options[p.ID][target.Upstream] = effortOptions(family)
			}
		}
	}
	out["effort_options"] = options
	out["rev"], out["config"], out["entry"] = rev, configOf(table.Bindings(name)), entry
	writeJSON(w, 200, out)
}
