package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

type adminProviderDTO struct {
	ID             string                     `json:"id"`
	Preset         string                     `json:"preset"`
	DisplayName    string                     `json:"display_name"`
	Enabled        bool                       `json:"enabled"`
	Available      bool                       `json:"available"`
	NoKey          bool                       `json:"no_key"`
	FreeOnly       bool                       `json:"free_only,omitempty"`
	IncludeNonChat bool                       `json:"include_non_chat,omitempty"`
	KeyStrategy    string                     `json:"key_strategy"`
	KeyCount       int                        `json:"key_count"`
	MaskedKeys     []string                   `json:"masked_keys,omitempty"`
	KeyStatuses    []provider.KeyStatus       `json:"key_statuses,omitempty"`
	Prefer         string                     `json:"prefer"`
	Native         []string                   `json:"native"`
	Endpoints      provider.Endpoints         `json:"endpoints"`
	Cooldown       *router.CooldownInfo       `json:"cooldown,omitempty"`
	Stats          *ProviderMetricSnapshot    `json:"stats,omitempty"`
	ModelEntries   []provider.ModelInfo       `json:"model_entries"`
	ModelCount     int                        `json:"model_count"`
	CatalogFetched string                     `json:"catalog_fetched_at,omitempty"`
	CatalogError   string                     `json:"catalog_error,omitempty"`
	Models         []string                   `json:"models,omitempty"`
	Persisted      bool                       `json:"persisted_override,omitempty"`
	Unredacted     bool                       `json:"unredacted,omitempty"`
	ExtraBody      map[string]json.RawMessage `json:"extra_body,omitempty"`
	SystemPrompts  map[string]string          `json:"system_prompts,omitempty"`
}

type adminCandidateDTO struct {
	ID                     uint                    `json:"id,omitempty"`
	ClientModel            string                  `json:"client_model,omitempty"`
	Provider               string                  `json:"provider"`
	TargetModel            string                  `json:"target_model"`
	DefaultReasoningEffort string                  `json:"default_reasoning_effort,omitempty"`
	Reasoning              *candidateReasoningView `json:"reasoning,omitempty"`
	Priority               int                     `json:"priority"`
	Source                 string                  `json:"source"`
	MatchKind              string                  `json:"match_kind,omitempty"`
	Available              bool                    `json:"available"`
	Unregistered           bool                    `json:"unregistered,omitempty"`
	FreeOnly               bool                    `json:"free_only,omitempty"`
	Native                 []string                `json:"native,omitempty"`
	LatencyMS              int64                   `json:"latency_ms,omitempty"`
	Cooldown               *router.CooldownInfo    `json:"cooldown,omitempty"`
	// State is what a request would find: ok, keys_cooling, cooling, disabled or unregistered.
	State        string `json:"state"`
	StateDetail  string `json:"state_detail,omitempty"`
	StateSeconds int    `json:"state_seconds,omitempty"`
}

// Candidate states, worst last.
const (
	stateOK           = "ok"
	stateKeysCooling  = "keys_cooling"
	stateCooling      = "cooling"
	stateDisabled     = "disabled"
	stateUnregistered = "unregistered"
)

// Model health: ok (the first choice serves), degraded (a fallback serves, or some backends are
// unhealthy) or down (no healthy backend).
const (
	healthOK       = "ok"
	healthDegraded = "degraded"
	healthDown     = "down"
)

type adminModelViewDTO struct {
	ClientModel    string              `json:"client_model"`
	CanonicalID    string              `json:"canonical_id,omitempty"`
	Strategy       string              `json:"strategy"`
	ActiveProvider string              `json:"active_provider,omitempty"`
	ActiveModel    string              `json:"active_model,omitempty"`
	MultiBackend   bool                `json:"multi_backend,omitempty"`
	Candidates     []adminCandidateDTO `json:"candidates"`
	// Explicit is true when the model has saved routes rather than only catalog matches.
	Explicit bool `json:"explicit,omitempty"`
	// ServingIndex points into Candidates at the backend a request goes to first, or -1.
	ServingIndex int    `json:"serving_index"`
	Health       string `json:"health"`
}

