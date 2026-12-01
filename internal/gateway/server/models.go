package server

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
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

func (s *Server) collectModels(ctx context.Context, geminiList bool) []aggregatedModel {
	return s.collectModelsForCaller(ctx, geminiList, clientkey.FromContext(ctx))
}

func (s *Server) collectModelsForCaller(ctx context.Context, geminiList bool, caller *clientkey.Caller) []aggregatedModel {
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

	// 2. Merge live/cached models discovered from enabled credentialed gateway providers concurrently.
	if s.Registry != nil && s.Registry.Catalog() != nil {
		refreshCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		providers := s.Registry.Available()
		perProvider := make([][]provider.ModelInfo, len(providers))
		var wg sync.WaitGroup
		for i, p := range providers {
			if !caller.AllowsProvider(p.ID) {
				continue
			}
			wg.Add(1)
			go func(idx int, prov *provider.Provider) {
				defer wg.Done()
				cat := s.Registry.Catalog()
				perProvider[idx] = cat.EnsureFresh(refreshCtx, prov)
				if geminiList && prov.ID == "gemini" && prov.Endpoints.Gemini != "" {
					perProvider[idx] = append(perProvider[idx], cat.EmbeddingModels(refreshCtx, prov)...)
				}
			}(i, p)
		}
		wg.Wait()
		for i, p := range providers {
			if !p.Available() {
				continue
			}
			for _, m := range perProvider[i] {
				owned := m.OwnedBy
				if owned == "" {
					owned = p.ID
				}
				if !bound[m.ID] {
					add(m.ID, owned, p.ID, p.MapModel(m.ID))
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
	return out
}

// HandleOpenAIModelsList serves GET /v1/models combining routed models and discovered backend catalogs.
func (s *Server) HandleOpenAIModelsList(w http.ResponseWriter, r *http.Request) {
	models := s.collectModels(r.Context(), false)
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
			plan, ge := s.resolveTextChat(ctx, id, caller, today, view)
			if ge == nil {
				data = append(data, chatDirectoryModel{id, db.InferDisplayName(id), plan.Candidates[0].Provider.ID, plan.Strategy})
			} else if ge.Code == "chat_catalog_hidden" {
				hidden++
			}
			return
		}
		plan, ge := s.Router.Resolve(ctx, id, "")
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
		for _, model := range s.collectModelsForCaller(ctx, false, caller) {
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
	models := s.collectModels(r.Context(), false)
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
	models := s.collectModels(r.Context(), true)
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
