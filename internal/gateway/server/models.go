package server

import (
	"context"
	"encoding/json"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

type aggregatedModel struct {
	ID           string
	Alias        bool
	Provider     string
	OwnedBy      string
	Native       string
	NativeGemini bool
	Details      provider.ModelInfo
}

func (s *Server) listModels(w http.ResponseWriter, r *http.Request, geminiList bool, proto ir.Protocol) ([]aggregatedModel, bool) {
	models, incomplete, discoverable := s.collectModelsForCaller(r.Context(), geminiList, clientkey.FromContext(r.Context()))
	if geminiList {
		models = slices.DeleteFunc(models, func(m aggregatedModel) bool { return len(m.geminiMethods()) == 0 })
	}
	if len(incomplete) > 0 {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Nexus-Catalog-Incomplete", strings.Join(incomplete, ","))
		if len(incomplete) == discoverable && len(models) == 0 {
			s.writeError(w, codecs.MustFor(proto), routing.CatalogUnavailable())
			return nil, false
		}
	}
	return models, true
}

func (s *Server) collectModelsForCaller(ctx context.Context, geminiList bool, caller *clientkey.Caller) ([]aggregatedModel, []string, int) {
	seen := make(map[string]aggregatedModel)
	order := make([]string, 0)
	add := func(id, ownedBy, providerID, native string, alias bool) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = aggregatedModel{ID: id, Alias: alias, OwnedBy: ownedBy, Provider: providerID, Native: native}
		order = append(order, id)
	}

	table := s.Compiler.Latest()
	cat := s.Registry.Catalog()
	var incomplete []string
	discoverable := 0
	for _, p := range s.Registry.Available() {
		if !caller.AllowsProvider(p.ID) {
			continue
		}
		if url, _ := p.ModelsListURL(); url != "" {
			discoverable++
		}
		if cat.State(p) == provider.CatalogCold {
			incomplete = append(incomplete, p.ID)
		}
	}
	for _, name := range table.Names() {
		if !table.Allows(caller.AllowsModel, name) {
			continue
		}
		entry, _ := table.Lookup(name)
		for _, target := range entry.Eligible() {
			p, ok := s.Registry.Get(target.Provider)
			if !ok || !p.Available() || !caller.AllowsProvider(p.ID) {
				continue
			}
			owned := p.ID
			if target.Source == "catalog" {
				if owner := cat.ModelDetails(p, target.Upstream).OwnedBy; owner != "" {
					owned = owner
				}
			}
			add(name, owned, p.ID, target.Upstream, entry.Origin == routing.Alias)
			break
		}
	}
	if geminiList && caller.AllowsProvider("gemini") {
		if p, ok := s.Registry.Get("gemini"); ok && p.Available() && p.Endpoints.Gemini != "" {
			for _, m := range cat.EmbeddingModels(ctx, p) {
				if e, _ := table.Lookup(m.ID); caller.AllowsModel(m.ID) && !e.Excludes[p.ID] &&
					(e.Mode != routing.Manual || e.Shared() && slices.ContainsFunc(e.Targets, func(t routing.Target) bool { return t.Provider == p.ID })) {
					add(m.ID, p.ID, p.ID, p.MapModel(m.ID), false)
				}
			}
		}
	}
	out := make([]aggregatedModel, 0, len(order))
	for _, id := range order {
		m := seen[id]
		if p, ok := s.Registry.Get(m.Provider); ok {
			m.Details = s.Registry.Catalog().ModelDetails(p, m.Native)
			m.NativeGemini = p.ID == "gemini" && p.Endpoints.Gemini != ""
		}
		out = append(out, m)
	}
	return out, incomplete, discoverable
}

// HandleOpenAIModelsList serves GET /v1/models combining routed models and discovered backend catalogs.
func (s *Server) HandleOpenAIModelsList(w http.ResponseWriter, r *http.Request) {
	models, ok := s.listModels(w, r, false, ir.ProtoOpenAIChat)
	if !ok {
		return
	}
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		row := map[string]any{
			"id":       m.ID,
			"object":   "model",
			"owned_by": m.OwnedBy,
		}
		if m.Details.Created > 0 {
			row["created"] = m.Details.Created
		}
		data = append(data, row)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   data,
	})
}

type chatDirectoryModel struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Provider    string `json:"provider"`
	Strategy    string `json:"strategy"`
	// UpstreamModel is set when the published ID is an alias of the primary backend's model.
	UpstreamModel   string        `json:"upstream_model,omitempty"`
	Vendor          string        `json:"vendor,omitempty"`
	State           string        `json:"state"` // ready | no_credit | retired
	Context         int           `json:"context,omitempty"`
	MaxOutput       int           `json:"max_output,omitempty"`
	Reasoning       bool          `json:"reasoning,omitempty"`
	InputModalities []string      `json:"input_modalities,omitempty"`
	Price           *catalogPrice `json:"price,omitempty"`
	ReleasedOn      string        `json:"released_on,omitempty"`
	// FirstPartyAPI marks models the openai-api policy accepts from this key.
	FirstPartyAPI bool `json:"first_party_api,omitempty"`
}

