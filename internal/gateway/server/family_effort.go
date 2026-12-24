package server

import (
	"encoding/json"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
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

// defaultEffort is the effort a request to cand gets when it names none; "" leaves it to the upstream.
func (s *Server) defaultEffort(cand routing.Candidate, family string) string {
	effort := cand.ReasoningEffort
	if effort == "" {
		effort = s.familyEffort(family)
	}
	if effort == "upstream" {
		return ""
	}
	return effort
}

// applyFamilyEffort also returns the effort it filled in, "" when the request goes with its own.
func (s *Server) applyFamilyEffort(proto ir.Protocol, payload []byte, cand routing.Candidate) ([]byte, string, *ir.GatewayError) {
	if proto != ir.ProtoOpenAIChat && proto != ir.ProtoOpenAIResp {
		return payload, "", nil
	}
	family := openAIReasoningFamily(cand.Provider, cand.UpstreamModel)
	if family == "" {
		return payload, "", nil
	}
	effort := s.defaultEffort(cand, family)
	body, filled, err := codec.ApplyOpenAIFamilyEffort(proto, payload, effort)
	if err != nil {
		return nil, "", ir.NewError(http.StatusBadRequest, "invalid_reasoning", err.Error())
	}
	if !filled {
		effort = ""
	}
	return body, effort, nil
}
