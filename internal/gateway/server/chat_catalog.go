package server

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"gorm.io/gorm/clause"
)

const (
	// chatCatalogConfigKey is the models.Config row holding the saved chat catalog rules.
	chatCatalogConfigKey = "gateway_chat_catalog"
	// chatHiddenTag on a model catalog row removes that backend model from the chat catalog.
	chatHiddenTag      = "chat-hidden"
	maxChatHideRules   = 64
	maxChatRulePattern = 128
)

// chatCatalogRules curate the models offered by the text-chat policy. Other APIs ignore them.
type chatCatalogRules struct {
	DisabledProviders []string       `json:"disabled_providers"`
	Hide              []chatHideRule `json:"hide"`
}

// chatHideRule hides routes whose public model ID or upstream model matches Pattern ("*" matches
// any run of characters). A rule with Provider applies only to that backend.
type chatHideRule struct {
	Pattern  string `json:"pattern"`
	Provider string `json:"provider,omitempty"`
}

// defaultChatCatalogRules apply until the rules are first saved. Free endpoints may keep prompts.
func defaultChatCatalogRules() chatCatalogRules {
	return chatCatalogRules{DisabledProviders: []string{}, Hide: []chatHideRule{{Pattern: "*:free"}}}
}

type chatRulesState struct {
	view  *chatCatalogView
	rules chatCatalogRules
	saved bool
}

type chatRulesStore struct {
	state atomic.Pointer[chatRulesState]
	mu    sync.Mutex // serializes loading and writing
}

func (s *Server) chatRulesState() chatRulesState {
	if st := s.chatRules.state.Load(); st != nil {
		return *st
	}
	s.chatRules.mu.Lock()
	defer s.chatRules.mu.Unlock()
	if st := s.chatRules.state.Load(); st != nil {
		return *st
	}
	st := &chatRulesState{rules: defaultChatCatalogRules()}
	if s.DB != nil {
		var rows []models.Config
		if err := s.DB.Where("key = ?", chatCatalogConfigKey).Limit(1).Find(&rows).Error; err != nil {
			// Not remembered, so the next request reads the database again.
			log.Printf("⚠️ failed to load chat catalog rules, using defaults: %v", err)
			return *st
		}
		if len(rows) > 0 && strings.TrimSpace(rows[0].Value) != "" {
			var saved chatCatalogRules
			if err := json.Unmarshal([]byte(rows[0].Value), &saved); err != nil {
				log.Printf("⚠️ ignoring malformed chat catalog rules, using defaults: %v", err)
			} else {
				st = &chatRulesState{rules: normalizedChatRules(saved), saved: true}
			}
		}
	}
	s.chatRules.state.Store(st)
	return *st
}

func normalizedChatRules(rules chatCatalogRules) chatCatalogRules {
	out := chatCatalogRules{DisabledProviders: clientkey.NormalizeProviders(rules.DisabledProviders), Hide: []chatHideRule{}}
	if out.DisabledProviders == nil {
		out.DisabledProviders = []string{}
	}
	for _, rule := range rules.Hide {
		rule.Pattern = strings.TrimSpace(rule.Pattern)
		if providers := clientkey.NormalizeProviders([]string{rule.Provider}); len(providers) == 1 {
			rule.Provider = providers[0]
		} else {
			rule.Provider = ""
		}
		if rule.Pattern != "" && !slices.Contains(out.Hide, rule) {
			out.Hide = append(out.Hide, rule)
		}
	}
	return out
}

// chatCatalogView is one consistent snapshot of the rules and the hidden catalog rows.
type chatCatalogView struct {
	rules      chatCatalogRules
	disabled   map[string]bool
	hiddenRows map[catalogKey]bool
}

func (s *Server) chatCatalogView(ctx context.Context) (*chatCatalogView, error) {
	if state := s.chatRules.state.Load(); state != nil && state.view != nil {
		return state.view, nil
	}
	s.chatRulesState()
	s.chatRules.mu.Lock()
	defer s.chatRules.mu.Unlock()
	state := s.chatRules.state.Load()
	if state == nil {
		return nil, chatCatalogUnavailable()
	}
	if state.view != nil {
		return state.view, nil
	}
	view := &chatCatalogView{rules: state.rules, disabled: map[string]bool{}, hiddenRows: map[catalogKey]bool{}}
	for _, id := range view.rules.DisabledProviders {
		view.disabled[id] = true
	}
	if s.DB != nil {
		var tags []models.ModelTag
		if err := s.DB.WithContext(ctx).Where("tag = ?", chatHiddenTag).Find(&tags).Error; err != nil {
			return nil, err
		}
		for _, tag := range tags {
			view.hiddenRows[catalogKey{tag.ProviderID, tag.ModelID}] = true
		}
	}
	next := *state
	next.view = view
	s.chatRules.state.Store(&next)
	return view, nil
}

