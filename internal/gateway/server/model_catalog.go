package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pysugar/oauth-llm-nexus/config"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type catalogKey struct {
	Provider string `json:"provider_id"`
	Model    string `json:"id"`
}

type catalogModel struct {
	provider.ModelInfo
	ProviderName   string                 `json:"provider_name"`
	BackendState   string                 `json:"backend_state"`
	Origin         string                 `json:"origin"`
	Aliases        []string               `json:"aliases,omitempty"`
	PKMTasks       []string               `json:"pkm_tasks,omitempty"`
	PKMAssignments []config.PKMAssignment `json:"pkm_assignments,omitempty"`
	Uses           []catalogUse           `json:"uses"`
	ProfileURL     string                 `json:"profile_url,omitempty"`
	Features       []string               `json:"features,omitempty"`
	MetaSource     string                 `json:"meta_source,omitempty"`
	Tags           []string               `json:"tags,omitempty"`
	// SnapshotOf is the undated name the same backend lists for this dated release.
	SnapshotOf string `json:"snapshot_of,omitempty"`
	Canonical  string `json:"canonical"`
	// Shared is the one name of a model that several backends list; the console merges rows by it.
	Shared    string        `json:"shared,omitempty"`
	Context   int           `json:"context,omitempty"`
	MaxOutput int           `json:"max_output,omitempty"`
	Price     *catalogPrice `json:"price,omitempty"`
}

// catalogPrice is USD per million tokens, from the same metadata that prices usage.
type catalogPrice struct {
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
}

var pkmAssignments = config.LoadPKMAssignments()

func (s *Server) catalogIndex() (map[catalogKey]*catalogModel, []string) {
	rows := make(map[catalogKey]*catalogModel)
	var stale []string
	states := make(map[string]string)
	cooldowns := s.Cooldown.Snapshot()
	catalog := s.Registry.Catalog()
	today := time.Now().UTC().Format(time.DateOnly)
	for _, p := range s.Registry.List() {
		state := "ready"
		switch {
		case !p.IsEnabled():
			state = "disabled"
		case !p.Available():
			state = "unavailable"
		case cooldowns[p.ID].CoolingDown:
			state = "cooldown"
		}
		states[p.ID] = state
		entries, _, issue := catalog.ModelEntries(p)
		if issue != "" {
			stale = append(stale, p.ID)
		}
		for _, entry := range entries {
			origin := "catalog"
			if entry.Static {
				origin = "config"
			}
			rows[catalogKey{p.ID, entry.ID}] = &catalogModel{ModelInfo: entry, ProviderName: p.DisplayName, BackendState: state, Origin: origin}
		}
	}
	table := s.Compiler.Latest()
	for _, alias := range table.Names() {
		e, _ := table.Lookup(alias)
		if e.Shared() || e.Origin != routing.Alias && e.Origin != routing.Mixed {
			continue
		}
		for _, route := range e.Eligible() {
			if route.Source != "db" {
				continue
			}
			p, ok := s.Registry.Get(route.Provider)
			if !ok {
				continue
			}
			target := route.Upstream
			key := catalogKey{p.ID, target}
			row := rows[key]
			if row == nil {
				entry := catalog.ModelDetails(p, target)
				if entry.Status == "" {
					entry.Status = "unknown"
				}
				entry.Status = entry.StatusOn(today)
				row = &catalogModel{ModelInfo: entry, ProviderName: p.DisplayName, BackendState: states[p.ID], Origin: "route"}
				rows[key] = row
			}
			row.Aliases = append(row.Aliases, alias)
		}
	}
	for key, row := range rows {
		for _, name := range provider.UndatedNames(key.Model) {
			if rows[catalogKey{key.Provider, name}] != nil {
				row.SnapshotOf = name
				break
			}
		}
		slices.Sort(row.Aliases)
		row.Aliases = slices.Compact(row.Aliases)
		for _, alias := range row.Aliases {
			if assignment, ok := pkmAssignments[alias]; ok {
				row.PKMAssignments = append(row.PKMAssignments, assignment)
				row.PKMTasks = append(row.PKMTasks, assignment.Tasks...)
			}
		}
		slices.Sort(row.PKMTasks)
		row.PKMTasks = slices.Compact(row.PKMTasks)
		p, _ := s.Registry.Get(row.ProviderID)
		if meta, ok := s.Meta.ExactModel(p.Preset, p.ID, row.ID); ok {
			row.MetaSource = meta.Source
			if len(row.InputModalities) == 0 {
				row.InputModalities = meta.Inputs
			}
			if len(row.OutputModalities) == 0 {
				row.OutputModalities = meta.Outputs
			}
			if meta.Tools {
				row.Features = append(row.Features, "tool-use")
			}
			if meta.Reasoning {
				row.Features = append(row.Features, "reasoning")
			}
		}
		row.classifyUses(p)
		row.Canonical = provider.CanonicalModelID(row.ID)
		row.Shared = table.SharedName(row.ProviderID, row.ID)
		if meta, ok := s.lookupMeta(row.ProviderID, row.ID); ok {
			row.Context, row.MaxOutput = meta.Context, meta.MaxOutput
			if meta.HasPrice {
				row.Price = &catalogPrice{Input: meta.Input, Output: meta.Output}
			}
		}
	}
	slices.Sort(stale)
	return rows, stale
}