type adminMatrixEntryDTO struct {
	CanonicalID    string              `json:"canonical_id"`
	DisplayName    string              `json:"display_name"`
	PrimaryModel   string              `json:"primary_model"`
	ActiveProvider string              `json:"active_provider,omitempty"`
	ActiveModel    string              `json:"active_model,omitempty"`
	Strategy       string              `json:"strategy"`
	BackendCount   int                 `json:"backend_count"`
	MultiBackend   bool                `json:"multi_backend"`
	RawIDs         []string            `json:"raw_ids,omitempty"`
	Backends       []adminCandidateDTO `json:"backends"`
}

// HandleListProviders serves GET /api/gateway/providers.
func (s *Server) HandleListProviders(w http.ResponseWriter, r *http.Request) {
	cooldowns := s.Cooldown.Snapshot()
	list := s.Registry.List()
	out := make([]adminProviderDTO, 0, len(list))

	persisted, _ := loadProviderOverrides(s.DB)
	for _, p := range list {
		dto := s.buildProviderDTO(p, cooldowns)
		dto.Persisted = !persisted[p.ID].empty()
		out = append(out, dto)
	}

	writeJSON(w, http.StatusOK, map[string]any{"providers": out})
}

func (s *Server) buildProviderDTO(p *provider.Provider, cooldowns map[string]router.CooldownInfo) adminProviderDTO {
	native := make([]string, 0, len(p.Native))
	for _, proto := range p.Native {
		native = append(native, string(proto))
	}
	dto := adminProviderDTO{
		ID:             p.ID,
		Preset:         p.Preset,
		DisplayName:    p.DisplayName,
		Enabled:        p.IsEnabled(),
		Available:      p.Available(),
		NoKey:          p.NoKey,
		FreeOnly:       p.IsFreeOnly(),
		IncludeNonChat: p.IsIncludeNonChat(),
		KeyStrategy:    p.GetKeyStrategy(),
		Prefer:         string(p.PreferredProtocol()),
		Native:         native,
		Endpoints:      p.Endpoints,
		Stats:          s.Metrics.ProviderSnapshot(p.ID),
		Unredacted:     p.IsUnredacted(),
		ExtraBody:      p.GetExtraBody(),
		SystemPrompts:  p.GetSystemPrompts(),
	}
	if p.Keys != nil {
		dto.KeyCount = p.Keys.Count()
		dto.MaskedKeys = p.Keys.MaskedKeys()
		dto.KeyStatuses = p.Keys.StatusSnapshot()
	}
	if cd, ok := cooldowns[p.ID]; ok {
		cdCopy := cd
		dto.Cooldown = &cdCopy
	}
	if s.Registry.Catalog() != nil {
		catModels, fetchedAt, lastErr := s.Registry.Catalog().ModelEntries(p)
		dto.ModelEntries = catModels
		dto.ModelCount = len(catModels)
		if !fetchedAt.IsZero() {
			dto.CatalogFetched = fetchedAt.UTC().Format(time.RFC3339)
		}
		dto.CatalogError = lastErr
		for _, cm := range catModels {
			dto.Models = append(dto.Models, cm.ID)
		}
	}
	return dto
}