// A reader already using an old view may finish. Subsequent readers must
// reload the hidden rows without losing a concurrent rules update.
func (s *Server) invalidateChatTags() {
	s.chatRules.mu.Lock()
	defer s.chatRules.mu.Unlock()
	if state := s.chatRules.state.Load(); state != nil && state.view != nil {
		next := *state
		next.view = nil
		s.chatRules.state.Store(&next)
	}
}

// WarmChatCatalog loads both rules and hidden tags before serving requests.
func (s *Server) WarmChatCatalog(ctx context.Context) error {
	_, err := s.chatCatalogView(ctx)
	return err
}

func chatCatalogUnavailable() *ir.GatewayError {
	return ir.NewError(http.StatusServiceUnavailable, "chat_catalog_unavailable", "chat catalog rules could not be read, so nothing was sent")
}

// chatExclusion says why the chat catalog drops a route; an empty Reason keeps it.
type chatExclusion struct {
	Reason string        `json:"reason,omitempty"` // capability | provider | model | pattern
	Rule   *chatHideRule `json:"rule,omitempty"`
}

func (v *chatCatalogView) exclude(name string, candidate routing.Candidate) chatExclusion {
	id := candidate.Provider.ID
	if v.disabled[id] {
		return chatExclusion{Reason: "provider"}
	}
	// Catalog rows are keyed by the provider's own model ID; a discovered route may map the public ID.
	if v.hiddenRows[catalogKey{id, candidate.UpstreamModel}] || (candidate.Source == "catalog" && v.hiddenRows[catalogKey{id, name}]) {
		return chatExclusion{Reason: "model"}
	}
	for i := range v.rules.Hide {
		rule := v.rules.Hide[i]
		if (rule.Provider == "" || rule.Provider == id) && (globMatch(rule.Pattern, name) || globMatch(rule.Pattern, candidate.UpstreamModel)) {
			return chatExclusion{Reason: "pattern", Rule: &rule}
		}
	}
	return chatExclusion{}
}

// globMatch compares case-insensitively; "*" matches any run of characters, "/" included.
func globMatch(pattern, value string) bool {
	parts := strings.Split(strings.ToLower(pattern), "*")
	value = strings.ToLower(value)
	if len(parts) == 1 {
		return parts[0] == value
	}
	if !strings.HasPrefix(value, parts[0]) {
		return false
	}
	value = value[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(value, part)
		if i < 0 {
			return false
		}
		value = value[i+len(part):]
	}
	return strings.HasSuffix(value, parts[len(parts)-1])
}

type chatRoutePreview struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	chatExclusion
}

type chatModelPreview struct {
	ID       string             `json:"id"`
	Listed   bool               `json:"listed"`
	Provider string             `json:"provider,omitempty"`
	Strategy string             `json:"strategy,omitempty"`
	Routes   []chatRoutePreview `json:"routes"`
}

type chatProviderPreview struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	InChat    bool   `json:"in_chat"`
}

// HandleChatCatalog serves GET /api/gateway/chat-catalog: the rules and, for every published model
// with a text-chat route, whether the full chat catalog lists it and which rule drops each route.
func (s *Server) HandleChatCatalog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	view, err := s.chatCatalogView(ctx)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "could not read chat catalog rules"})
		return
	}
	state := s.chatRulesState()
	today := time.Now().UTC().Format(time.DateOnly)
	out := make([]chatModelPreview, 0)
	listed := 0
	inventory, _, _ := s.collectModelsForCaller(ctx, false, nil)
	for _, model := range inventory {
		var routes []chatRoute
		plan, ge := s.planner().Plan(ctx, routing.Request{Name: model.ID, Mode: routing.Published, DryRun: true, TextChat: func(c routing.Candidate) string {
			route := chatRoute{candidate: c}
			if !s.supportsTextChat(c, today) {
				route.Reason = "capability"
			} else {
				route.chatExclusion = view.exclude(model.ID, c)
			}
			routes = append(routes, route)
			return route.Reason
		}})
		if ge != nil && ge.Code != "chat_catalog_hidden" {
			continue
		}
		row := chatModelPreview{ID: model.ID, Strategy: plan.Strategy, Routes: make([]chatRoutePreview, 0, len(routes))}
		capable := false
		for _, route := range routes {
			row.Routes = append(row.Routes, chatRoutePreview{route.candidate.Provider.ID, route.candidate.UpstreamModel, route.chatExclusion})
			capable = capable || route.Reason != "capability"
			if route.Reason == "" && !row.Listed {
				row.Listed, row.Provider = true, route.candidate.Provider.ID
			}
		}
		if !capable {
			continue
		}
		if row.Listed {
			row.Provider = plan.Candidates[0].Provider.ID
			listed++
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b chatModelPreview) int { return strings.Compare(a.ID, b.ID) })
	providers := make([]chatProviderPreview, 0)
	for _, p := range s.Registry.List() {
		providers = append(providers, chatProviderPreview{p.ID, p.DisplayName, p.Available(), !view.disabled[p.ID]})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"rules": state.rules, "customized": state.saved, "defaults": defaultChatCatalogRules(),
		"hidden_tag": chatHiddenTag, "providers": providers,
		"listed": listed, "hidden": len(out) - listed, "models": out,
	})
}

