package server

import (
	"encoding/json"
	"errors"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const familyEffortPrefix = "gateway.reasoning."

var openAIModelFamily = regexp.MustCompile(`^gpt-[0-9]+(?:\.[0-9]+)*-(luna|terra|sol|astra)(?:-[0-9]{4}-[0-9]{2}-[0-9]{2})?$`)

var initialEfforts = map[string]string{"luna": "xhigh", "terra": "medium", "sol": "high", "astra": "xhigh"}

type familyEfforts struct {
	mu     sync.RWMutex
	values map[string]string
}

func effortOptions(family string) []string {
	options := []string{"upstream"}
	if family == "luna" || family == "terra" {
		options = append(options, "none")
	}
	return append(options, "low", "medium", "high", "xhigh", "max")
}

func (s *Server) loadFamilyEfforts() {
	s.efforts.values = make(map[string]string)
	if s.DB == nil {
		return
	}
	var rows []models.Config
	if err := s.DB.Where("key LIKE ?", familyEffortPrefix+"%").Find(&rows).Error; err != nil {
		log.Printf("Cannot load reasoning defaults: %v", err)
		return
	}
	for _, row := range rows {
		family := strings.TrimPrefix(row.Key, familyEffortPrefix)
		if _, known := initialEfforts[family]; known && slices.Contains(effortOptions(family), row.Value) {
			s.efforts.values[family] = row.Value
		}
	}
}

func (s *Server) familyEffort(family string) string {
	s.efforts.mu.RLock()
	defer s.efforts.mu.RUnlock()
	if effort, ok := s.efforts.values[family]; ok {
		return effort
	}
	return initialEfforts[family]
}

type familyEffortView struct {
	Family  string   `json:"family"`
	Effort  string   `json:"effort"`
	Options []string `json:"options"`
}

type candidateReasoningView struct {
	Effort          string   `json:"effort"`
	InheritedEffort string   `json:"inherited_effort"`
	Options         []string `json:"options"`
}

func (s *Server) HandleGetFamilyEfforts(w http.ResponseWriter, _ *http.Request) {
	var out []familyEffortView
	for _, family := range []string{"luna", "terra", "sol", "astra"} {
		out = append(out, familyEffortView{family, s.familyEffort(family), effortOptions(family)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"families": out})
}

func (s *Server) HandlePutFamilyEffort(w http.ResponseWriter, r *http.Request) {
	family := chi.URLParam(r, "family")
	if _, known := initialEfforts[family]; !known {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown OpenAI model family"})
		return
	}
	var update struct {
		Effort string `json:"effort"`
	}
	options := effortOptions(family)
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&update); err != nil || !slices.Contains(options, update.Effort) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid reasoning effort for " + family, "options": options})
		return
	}
	if s.DB == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "settings database unavailable"})
		return
	}
	// Serialize persistence and publication so concurrent saves take effect in commit order.
	s.efforts.mu.Lock()
	row := models.Config{Key: familyEffortPrefix + family, Value: update.Effort}
	err := s.DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&row).Error
	if err == nil {
		s.efforts.values[family] = update.Effort
	}
	s.efforts.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not save reasoning default"})
		return
	}
	writeJSON(w, http.StatusOK, familyEffortView{family, update.Effort, options})
}

// HandleSetCandidateReasoning changes the fallback for one explicit routing candidate.
func (s *Server) HandleSetCandidateReasoning(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, strconv.IntSize)
	if err != nil || id == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid candidate ID"})
		return
	}
	var update struct {
		Effort *string `json:"effort"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&update); err != nil || update.Effort == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "effort is required; use an empty string to inherit"})
		return
	}
	if s.DB == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "settings database unavailable"})
		return
	}
	var route models.ModelRoute
	if err := s.DB.Where("role = ?", "member").First(&route, uint(id)).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "candidate does not exist"})
		return
	} else if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load candidate"})
		return
	}

	effort := *update.Effort
	if effort != "" {
		var family string
		if p, ok := s.Registry.Get(route.TargetProvider); ok {
			family = openAIReasoningFamily(p, route.TargetModel)
		}
		if family == "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "the candidate has no configurable reasoning levels"})
			return
		}
		if options := effortOptions(family); !slices.Contains(options, effort) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid reasoning effort for this candidate", "options": options})
			return
		}
	}
	if err := db.SetModelRouteReasoning(s.DB, route, effort); errors.Is(err, gorm.ErrRecordNotFound) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the candidate changed; refresh the route list"})
		return
	} else if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save candidate reasoning"})
		return
	}
	route.ReasoningEffort = effort
	route.TargetProvider = db.NormalizeProvider(route.TargetProvider)
	writeJSON(w, http.StatusOK, s.makeRouteCandidateDTO(route, s.Cooldown.Snapshot()))
}

func openAIReasoningFamily(p *provider.Provider, model string) string {
	if (p.Preset != "openai" && p.ID != "openai") || p.Quirks.OmitReasoningEffort {
		return ""
	}
	match := openAIModelFamily.FindStringSubmatch(model)
	if match == nil {
		return ""
	}
	return match[1]
}

func (s *Server) applyFamilyEffort(proto ir.Protocol, payload []byte, cand routing.Candidate) ([]byte, *ir.GatewayError) {
	if proto != ir.ProtoOpenAIChat && proto != ir.ProtoOpenAIResp {
		return payload, nil
	}
	family := openAIReasoningFamily(cand.Provider, cand.UpstreamModel)
	if family == "" {
		return payload, nil
	}
	effort := cand.ReasoningEffort
	if effort == "" {
		effort = s.familyEffort(family)
	}
	if effort == "upstream" {
		effort = ""
	}
	body, err := codec.ApplyOpenAIFamilyEffort(proto, payload, effort)
	if err != nil {
		return nil, ir.NewError(http.StatusBadRequest, "invalid_reasoning", err.Error())
	}
	return body, nil
}