// HandleUpdateProvider serves PATCH /api/gateway/providers/{id} to update runtime
// provider flags (enabled, free_only, include_non_chat, prefer), append an API key,
// clear cooldowns, and refresh the catalog when filtering or credentials changed.
func (s *Server) HandleUpdateProvider(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "id")))
	p, ok := s.Registry.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown provider: " + id})
		return
	}

	var body struct {
		Enabled        *bool   `json:"enabled"`
		FreeOnly       *bool   `json:"free_only"`
		IncludeNonChat *bool   `json:"include_non_chat"`
		Prefer         *string `json:"prefer"`
		KeyStrategy    *string `json:"key_strategy"`
		AddAPIKey      string  `json:"add_api_key"`
		RemoveAPIKey   string  `json:"remove_api_key"`
		ClearCooldown  bool    `json:"clear_cooldown"`
		Refresh        bool    `json:"refresh"`
		Unredacted     *bool   `json:"unredacted"`
		// extra_body / system_prompts replace the whole map; null or {} clears it
		ExtraBody     json.RawMessage `json:"extra_body"`
		SystemPrompts json.RawMessage `json:"system_prompts"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON: " + err.Error()})
		return
	}

	var preferProto *ir.Protocol
	if body.Prefer != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*body.Prefer))
		if trimmed != "" {
			pr := ir.Protocol(trimmed)
			switch pr {
			case ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic, ir.ProtoGemini:
				preferProto = &pr
			default:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported prefer protocol: " + *body.Prefer})
				return
			}
		}
	}

	if body.KeyStrategy != nil {
		ks := strings.ToLower(strings.TrimSpace(*body.KeyStrategy))
		switch ks {
		case "sticky", "round-robin", "round_robin", "roundrobin", "rr", "":
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported key_strategy: " + *body.KeyStrategy})
			return
		}
	}

	var extraBody *map[string]json.RawMessage
	if len(body.ExtraBody) > 0 {
		m := map[string]json.RawMessage{}
		if string(body.ExtraBody) != "null" {
			if err := json.Unmarshal(body.ExtraBody, &m); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "extra_body must be an object: " + err.Error()})
				return
			}
		}
		extraBody = &m
	}
	var systemPrompts *map[string]string
	if len(body.SystemPrompts) > 0 {
		m := map[string]string{}
		if string(body.SystemPrompts) != "null" {
			if err := json.Unmarshal(body.SystemPrompts, &m); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "system_prompts must map model patterns to text: " + err.Error()})
				return
			}
		}
		systemPrompts = &m
	}

	removedRawKey := ""
	if rm := strings.TrimSpace(body.RemoveAPIKey); rm != "" && p.Keys != nil {
		removedRawKey, _ = p.Keys.FindByMasked(rm)
	}

	catalogAffected, err := s.Registry.Catalog().ApplyProviderPatch(p, provider.RuntimePatchOptions{
		Enabled:        body.Enabled,
		FreeOnly:       body.FreeOnly,
		IncludeNonChat: body.IncludeNonChat,
		Prefer:         preferProto,
		KeyStrategy:    body.KeyStrategy,
		AddAPIKey:      body.AddAPIKey,
		RemoveAPIKey:   body.RemoveAPIKey,
		Unredacted:     body.Unredacted,
		ExtraBody:      extraBody,
		SystemPrompts:  systemPrompts,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	persistErr := s.persistProviderPatch(p.ID, providerPatch{
		Enabled:        body.Enabled,
		FreeOnly:       body.FreeOnly,
		IncludeNonChat: body.IncludeNonChat,
		Prefer:         preferProto,
		KeyStrategy:    body.KeyStrategy,
		AddedKey:       body.AddAPIKey,
		RemovedKey:     removedRawKey,
		Unredacted:     body.Unredacted,
		ExtraBody:      p.GetExtraBodyIf(extraBody != nil),
		SystemPrompts:  p.GetSystemPromptsIf(systemPrompts != nil),
	})
	if persistErr != nil {
		log.Printf("⚠️ Failed to persist runtime overrides for provider %s: %v", p.ID, persistErr)
	}

	if body.ClearCooldown || (body.Enabled != nil && *body.Enabled) || strings.TrimSpace(body.AddAPIKey) != "" {
		s.Cooldown.Clear(p.ID)
		if p.Keys != nil {
			p.Keys.ClearCooldowns()
		}
	}
	if (catalogAffected || body.Refresh) && p.Available() && s.Registry.Catalog() != nil {
		_, _ = s.Registry.Catalog().RefreshNow(r.Context(), p, "config")
	}

	dto := s.buildProviderDTO(p, s.Cooldown.Snapshot())
	dto.Persisted = persistErr == nil && s.hasPersistedOverride(p.ID)
	resp := map[string]any{"provider": dto}
	if persistErr != nil {
		resp["persist_error"] = persistErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// HandleGatewayStats serves GET /api/gateway/stats.
func (s *Server) HandleGatewayStats(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Metrics.Snapshot())
}

// HandleResetGatewayStats serves POST /api/gateway/stats/reset.
func (s *Server) HandleResetGatewayStats(w http.ResponseWriter, _ *http.Request) {
	s.Metrics.Reset()
	writeJSON(w, http.StatusOK, s.Metrics.Snapshot())
}

// HandleRefreshProvider serves POST /api/gateway/providers/{id}/refresh.
func (s *Server) HandleRefreshProvider(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "id")))
	p, ok := s.Registry.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown provider: " + id})
		return
	}
	if !p.Available() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider is disabled or has no credentials configured"})
		return
	}

	_, err := s.Registry.Catalog().RefreshNow(r.Context(), p, "admin")
	catModels, _, _ := s.Registry.Catalog().ModelEntries(p)
	ids := make([]string, 0, len(catModels))
	for _, m := range catModels {
		ids = append(ids, m.ID)
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"provider":      id,
			"error":         err.Error(),
			"models":        ids,
			"model_entries": catModels,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"provider":      id,
		"model_count":   len(ids),
		"models":        ids,
		"model_entries": catModels,
	})
}

// HandleListGatewayModels serves GET /api/gateway/models.
func (s *Server) HandleListGatewayModels(w http.ResponseWriter, r *http.Request) {
	if qModel := strings.TrimSpace(r.URL.Query().Get("model")); qModel != "" {
		view := s.buildModelView(r, qModel)
		writeJSON(w, http.StatusOK, view)
		return
	}

	grouped := db.GetAllModelRouting()
	cooldowns := s.Cooldown.Snapshot()

	modelSet := make(map[string]bool, len(grouped))
	for model, routing := range grouped {
		if len(routing.Candidates) > 0 {
			modelSet[model] = true
		}
	}
	for _, p := range s.Registry.Available() {
		catModels, _, _ := s.Registry.Catalog().Snapshot(p.ID)
		for _, m := range catModels {
			modelSet[m.ID] = true
		}
	}

	names := make([]string, 0, len(modelSet))
	for name := range modelSet {
		names = append(names, name)
	}
	sort.Strings(names)

	views := make([]adminModelViewDTO, 0, len(names))
	for _, name := range names {
		views = append(views, s.buildModelViewWithData(name, grouped[name], cooldowns))
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": views})
}

// HandleGetGatewayModel serves GET /api/gateway/models/{client}.
func (s *Server) HandleGetGatewayModel(w http.ResponseWriter, r *http.Request) {
	client := resolveClientModelParam(r, "")
	if client == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "client model is required"})
		return
	}
	view := s.buildModelView(r, client)
	writeJSON(w, http.StatusOK, view)
}

// HandleSelectModelBackend serves POST /api/gateway/models/{client}/select and POST /api/gateway/select.
func (s *Server) HandleSelectModelBackend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientModel   string `json:"client_model"`
		Provider      string `json:"provider"`
		TargetModel   string `json:"target_model"`
		Strategy      string `json:"strategy"`
		ClearCooldown *bool  `json:"clear_cooldown"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON: " + err.Error()})
		return
	}
	client := resolveClientModelParam(r, body.ClientModel)
	provID := strings.ToLower(strings.TrimSpace(body.Provider))
	if client == "" || provID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "client_model and provider are required"})
		return
	}

	p, ok := s.Registry.Get(provID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown provider: " + provID})
		return
	}
	if !p.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "provider unavailable: " + provID})
		return
	}
	if body.Strategy != "" && !models.ValidStrategy(body.Strategy) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid routing strategy"})
		return
	}

	if err := db.SelectModelProvider(s.DB, client, provID, body.TargetModel, body.Strategy); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if body.ClearCooldown == nil || *body.ClearCooldown {
		s.Cooldown.Clear(provID)
		if p.Keys != nil {
			p.Keys.ClearCooldowns()
		}
	}

	writeJSON(w, http.StatusOK, s.buildModelView(r, client))
}

