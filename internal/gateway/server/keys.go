package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
)

// HandleClientKeyModels lists suggested model IDs for ordinary agent requests.
// Start with the same names and grants as /v1/models. The wider text-chat
// policy is specific to that endpoint and cannot grant an agent access.
func (s *Server) HandleClientKeyModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	row, err := clientkey.Get(s.DB.WithContext(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	type suggestion struct {
		ID    string `json:"id"`
		Alias bool   `json:"alias,omitempty"`
		Chat  string `json:"chat"`
	}
	out := []suggestion{}
	incomplete := false
	if !row.Disabled {
		models, cold, _ := s.collectModelsForCaller(r.Context(), false, clientkey.ToCaller(*row))
		incomplete = len(cold) > 0
		today := time.Now().UTC().Format(time.DateOnly)
		for _, m := range models {
			p, ok := s.Registry.Get(m.Provider)
			if !ok {
				continue
			}
			if chat := chatSupport(p, m.Details, today); chat != "unsupported" {
				out = append(out, suggestion{ID: m.ID, Alias: m.Alias, Chat: chat})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out, "disabled": row.Disabled, "incomplete": incomplete})
}

type adminClientKeyDTO struct {
	ID               uint               `json:"id"`
	Name             string             `json:"name"`
	MaskedKey        string             `json:"masked_key"`
	Legacy           bool               `json:"legacy,omitempty"`
	Disabled         bool               `json:"disabled"`
	Restricted       bool               `json:"restricted"`
	AllowedProviders []string           `json:"allowed_providers"`
	AllowedModels    []string           `json:"allowed_models"`
	FullChatCatalog  bool               `json:"full_chat_catalog"`
	Probe            bool               `json:"probe"`
	CreatedAt        string             `json:"created_at,omitempty"`
	LastUsedAt       string             `json:"last_used_at,omitempty"`
	Stats            *KeyMetricSnapshot `json:"stats,omitempty"`
	Usage            *keyUsage          `json:"usage,omitempty"`
}

// keyUsage is a client key's traffic over the last seven days, read from the usage ledger so it
// survives restarts (Stats are in-memory counters since the process started).
type keyUsage struct {
	Calls  int64 `json:"calls_7d"`
	Errors int64 `json:"errors_7d"`
	Tokens int64 `json:"tokens_7d"`
	lastTS int64
}

const keyUsageWindow = 7 * 24 * time.Hour

// recentKeyUsage groups the last seven days of ledger rows by caller name.
func (s *Server) recentKeyUsage(now time.Time) map[string]*keyUsage {
	out := map[string]*keyUsage{}
	if s.DB == nil || !s.DB.Migrator().HasTable(&models.UsageRecord{}) {
		return out
	}
	if s.Ledger != nil {
		s.Ledger.Flush()
	}
	var rows []struct {
		CallerName string
		Calls      int64
		Errors     int64
		Tokens     int64
		LastTS     int64
	}
	s.DB.Model(&models.UsageRecord{}).
		Select(`caller_name, COUNT(*) AS calls, SUM(CASE WHEN status >= 400 OR error != '' THEN 1 ELSE 0 END) AS errors,
			SUM(input_tokens + output_tokens) AS tokens, MAX(ts) AS last_ts`).
		Where("ts >= ? AND caller_name != ''", now.Add(-keyUsageWindow).UnixMilli()).
		Group("caller_name").Scan(&rows)
	for _, r := range rows {
		out[r.CallerName] = &keyUsage{Calls: r.Calls, Errors: r.Errors, Tokens: r.Tokens, lastTS: r.LastTS}
	}
	return out
}

// lastLedgerCall returns when caller last appears anywhere in the ledger (zero if never).
func (s *Server) lastLedgerCall(caller string) time.Time {
	if s.DB == nil || !s.DB.Migrator().HasTable(&models.UsageRecord{}) {
		return time.Time{}
	}
	var rec models.UsageRecord
	if err := s.DB.Select("ts").Where("caller_name = ?", caller).Order("ts DESC").Limit(1).Find(&rec).Error; err != nil || rec.TS == 0 {
		return time.Time{}
	}
	return time.UnixMilli(rec.TS)
}

// withUsage attaches seven-day ledger usage to dto and fills last_used_at from the ledger when
// the key row has none (the legacy key has no row; last_used_at writes are also throttled).
func (s *Server) withUsage(dto adminClientKeyDTO, all map[string]*keyUsage) adminClientKeyDTO {
	u := all[dto.Name]
	if u == nil {
		u = &keyUsage{}
	}
	dto.Usage = u
	var last time.Time
	if u.lastTS > 0 {
		last = time.UnixMilli(u.lastTS)
	} else if dto.LastUsedAt == "" {
		last = s.lastLedgerCall(dto.Name)
	}
	if !last.IsZero() {
		if prev, err := time.Parse(time.RFC3339, dto.LastUsedAt); err != nil || last.After(prev) {
			dto.LastUsedAt = last.UTC().Format(time.RFC3339)
		}
	}
	return dto
}

// clientKeyRequest is the body of POST and PATCH /api/gateway/keys. On PATCH, omitted (or null)
// fields stay unchanged and an empty array clears that allowlist.
type clientKeyRequest struct {
	Name             *string   `json:"name"`
	AllowedProviders *[]string `json:"allowed_providers"`
	AllowedModels    *[]string `json:"allowed_models"`
	FullChatCatalog  *bool     `json:"full_chat_catalog"`
	Probe            *bool     `json:"probe"`
	Disabled         *bool     `json:"disabled"`
}

func (s *Server) clientKeyDTO(row models.ClientKey) adminClientKeyDTO {
	caller := clientkey.ToCaller(row)
	dto := adminClientKeyDTO{
		ID:               row.ID,
		Name:             row.Name,
		MaskedKey:        row.KeyHint,
		Disabled:         row.Disabled,
		Restricted:       caller.Restricted(),
		AllowedProviders: nonNil(caller.AllowedProviders),
		AllowedModels:    nonNil(caller.AllowedModels),
		FullChatCatalog:  caller.FullChatCatalog,
		Probe:            row.Probe,
		CreatedAt:        row.CreatedAt.UTC().Format(time.RFC3339),
		Stats:            s.Metrics.KeySnapshot(row.Name),
	}
	if row.LastUsedAt != nil {
		dto.LastUsedAt = row.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return dto
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (s *Server) validateAllowedProviders(ids []string) error {
	for _, id := range clientkey.NormalizeProviders(ids) {
		if s.Registry != nil && s.Registry.Has(id) {
			continue
		}
		return fmt.Errorf("unknown provider %q in allowed_providers", id)
	}
	return nil
}

func isLegacyKeyRef(ref string) bool {
	ref = strings.TrimSpace(ref)
	return ref == "0" || strings.EqualFold(ref, clientkey.LegacyName)
}

// HandleListClientKeys serves GET /api/gateway/keys: every client key (masked, never the secret)
// plus the read-only legacy key, each with in-memory counters and seven days of ledger usage.
func (s *Server) HandleListClientKeys(w http.ResponseWriter, _ *http.Request) {
	out := make([]adminClientKeyDTO, 0)
	usageByCaller := s.recentKeyUsage(time.Now())
	if legacy := db.GetAPIKey(s.DB); legacy != "" {
		out = append(out, s.withUsage(adminClientKeyDTO{
			Name:             clientkey.LegacyName,
			MaskedKey:        clientkey.Mask(legacy),
			Legacy:           true,
			AllowedProviders: []string{},
			AllowedModels:    []string{},
			Stats:            s.Metrics.KeySnapshot(clientkey.LegacyName),
		}, usageByCaller))
	}
	rows, err := clientkey.List(s.DB)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	for _, row := range rows {
		out = append(out, s.withUsage(s.clientKeyDTO(row), usageByCaller))
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": out})
}

// HandleCreateClientKey serves POST /api/gateway/keys. The plaintext key is returned only here.
func (s *Server) HandleCreateClientKey(w http.ResponseWriter, r *http.Request) {
	var body clientKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON: " + err.Error()})
		return
	}
	spec := clientkey.Spec{}
	if body.Name != nil {
		spec.Name = strings.TrimSpace(*body.Name)
	}
	if body.AllowedProviders != nil {
		spec.AllowedProviders = *body.AllowedProviders
	}
	if body.AllowedModels != nil {
		spec.AllowedModels = *body.AllowedModels
	}
	if body.FullChatCatalog != nil {
		spec.FullChatCatalog = *body.FullChatCatalog
	}
	if body.Probe != nil {
		spec.Probe = *body.Probe
	}
	if err := s.validateAllowedProviders(spec.AllowedProviders); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	row, plaintext, err := clientkey.Create(s.DB, spec)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, clientkey.ErrDuplicateName) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	if body.Disabled != nil && *body.Disabled {
		if updated, err := clientkey.Update(s.DB, row.ID, clientkey.Patch{Disabled: body.Disabled}); err == nil {
			row = updated
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"key":     s.clientKeyDTO(*row),
		"api_key": plaintext,
		"note":    "store this key now; only its hash is kept and it cannot be shown again",
	})
}

// HandleUpdateClientKey serves PATCH /api/gateway/keys/{id} ({id} is the numeric id or the name).
func (s *Server) HandleUpdateClientKey(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "id")
	if isLegacyKeyRef(ref) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the legacy key is unrestricted; manage it via /api/config/apikey"})
		return
	}
	row, err := clientkey.Get(s.DB, ref)
	if err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	var body clientKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON: " + err.Error()})
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != row.Name {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "renaming a key is not supported; create a new key instead"})
		return
	}
	if body.AllowedProviders != nil {
		if err := s.validateAllowedProviders(*body.AllowedProviders); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	updated, err := clientkey.Update(s.DB, row.ID, clientkey.Patch{
		AllowedProviders: body.AllowedProviders,
		AllowedModels:    body.AllowedModels,
		FullChatCatalog:  body.FullChatCatalog,
		Probe:            body.Probe,
		Disabled:         body.Disabled,
	})
	if err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.clientKeyDTO(*updated))
}