// HandleModelCatalog reads cached discovery snapshots. Viewing or filtering never probes a model.
func (s *Server) HandleModelCatalog(w http.ResponseWriter, r *http.Request) {
	rows, stale := s.catalogIndex()
	var tags []models.ModelTag
	if err := s.DB.WithContext(r.Context()).Order("provider_id, model_id, tag").Find(&tags).Error; err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read model tags"})
		return
	}
	for _, tag := range tags {
		if row := rows[catalogKey{tag.ProviderID, tag.ModelID}]; row != nil {
			row.Tags = append(row.Tags, tag.Tag)
		}
	}
	out := make([]*catalogModel, 0, len(rows))
	for _, row := range rows {
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b *catalogModel) int {
		if result := provider.CompareModels(a.ModelInfo, b.ModelInfo); result != 0 {
			return result
		}
		return strings.Compare(a.ProviderID, b.ProviderID)
	})
	// Where each shared model goes: its backends in the order they are used. One left out is off.
	type sharedModel struct {
		Configured bool             `json:"configured"`
		Strategy   string           `json:"strategy"`
		Targets    []routing.Target `json:"targets"`
	}
	shared := map[string]sharedModel{}
	table := s.Compiler.Latest()
	for _, row := range out {
		if e, ok := table.Lookup(row.Shared); ok && row.Shared != "" {
			shared[row.Shared] = sharedModel{e.Origin != routing.Discovered, e.Strategy, slices.Concat([]routing.Target{}, e.Eligible())}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out, "shared": shared, "stale_providers": stale})
}

func normalizeCatalogTags(input []string) ([]string, error) {
	tags := make([]string, 0, len(input))
	for _, value := range input {
		if strings.ContainsAny(value, ",，") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return nil, errors.New("tags must not contain commas or control characters")
		}
		tag := strings.ToLower(strings.Join(strings.Fields(value), " "))
		if tag == "" || utf8.RuneCountInString(tag) > 48 {
			return nil, errors.New("tags must contain 1 to 48 characters")
		}
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	return slices.Compact(tags), nil
}

// HandleModelCatalogTags applies an idempotent delta to every selected model in one transaction.
func (s *Server) HandleModelCatalogTags(w http.ResponseWriter, r *http.Request) {
	var change struct {
		Models []catalogKey `json:"models"`
		Add    []string     `json:"add"`
		Remove []string     `json:"remove"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&change); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid tag change"})
		return
	}
	if len(change.Models) == 0 || len(change.Models) > 100 || len(change.Add)+len(change.Remove) == 0 || len(change.Add)+len(change.Remove) > 32 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "select 1 to 100 models and 1 to 32 tags"})
		return
	}
	add, err := normalizeCatalogTags(change.Add)
	if err == nil {
		change.Remove, err = normalizeCatalogTags(change.Remove)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	for _, tag := range add {
		if slices.Contains(change.Remove, tag) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a tag cannot be both added and removed"})
			return
		}
	}
	known, _ := s.catalogIndex()
	selected := make(map[catalogKey]bool)
	for _, key := range change.Models {
		if known[key] == nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "model inventory changed; refresh before editing tags"})
			return
		}
		selected[key] = true
	}
	err = s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var inserts []models.ModelTag
		for key := range selected {
			if len(change.Remove) != 0 {
				if err := tx.Where("provider_id = ? AND model_id = ? AND tag IN ?", key.Provider, key.Model, change.Remove).Delete(&models.ModelTag{}).Error; err != nil {
					return err
				}
			}
			for _, tag := range add {
				inserts = append(inserts, models.ModelTag{ProviderID: key.Provider, ModelID: key.Model, Tag: tag})
			}
		}
		if len(inserts) != 0 {
			return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(inserts, 100).Error
		}
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save model tags"})
		return
	}
	if slices.Contains(add, chatHiddenTag) || slices.Contains(change.Remove, chatHiddenTag) {
		s.invalidateChatTags()
	}
	writeJSON(w, http.StatusOK, map[string]int{"models_updated": len(selected)})
}