// HandleSetModelPolicy serves PUT /api/gateway/models/{client}/policy and PUT /api/gateway/policy.
func (s *Server) HandleSetModelPolicy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientModel string `json:"client_model"`
		Strategy    string `json:"strategy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON: " + err.Error()})
		return
	}
	client := resolveClientModelParam(r, body.ClientModel)
	if client == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "client_model is required"})
		return
	}
	if err := db.SetModelPolicy(s.DB, client, body.Strategy); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildModelView(r, client))
}

// HandleReorderCandidates serves PUT /api/gateway/candidates/order with {client_model, ids}:
// the model's saved routes in the order requests should try them.
func (s *Server) HandleReorderCandidates(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientModel string `json:"client_model"`
		IDs         []uint `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON: " + err.Error()})
		return
	}
	client := resolveClientModelParam(r, body.ClientModel)
	if client == "" || len(body.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "client_model and ids are required"})
		return
	}
	if err := db.ReorderModelRoutes(s.DB, client, body.IDs); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, db.ErrRouteOrderMismatch) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildModelView(r, client))
}

// HandleDeleteAlias serves DELETE /api/gateway/alias?model=: removes the model's saved routes and
// policy, leaving the name to catalog discovery.
func (s *Server) HandleDeleteAlias(w http.ResponseWriter, r *http.Request) {
	client := resolveClientModelParam(r, "")
	if client == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model is required"})
		return
	}
	removed, err := db.DeleteModelAlias(s.DB, client)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"client_model": client, "deleted": removed})
}

