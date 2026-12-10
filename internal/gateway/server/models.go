package server

import (
	"context"
	"encoding/json"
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
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

type aggregatedModel struct {
	ID           string
	Provider     string
	OwnedBy      string
	Native       string
	NativeGemini bool
	Details      provider.ModelInfo
}

func (s *Server) listModels(w http.ResponseWriter, r *http.Request, geminiList bool, proto ir.Protocol) ([]aggregatedModel, bool) {
	models, incomplete, discoverable := s.collectModelsForCaller(r.Context(), geminiList, clientkey.FromContext(r.Context()), 5*time.Second)
	if geminiList {
		models = slices.DeleteFunc(models, func(m aggregatedModel) bool { return len(m.geminiMethods()) == 0 })
	}
	if len(incomplete) > 0 {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Nexus-Catalog-Incomplete", strings.Join(incomplete, ","))
		if len(incomplete) == discoverable && len(models) == 0 {
			s.writeError(w, codecs.MustFor(proto), router.CatalogUnavailable())
			return nil, false
		}
	}
	return models, true
}

func (s *Server) collectModelsForCaller(ctx context.Context, geminiList bool, caller *clientkey.Caller, wait time.Duration) ([]aggregatedModel, []string, int) {
	seen := make(map[string]aggregatedModel)
	order := make([]string, 0)
	add := func(id, ownedBy, providerID, native string) {
		if id == "" || !caller.AllowsModel(id) {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = aggregatedModel{ID: id, OwnedBy: ownedBy, Provider: providerID, Native: native}
		order = append(order, id)
	}

	// Publish aliases with at least one available target permitted for this caller.
	routingByModel := db.GetAllModelRouting()
	routedNames := make([]string, 0, len(routingByModel))
	for name, routing := range routingByModel {
		if len(routing.Candidates) > 0 {
			routedNames = append(routedNames, name)
		}
	}
	sort.Strings(routedNames)
	bound := make(map[string]bool)
	for _, name := range routedNames {
		routing := routingByModel[name]
		routes, useCatalog := s.Router.ConfiguredRoutes(routing.Candidates, routing.Strategy)
		bound[name] = !useCatalog
		for _, route := range routes {
			p, ok := s.Registry.Get(route.TargetProvider)
			if ok && p.Available() && caller.AllowsProvider(p.ID) {
				native := route.TargetModel
				if native == "" {
					native = p.MapModel(name)
				}
				add(name, p.ID, p.ID, native)
				break
			}
		}
	}

	var incomplete []string
	discoverable := 0
	if s.Registry != nil && s.Registry.Catalog() != nil {
		cat := s.Registry.Catalog()
		var allowed, cold []*provider.Provider
		for _, p := range s.Registry.Available() {
			if !caller.AllowsProvider(p.ID) {
				continue
			}
			allowed = append(allowed, p)
			if cat.State(p) == provider.CatalogCold {
				cold = append(cold, p)
			}
			if url, _ := p.ModelsListURL(); url != "" {
				discoverable++
			}
			if wait > 0 {
				cat.RefreshStale(p)
			}
		}
		cat.Await(ctx, cold, "listing", wait)
		for _, p := range allowed {
			if !p.Available() {
				continue
			}
			if cat.State(p) == provider.CatalogCold {
				incomplete = append(incomplete, p.ID)
			}
			models, _, _ := cat.Snapshot(p.ID)
			if geminiList && p.ID == "gemini" && p.Endpoints.Gemini != "" {
				models = append(models, cat.EmbeddingModels(ctx, p)...)
			}
			for _, m := range models {
				if bound[m.ID] {
					continue
				}
				owned := m.OwnedBy
				if owned == "" {
					owned = p.ID
				}
				add(m.ID, owned, p.ID, p.MapModel(m.ID))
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
}

// HandleChatModelsList lists caller-visible models that can serve streamed text chat.
// The default provider is resolved by the same router and caller policy as inference.
func (s *Server) HandleChatModelsList(w http.ResponseWriter, r *http.Request) {
	s.writeChatModelDirectory(w, r, false)
}

// HandleTextChatModelsList lists the exact published IDs accepted by the text-chat policy.
func (s *Server) HandleTextChatModelsList(w http.ResponseWriter, r *http.Request) {
	s.writeChatModelDirectory(w, r, true)
}

func (s *Server) writeChatModelDirectory(w http.ResponseWriter, r *http.Request, policy bool) {
	ctx := r.Context()
	caller := clientkey.FromContext(ctx)
	selected := strings.TrimSpace(r.URL.Query().Get("id"))
	today := time.Now().UTC().Format(time.DateOnly)
	data := make([]chatDirectoryModel, 0)
	response := map[string]any{"object": "list", "capability": "text-chat"}
	var view *chatCatalogView
	hidden := 0
	if policy {
		var err error
		if view, err = s.chatCatalogView(ctx); err != nil {
			ge := chatCatalogUnavailable()
			writeJSON(w, ge.HTTPStatus, map[string]any{"error": map[string]string{"type": ge.Type, "code": ge.Code, "message": ge.Message}})
			return
		}
		caller = textChatCaller(caller)
		response["policy"] = "text-chat"
		response["scope"] = "all"
		if caller.Restricted() {
			response["scope"] = "restricted"
		}
	}
	add := func(id string) {
		if policy {
			plan, ge := s.resolveTextChat(ctx, id, caller, today, view, router.Scope{DryRun: true})
			if ge == nil {
				data = append(data, chatDirectoryModel{id, db.InferDisplayName(id), plan.Candidates[0].Provider.ID, plan.Strategy})
			} else if ge.Code == "chat_catalog_hidden" {
				hidden++
			}
			return
		}
		plan, ge := s.Router.ResolveScoped(ctx, id, "", router.Scope{AllowProvider: caller.AllowsProvider, DryRun: true})
		if ge != nil || applyCallerPolicy(caller, plan) != nil || len(plan.Candidates) == 0 {
			return
		}
		// Legacy clients use ordinary inference, which may use any eligible failover candidate.
		if slices.ContainsFunc(plan.Candidates, func(candidate router.Candidate) bool {
			return !s.supportsTextChat(candidate, today)
		}) {
			return
		}
		data = append(data, chatDirectoryModel{
			ID: id, DisplayName: db.InferDisplayName(id),
			Provider: plan.Candidates[0].Provider.ID, Strategy: plan.Strategy,
		})
	}
	if policy && selected != "" {
		add(selected)
	} else {
		models, _, _ := s.collectModelsForCaller(ctx, false, caller, 5*time.Second)
		for _, model := range models {
			if selected == "" || model.ID == selected {
				add(model.ID)
			}
		}
	}
	sort.Slice(data, func(i, j int) bool { return data[i].ID < data[j].ID })
	response["data"] = data
	if policy {
		// Published models that a chat catalog rule removes; the ordinary chat directory has no rules.
		response["hidden"] = hidden
	}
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
