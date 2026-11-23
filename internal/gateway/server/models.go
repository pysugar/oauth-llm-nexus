package server

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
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
	seen := make(map[string]aggregatedModel)
	order := make([]string, 0)
	caller := clientkey.FromContext(ctx)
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