// HandleCleanupRoutes serves POST /api/gateway/routes/cleanup: deletes saved routes that point at
// providers no longer registered.
func (s *Server) HandleCleanupRoutes(w http.ResponseWriter, _ *http.Request) {
	stale, err := db.DeleteRoutesWithoutProvider(s.DB, s.Registry.Has)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	removed := make([]map[string]string, 0, len(stale))
	for _, rt := range stale {
		removed = append(removed, map[string]string{
			"client_model": rt.ClientModel, "provider": rt.TargetProvider, "target_model": rt.TargetModel,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": len(stale), "routes": removed})
}

// HandleClearCooldown serves POST /api/gateway/cooldown/clear.
func (s *Server) HandleClearCooldown(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider string `json:"provider"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	provID := strings.ToLower(strings.TrimSpace(body.Provider))
	s.Cooldown.Clear(provID)
	if s.Registry != nil {
		if provID != "" {
			if p, ok := s.Registry.Get(provID); ok && p.Keys != nil {
				p.Keys.ClearCooldowns()
			}
		} else {
			for _, p := range s.Registry.List() {
				if p.Keys != nil {
					p.Keys.ClearCooldowns()
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cleared":   provID,
		"cooldowns": s.Cooldown.Snapshot(),
	})
}

// HandleSyncModelFailover serves POST /api/gateway/models/{client}/failover to materialize
// all discovered supporting backends for a model into priority-ordered failover DB routes.
func (s *Server) HandleSyncModelFailover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientModel string   `json:"client_model"`
		Strategy    string   `json:"strategy"`
		Providers   []string `json:"providers"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON"})
		return
	}
	client := resolveClientModelParam(r, body.ClientModel)
	if client == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "client_model is required"})
		return
	}

	strategy := strings.TrimSpace(body.Strategy)
	if strategy == "" {
		strategy = models.StrategyFailover
	}
	if !models.ValidStrategy(strategy) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid routing strategy"})
		return
	}
	allowed := make(map[string]bool, len(body.Providers))
	for _, id := range body.Providers {
		p, ok := s.Registry.Get(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown provider: " + id})
			return
		}
		if !p.Available() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "provider unavailable: " + p.ID})
			return
		}
		allowed[p.ID] = true
	}
	var additions []models.ModelRoute
	matched := make(map[string]bool)
	for _, c := range s.buildModelView(r, client).Candidates {
		if !c.Available || (len(allowed) > 0 && !allowed[c.Provider]) {
			continue
		}
		matched[c.Provider] = true
		if c.Source == "catalog" {
			additions = append(additions, models.ModelRoute{ClientModel: client, TargetProvider: c.Provider, TargetModel: c.TargetModel, IsActive: true})
		}
	}
	for _, id := range body.Providers {
		if !matched[db.NormalizeProvider(id)] {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "provider has no binding or catalog match for model: " + id})
			return
		}
	}
	if err := db.SyncModelFailover(s.DB, client, strategy, additions); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, s.buildModelView(r, client))
}

