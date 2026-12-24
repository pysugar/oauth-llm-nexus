package server

import (
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

const (
	modelReady    = "ready"
	modelNoCredit = "no_credit"
	modelRetired  = "retired"

	// modelHealthTTL lets a model back into directories and to its place in the routing without a manual reset.
	modelHealthTTL = 24 * time.Hour
)

type modelFailure struct {
	state string
	at    time.Time
}

// modelHealth remembers the last definitive refusal of each backend model. Directories report it, and
// routing tries a backend without the model after the others. Unpaid models need no such rule: their
// keys cool down.
type modelHealth struct {
	mu   sync.RWMutex
	rows map[catalogKey]modelFailure
}

// otherMissing matches a 404 about something else the request named, such as a stored response.
var otherMissing = regexp.MustCompile(`(?i)\b(item|response|conversation|file|container|vector ?store|cached ?content)s?\b.*\bnot (be )?found\b`)

// note records a 402, 404 or 410 answer. Other statuses say nothing lasting about the model.
func (h *modelHealth) note(providerID, model string, ge *ir.GatewayError) {
	state := ""
	switch ge.HTTPStatus {
	case http.StatusPaymentRequired:
		state = modelNoCredit
	case http.StatusNotFound, http.StatusGone:
		if otherMissing.MatchString(ge.Message) {
			return
		}
		state = modelRetired
	default:
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rows == nil {
		h.rows = make(map[catalogKey]modelFailure)
	}
	h.rows[catalogKey{providerID, model}] = modelFailure{state, time.Now()}
}

func (h *modelHealth) ok(providerID, model string) {
	key := catalogKey{providerID, model}
	h.mu.RLock()
	_, failed := h.rows[key]
	h.mu.RUnlock()
	if !failed {
		return
	}
	h.mu.Lock()
	delete(h.rows, key)
	h.mu.Unlock()
}

// clear forgets the failures of one provider, or of all when providerID is empty.
func (h *modelHealth) clear(providerID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for key := range h.rows {
		if providerID == "" || key.Provider == providerID {
			delete(h.rows, key)
		}
	}
}

func (h *modelHealth) state(providerID, model string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if row, ok := h.rows[catalogKey{providerID, model}]; ok && time.Since(row.at) < modelHealthTTL {
		return row.state
	}
	return modelReady
}

// planState is ready while any candidate of the plan may still answer.
func (h *modelHealth) planState(plan *routing.Plan) string {
	first := modelReady
	for i, cand := range plan.Candidates {
		state := h.state(cand.Provider.ID, cand.UpstreamModel)
		if state == modelReady {
			return modelReady
		}
		if i == 0 {
			first = state
		}
	}
	return first
}
