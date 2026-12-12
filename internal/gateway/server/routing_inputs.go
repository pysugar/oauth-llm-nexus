package server

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// Only these fields may cross the diagnostic boundary. Never marshal a
// Provider, a catalog slot, or a database row.
type routingInputs struct {
	Providers []inputProvider   `json:"providers"`
	Bindings  []inputBinding    `json:"bindings"`
	Policies  map[string]string `json:"policies"`
}
type inputProvider struct {
	ID             string                `json:"id"`
	State          provider.CatalogState `json:"state"`
	Available      bool                  `json:"available"`
	NoChat         bool                  `json:"no_chat"`
	IncludeNonChat bool                  `json:"include_non_chat"`
	Embedding      bool                  `json:"embedding"`
	Rerank         bool                  `json:"rerank"`
	Models         []inputModel          `json:"models"`
	Aliases        map[string]string     `json:"aliases,omitempty"`
}
type inputModel struct {
	ID         string               `json:"id"`
	Kind       provider.ModelKind   `json:"kind"`
	Operations []provider.ModelKind `json:"operations,omitempty"`
}
type inputBinding struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Upstream string `json:"upstream"`
	Effort   string `json:"reasoning_effort,omitempty"`
	Priority int    `json:"priority"`
}

func (s *Server) HandleRoutingInputs(w http.ResponseWriter, r *http.Request) {
	views, _ := s.Registry.RoutingViews()
	out := routingInputs{Policies: map[string]string{}}
	for _, v := range views {
		p := v.P
		row := inputProvider{ID: p.ID, State: v.State, Available: p.Available(), NoChat: p.NoChat, IncludeNonChat: p.IsIncludeNonChat(), Embedding: p.SupportsEmbeddings(), Rerank: p.SupportsRerank(), Aliases: p.ModelAliases}
		for _, m := range v.Inventory() {
			row.Models = append(row.Models, inputModel{m.ID, m.Kind, m.Operations})
		}
		out.Providers = append(out.Providers, row)
	}
	routes, _ := db.RoutingSnapshot()
	for name, cfg := range routes {
		out.Policies[name] = cfg.Strategy
		for _, b := range cfg.Candidates {
			out.Bindings = append(out.Bindings, inputBinding{b.ID, name, b.TargetProvider, b.TargetModel, b.ReasoningEffort, b.Priority})
		}
	}
	slices.SortFunc(out.Bindings, func(a, b inputBinding) int { return int(a.ID) - int(b.ID) })
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