// HandleModelsMatrix serves GET /api/gateway/models/matrix, grouping models across providers
// by CanonicalModelID so callers and /ui can immediately list all backends supporting a given model.
func (s *Server) HandleModelsMatrix(w http.ResponseWriter, r *http.Request) {
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if query == "" {
		query = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("model")))
	}
	multiOnly := strings.EqualFold(r.URL.Query().Get("multi_only"), "true") || r.URL.Query().Get("multi_only") == "1"

	groupedRoutes := db.GetAllModelRouting()
	cooldowns := s.Cooldown.Snapshot()

	type matrixAcc struct {
		canonID   string
		primary   string
		rawSet    map[string]bool
		providers map[string]bool
		targets   map[[2]string]bool
		backends  []adminCandidateDTO
	}
	groups := make(map[string]*matrixAcc)
	getOrCreate := func(rawID string) *matrixAcc {
		canon := provider.CanonicalModelID(rawID)
		if canon == "" {
			canon = strings.ToLower(strings.TrimSpace(rawID))
		}
		acc := groups[canon]
		if acc == nil {
			acc = &matrixAcc{
				canonID:   canon,
				rawSet:    make(map[string]bool),
				providers: make(map[string]bool),
				targets:   make(map[[2]string]bool),
			}
			groups[canon] = acc
		}
		if rawID != "" {
			acc.rawSet[rawID] = true
		}
		return acc
	}

	// 1. Seed explicit DB routes (highest priority).
	dbModelNames := make([]string, 0, len(groupedRoutes))
	for k := range groupedRoutes {
		dbModelNames = append(dbModelNames, k)
	}
	sort.Strings(dbModelNames)
	for _, clientName := range dbModelNames {
		for _, rt := range groupedRoutes[clientName].Candidates {
			provID := db.NormalizeProvider(rt.TargetProvider)
			p, ok := s.Registry.Get(provID)
			if !ok || !p.Available() {
				continue
			}
			acc := getOrCreate(clientName)
			if acc.primary == "" {
				acc.primary = clientName
			}
			target := [2]string{provID, rt.TargetModel}
			if !acc.targets[target] {
				acc.targets[target] = true
				acc.providers[provID] = true
				acc.backends = append(acc.backends, s.makeRouteCandidateDTO(rt, cooldowns))
			}
		}
	}

	// 2. Merge available provider catalogs under CanonicalModelID.
	if s.Registry != nil && s.Registry.Catalog() != nil {
		for _, p := range s.Registry.Available() {
			catModels, _, _ := s.Registry.Catalog().Snapshot(p.ID)
			for _, m := range catModels {
				acc := getOrCreate(m.ID)
				if acc.providers[p.ID] {
					continue
				}
				matchKind := "canonical"
				if m.ID == acc.canonID {
					matchKind = "exact"
				}
				dto := s.makeCandidateDTO(0, p.ID, p.MapModel(m.ID), 100, "catalog", matchKind, "", cooldowns)
				acc.providers[p.ID] = true
				acc.backends = append(acc.backends, dto)
			}
		}
	}

	entries := make([]adminMatrixEntryDTO, 0, len(groups))
	multiCount := 0
	for _, acc := range groups {
		backendCount := len(acc.providers)
		multi := backendCount >= 2
		if multi {
			multiCount++
		}
		if multiOnly && !multi {
			continue
		}

		raws := make([]string, 0, len(acc.rawSet))
		for raw := range acc.rawSet {
			raws = append(raws, raw)
		}
		sort.Strings(raws)

		primary := acc.primary
		if primary == "" {
			if multi {
				primary = acc.canonID
			} else if len(raws) > 0 {
				primary = raws[0]
			} else {
				primary = acc.canonID
			}
		}

		routing := groupedRoutes[primary]
		strategy := routing.Strategy
		if strategy == "" {
			strategy = models.StrategyFailover
		}
		activeProv, activeModel := s.activeBackend(routing.Candidates, strategy, acc.backends, cooldowns)

		if query != "" && !matrixEntryMatchesQuery(acc.canonID, primary, raws, acc.backends, query) {
			continue
		}

		entries = append(entries, adminMatrixEntryDTO{
			CanonicalID:    acc.canonID,
			DisplayName:    db.InferDisplayName(primary),
			PrimaryModel:   primary,
			ActiveProvider: activeProv,
			ActiveModel:    activeModel,
			Strategy:       strategy,
			BackendCount:   backendCount,
			MultiBackend:   multi,
			RawIDs:         raws,
			Backends:       acc.backends,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].BackendCount != entries[j].BackendCount {
			return entries[i].BackendCount > entries[j].BackendCount
		}
		return entries[i].CanonicalID < entries[j].CanonicalID
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"models":      entries,
		"total":       len(entries),
		"multi_count": multiCount,
	})
}

func matrixEntryMatchesQuery(canonID, primary string, raws []string, backends []adminCandidateDTO, q string) bool {
	if strings.Contains(strings.ToLower(canonID), q) || strings.Contains(strings.ToLower(primary), q) {
		return true
	}
	for _, r := range raws {
		if strings.Contains(strings.ToLower(r), q) {
			return true
		}
	}
	for _, b := range backends {
		if strings.Contains(strings.ToLower(b.Provider), q) || strings.Contains(strings.ToLower(b.TargetModel), q) {
			return true
		}
	}
	return false
}