// chatDirectoryRow describes a published chat model by the backend its plan tries first.
func (s *Server) chatDirectoryRow(id string, plan *routing.Plan) chatDirectoryModel {
	first := plan.Candidates[0]
	row := chatDirectoryModel{
		ID: id, DisplayName: db.InferDisplayName(id),
		Provider: first.Provider.ID, Strategy: plan.Strategy,
		Vendor: provider.ModelVendor(first.UpstreamModel), State: s.modelHealth.planState(plan),
	}
	if first.UpstreamModel != id {
		row.UpstreamModel = first.UpstreamModel
	}
	details := s.Registry.Catalog().ModelDetails(first.Provider, first.UpstreamModel)
	row.InputModalities = details.InputModalities
	if details.ReleasedOn != nil {
		row.ReleasedOn = details.ReleasedOn.Date
	}
	if meta, ok := s.lookupMeta(first.Provider.ID, first.UpstreamModel); ok {
		row.Context, row.MaxOutput, row.Reasoning = meta.Context, meta.MaxOutput, meta.Reasoning
		if len(row.InputModalities) == 0 {
			row.InputModalities = meta.Inputs
		}
		if meta.HasPrice {
			row.Price = &catalogPrice{Input: meta.Input, Output: meta.Output}
		}
	}
	return row
}

// HandleTextChatModelsList lists the exact published IDs accepted by the text-chat policy.
func (s *Server) HandleTextChatModelsList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := clientkey.FromContext(ctx)
	selected := strings.TrimSpace(r.URL.Query().Get("id"))
	today := time.Now().UTC().Format(time.DateOnly)
	data := make([]chatDirectoryModel, 0)
	response := map[string]any{"object": "list", "capability": "text-chat"}
	hidden := 0
	view, err := s.chatCatalogView(ctx)
	if err != nil {
		ge := chatCatalogUnavailable()
		writeJSON(w, ge.HTTPStatus, map[string]any{"error": map[string]string{"type": ge.Type, "code": ge.Code, "message": ge.Message}})
		return
	}
	keyCaller := caller
	caller = textChatCaller(caller)
	response["policy"] = "text-chat"
	response["scope"] = "all"
	if caller.Restricted() {
		response["scope"] = "restricted"
	}
	add := func(id string) {
		req := routing.Request{Name: id, DryRun: true, AllowsModel: caller.AllowsModel, AllowsProvider: caller.AllowsProvider}
		req.Mode = routing.Published
		req.TextChat = s.textFilter(id, today, view)
		plan, ge := s.planner().Plan(ctx, req)
		if ge != nil {
			if ge.Code == "chat_catalog_hidden" {
				hidden++
			}
			return
		}
		row := s.chatDirectoryRow(id, plan)
		row.FirstPartyAPI = row.Provider == "openai" && s.acceptsFirstPartyChat(ctx, id, keyCaller)
		data = append(data, row)
	}
	if selected != "" {
		add(selected)
	} else {
		models, _, _ := s.collectModelsForCaller(ctx, false, caller)
		for _, model := range models {
			add(model.ID)
		}
	}
	sort.Slice(data, func(i, j int) bool { return data[i].ID < data[j].ID })
	response["data"] = data
	response["hidden"] = hidden
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, response)
}

// HandleAnthropicModelsList serves GET /anthropic/v1/models and GET /v1/messages models metadata.
func (s *Server) HandleAnthropicModelsList(w http.ResponseWriter, r *http.Request) {
	models, ok := s.listModels(w, r, false, ir.ProtoAnthropic)
	if !ok {
		return
	}
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		row := map[string]any{
			"type":         "model",
			"id":           m.ID,
			"display_name": db.InferDisplayName(m.ID),
		}
		if ts := m.Details.ReleasedOn.ReleaseTimestamp(); ts != "" {
			row["created_at"] = ts
		}
		data = append(data, row)
	}
	resp := map[string]any{
		"data":     data,
		"has_more": false,
	}
	if len(models) > 0 {
		resp["first_id"] = models[0].ID
		resp["last_id"] = models[len(models)-1].ID
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// HandleGeminiModelsList serves GET /v1beta/models in Google Gemini discovery format.
func (s *Server) HandleGeminiModelsList(w http.ResponseWriter, r *http.Request) {
	models, ok := s.listModels(w, r, true, ir.ProtoGemini)
	if !ok {
		return
	}
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		methods := m.geminiMethods()
		if len(methods) > 0 {
			data = append(data, map[string]any{"name": "models/" + m.ID, "baseModelId": m.ID, "displayName": db.InferDisplayName(m.ID), "supportedGenerationMethods": methods})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"models": data,
	})
}

func (m aggregatedModel) geminiMethods() []string {
	methods := []string{}
	if slices.Contains(m.Details.Operations, provider.Chat) {
		methods = append(methods, "generateContent", "streamGenerateContent")
	}
	if m.NativeGemini && m.ID == m.Native && slices.Contains(m.Details.Operations, provider.Embedding) {
		methods = append(methods, "embedContent", "batchEmbedContents")
	}
	return methods
}