// HandlePutChatCatalogRules serves PUT /api/gateway/chat-catalog/rules with {disabled_providers, hide};
// a field left out keeps its current value.
func (s *Server) HandlePutChatCatalogRules(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisabledProviders *[]string       `json:"disabled_providers"`
		Hide              *[]chatHideRule `json:"hide"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chat catalog rules"})
		return
	}
	s.chatRulesState() // loads the saved rules before the write lock is taken
	s.chatRules.mu.Lock()
	defer s.chatRules.mu.Unlock()
	current := s.chatRules.state.Load()
	if current == nil {
		// A partial update must not merge into defaults that stand in for unreadable saved rules.
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "could not read chat catalog rules"})
		return
	}
	rules := current.rules
	if body.DisabledProviders != nil {
		rules.DisabledProviders = *body.DisabledProviders
	}
	if body.Hide != nil {
		rules.Hide = *body.Hide
	}
	if err := s.validateChatRules(rules); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rules = normalizedChatRules(rules)
	if s.DB != nil {
		raw, _ := json.Marshal(rules)
		if err := s.DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
		}).Create(&models.Config{Key: chatCatalogConfigKey, Value: string(raw)}).Error; err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save chat catalog rules"})
			return
		}
	}
	s.chatRules.state.Store(&chatRulesState{rules: rules, saved: true})
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules, "customized": true})
}

// HandleResetChatCatalogRules serves DELETE /api/gateway/chat-catalog/rules: the defaults apply again.
func (s *Server) HandleResetChatCatalogRules(w http.ResponseWriter, _ *http.Request) {
	s.chatRules.mu.Lock()
	defer s.chatRules.mu.Unlock()
	if s.DB != nil {
		if err := s.DB.Where("key = ?", chatCatalogConfigKey).Delete(&models.Config{}).Error; err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not reset chat catalog rules"})
			return
		}
	}
	defaults := defaultChatCatalogRules()
	s.chatRules.state.Store(&chatRulesState{rules: defaults})
	writeJSON(w, http.StatusOK, map[string]any{"rules": defaults, "customized": false})
}

func (s *Server) validateChatRules(rules chatCatalogRules) error {
	for _, id := range rules.DisabledProviders {
		if err := s.knownProvider(id); err != nil {
			return fmt.Errorf("disabled_providers: %w", err)
		}
	}
	if len(rules.Hide) > maxChatHideRules {
		return fmt.Errorf("hide: at most %d rules", maxChatHideRules)
	}
	for _, rule := range rules.Hide {
		pattern := strings.TrimSpace(rule.Pattern)
		if pattern == "" || utf8.RuneCountInString(pattern) > maxChatRulePattern || strings.IndexFunc(pattern, unicode.IsControl) >= 0 {
			return fmt.Errorf("hide: each pattern needs 1 to %d printable characters", maxChatRulePattern)
		}
		if strings.TrimSpace(rule.Provider) != "" {
			if err := s.knownProvider(rule.Provider); err != nil {
				return fmt.Errorf("hide: %w", err)
			}
		}
	}
	return nil
}

func (s *Server) knownProvider(id string) error {
	ids := clientkey.NormalizeProviders([]string{id})
	if len(ids) == 1 && s.Registry != nil && s.Registry.Has(ids[0]) {
		return nil
	}
	return fmt.Errorf("unknown provider %q", strings.TrimSpace(id))
}