func (s *Server) makeCandidateDTO(id uint, provID, targetModel string, priority int, source, matchKind, reasoningEffort string, cooldowns map[string]router.CooldownInfo) adminCandidateDTO {
	dto := adminCandidateDTO{
		ID:          id,
		Provider:    provID,
		TargetModel: targetModel,
		Priority:    priority,
		Source:      source,
		MatchKind:   matchKind,
	}
	if p, ok := s.Registry.Get(provID); ok {
		dto.Available = p.Available()
		if family := openAIReasoningFamily(p, targetModel); family != "" {
			inherited := s.familyEffort(family)
			dto.DefaultReasoningEffort = inherited
			if id != 0 {
				dto.Reasoning = &candidateReasoningView{Effort: reasoningEffort, InheritedEffort: inherited, Options: effortOptions(family)}
				if reasoningEffort != "" {
					dto.DefaultReasoningEffort = reasoningEffort
				}
			}
		}
		dto.FreeOnly = p.IsFreeOnly()
		dto.Native = make([]string, 0, len(p.Native))
		for _, proto := range p.Native {
			dto.Native = append(dto.Native, string(proto))
		}
	} else {
		dto.Unregistered = true
	}
	if snap := s.Metrics.ProviderSnapshot(provID); snap != nil && snap.EWMALatencyMS > 0 {
		dto.LatencyMS = snap.EWMALatencyMS
	}
	if cd, ok := cooldowns[provID]; ok {
		cdCopy := cd
		dto.Cooldown = &cdCopy
	}
	p, _ := s.Registry.Get(provID)
	dto.State, dto.StateDetail, dto.StateSeconds = candidateState(p, dto.Cooldown)
	return dto
}

// candidateState says what a request sent to p would find right now, in the router's terms.
func candidateState(p *provider.Provider, cd *router.CooldownInfo) (state, detail string, seconds int) {
	switch {
	case p == nil:
		return stateUnregistered, "", 0
	case !p.IsEnabled():
		return stateDisabled, "off", 0
	case !p.Available():
		return stateDisabled, "no_credentials", 0
	case cd != nil:
		return stateCooling, cd.Reason, cd.RemainingS
	case router.KeysCooling(p):
		for _, k := range p.Keys.StatusSnapshot() {
			if seconds == 0 || (k.CooldownSeconds > 0 && k.CooldownSeconds < seconds) {
				seconds = k.CooldownSeconds
			}
			if detail == "" && k.LastStatus != 0 {
				detail = fmt.Sprintf("HTTP %d", k.LastStatus)
				if k.LastError != "" {
					detail += ": " + k.LastError
				}
			}
		}
		return stateKeysCooling, detail, seconds
	}
	return stateOK, "", 0
}

func (s *Server) makeRouteCandidateDTO(rt models.ModelRoute, cooldowns map[string]router.CooldownInfo) adminCandidateDTO {
	candidate := s.makeCandidateDTO(rt.ID, rt.TargetProvider, rt.TargetModel, rt.Priority, "db", "db", rt.ReasoningEffort, cooldowns)
	candidate.ClientModel = rt.ClientModel
	return candidate
}

func (s *Server) buildModelView(_ *http.Request, client string) adminModelViewDTO {
	routing := db.GetModelRouting(client)
	cooldowns := s.Cooldown.Snapshot()
	return s.buildModelViewWithData(client, routing, cooldowns)
}