// HandleRotateClientKey serves POST /api/gateway/keys/{id}/rotate: issue a new secret for the key
// while keeping its name, permissions and history. The old secret stops working at once and the
// new one is returned only in this response.
func (s *Server) HandleRotateClientKey(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "id")
	if isLegacyKeyRef(ref) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rotate the legacy key via /api/config/apikey/regenerate"})
		return
	}
	row, err := clientkey.Get(s.DB, ref)
	if err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	updated, plaintext, err := clientkey.Rotate(s.DB, row.ID)
	if err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"key":     s.clientKeyDTO(*updated),
		"api_key": plaintext,
		"note":    "the previous key no longer works; store this one now, it cannot be shown again",
	})
}

// HandleDeleteClientKey serves DELETE /api/gateway/keys/{id}; the key stops working immediately.
func (s *Server) HandleDeleteClientKey(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "id")
	if isLegacyKeyRef(ref) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "delete the legacy key via DELETE /api/config/apikey"})
		return
	}
	row, err := clientkey.Get(s.DB, ref)
	if err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	if err := clientkey.Delete(s.DB, row.ID); err != nil {
		writeClientKeyLookupError(w, err)
		return
	}
	// A later key that reuses the name must not inherit this key's spend caps.
	if res := s.DB.Where("subject = ?", "caller:"+row.Name).Delete(&models.SpendCap{}); res.Error == nil && res.RowsAffected > 0 {
		s.loadCaps()
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": row.Name, "id": row.ID})
}

func writeClientKeyLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, clientkey.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}