func (s *Server) buildModelViewWithData(client string, routing db.ModelRouting, cooldowns map[string]router.CooldownInfo) adminModelViewDTO {
	strategy := routing.Strategy
	if strategy == "" {
		strategy = models.StrategyFailover
	}
	view := adminModelViewDTO{
		ClientModel: client,
		CanonicalID: provider.CanonicalModelID(client),
		Strategy:    strategy,
		Candidates:  make([]adminCandidateDTO, 0),
	}

	availableProviders := make(map[string]bool)
	seenProv := make(map[string]bool)
	for _, rt := range routing.Candidates {
		seenProv[rt.TargetProvider] = true
		dto := s.makeRouteCandidateDTO(rt, cooldowns)
		if dto.Available {
			availableProviders[dto.Provider] = true
		}
		view.Candidates = append(view.Candidates, dto)
	}

	// Surface exact and canonical catalog-discovered providers not already explicitly configured in DB routes.
	for _, p := range s.Registry.Available() {
		if seenProv[p.ID] || s.Registry.Catalog() == nil {
			continue
		}
		upstreamID, ok := s.Registry.Catalog().SnapshotCanonicalMatch(p.ID, client)
		if !ok {
			continue
		}
		matchKind := "canonical"
		if upstreamID == client {
			matchKind = "exact"
		}
		dto := s.makeCandidateDTO(0, p.ID, p.MapModel(upstreamID), 100, "catalog", matchKind, "", cooldowns)
		availableProviders[dto.Provider] = true
		view.Candidates = append(view.Candidates, dto)
	}

	view.MultiBackend = len(availableProviders) >= 2
	view.Explicit = len(routing.Candidates) > 0
	view.ServingIndex, view.Health = s.servingHealth(routing.Candidates, strategy, view.Candidates)
	if view.ServingIndex >= 0 {
		view.ActiveProvider = view.Candidates[view.ServingIndex].Provider
		view.ActiveModel = view.Candidates[view.ServingIndex].TargetModel
	}
	return view
}

// servingHealth mirrors Router.resolve over a model view's candidates (saved routes first, in
// order, then catalog matches) and returns where a request goes first and the model's health.
func (s *Server) servingHealth(routes []models.ModelRoute, strategy string, candidates []adminCandidateDTO) (int, string) {
	eligible, useCatalog := s.Router.ConfiguredRoutes(routes, strategy)
	var set []int
	if !useCatalog {
		for i := range eligible {
			set = append(set, i)
		}
	} else {
		var exact, canonical []int
		for i := len(routes); i < len(candidates); i++ {
			if candidates[i].MatchKind == "exact" {
				exact = append(exact, i)
			} else {
				canonical = append(canonical, i)
			}
		}
		set = canonical
		if len(exact) > 0 {
			set = exact // the router never falls through from exact matches to canonical ones
		}
	}
	if len(set) == 0 {
		return -1, healthDown
	}

	if strategy == models.StrategyPinned {
		first := candidates[set[0]]
		switch first.State {
		case stateOK:
			return set[0], healthOK
		case stateKeysCooling, stateCooling:
			return set[0], healthDown // pinned still sends requests there, and they will fail
		}
		return -1, healthDown
	}

	serving, healthy := -1, 0
	for _, i := range set {
		if candidates[i].State == stateOK {
			if serving < 0 {
				serving = i
			}
			healthy++
		}
	}
	if serving < 0 {
		for _, i := range set {
			if candidates[i].State == stateKeysCooling {
				return i, healthDown // tried as a last resort; expect the same failure
			}
		}
		return -1, healthDown
	}
	switch strategy {
	case models.StrategyRotate, models.StrategyUsage, models.StrategyFastest:
		if healthy < len(set) {
			return serving, healthDegraded
		}
		return serving, healthOK
	}
	if serving != set[0] {
		return serving, healthDegraded
	}
	return serving, healthOK
}

// activeBackend follows configured priority and pinned semantics using cached catalog candidates.
func (s *Server) activeBackend(routes []models.ModelRoute, strategy string, candidates []adminCandidateDTO, cooldowns map[string]router.CooldownInfo) (providerID, targetModel string) {
	eligible, useCatalog := s.Router.ConfiguredRoutes(routes, strategy)
	for _, rt := range eligible {
		p, ok := s.Registry.Get(rt.TargetProvider)
		if !ok || !p.Available() {
			continue
		}
		if _, cooling := cooldowns[p.ID]; (!cooling && !router.KeysCooling(p)) || strategy == models.StrategyPinned {
			return p.ID, rt.TargetModel
		}
	}
	if useCatalog {
		for _, c := range candidates {
			if c.State == stateOK {
				return c.Provider, c.TargetModel
			}
		}
	}
	return "", ""
}

func resolveClientModelParam(r *http.Request, bodyVal string) string {
	if v := strings.TrimSpace(bodyVal); v != "" {
		return v
	}
	if v := strings.TrimSpace(r.URL.Query().Get("model")); v != "" {
		return v
	}
	raw := chi.URLParam(r, "client")
	if raw == "" {
		raw = chi.URLParam(r, "*")
	}
	if unescaped, err := url.PathUnescape(raw); err == nil {
		raw = unescaped
	}
	return strings.TrimSpace(raw)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
