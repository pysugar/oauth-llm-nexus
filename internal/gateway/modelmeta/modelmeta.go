// Package modelmeta serves per-model pricing, context windows and modalities from models.dev,
// cached on disk next to the database, with user price overrides on top.
package modelmeta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// DefaultURL is the models.dev catalogue.
const DefaultURL = "https://models.dev/api.json"

// Meta is what is known about one model. Prices are USD per 1M tokens.
type Meta struct {
	Input      float64  `json:"input"`
	Output     float64  `json:"output"`
	CacheRead  float64  `json:"cache_read"`
	CacheWrite float64  `json:"cache_write"`
	HasPrice   bool     `json:"has_price"`
	Context    int      `json:"context,omitempty"`
	MaxOutput  int      `json:"max_output,omitempty"`
	Vision     *bool    `json:"vision,omitempty"`
	Inputs     []string `json:"input_modalities,omitempty"`
	Outputs    []string `json:"output_modalities,omitempty"`
	Tools      bool     `json:"tools,omitempty"`
	Reasoning  bool     `json:"reasoning,omitempty"`
	Source     string   `json:"source"` // "models.dev:<provider>", "canonical:<provider>", "override", "local"
}

// Cost prices usage at m's rates. Cache reads/writes without their own price bill at input.
func (m Meta) Cost(u ir.Usage) float64 {
	if !m.HasPrice {
		return 0
	}
	cr, cw := m.CacheRead, m.CacheWrite
	if cr == 0 {
		cr = m.Input
	}
	if cw == 0 {
		cw = m.Input
	}
	return (float64(u.UncachedInputTokens())*m.Input +
		float64(u.CacheReadTokens)*cr +
		float64(u.CacheWriteTokens)*cw +
		float64(u.OutputTokens)*m.Output) / 1e6
}

// PriceOverride lets the user set a model's price; providerID "*" applies to every provider.
type PriceOverride func(providerID, model string) (Meta, bool)

// Options configures a Registry.
type Options struct {
	CachePath    string
	URL          string
	EmbeddingURL string
	Disabled     bool // never touch the network (NEXUS_MODELS_DEV=off)
	HTTP         *http.Client
	Now          func() time.Time
	Overrides    PriceOverride
}

// Registry indexes models.dev and answers lookups. Safe for concurrent use.
type Registry struct {
	opts            Options
	mu              sync.RWMutex
	embeddingPrices map[string]map[string]*float64
	embeddingsAt    time.Time
	byProv          map[string]map[string]Meta
	canonical       map[string]Meta
	fetchedAt       time.Time
	lastErr         string
}

// OptionsFromEnv applies NEXUS_MODELS_DEV (off) and NEXUS_MODELS_DEV_URL.
func OptionsFromEnv(cachePath string) Options {
	o := Options{CachePath: cachePath, URL: DefaultURL}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NEXUS_MODELS_DEV"))) {
	case "off", "false", "0", "no":
		o.Disabled = true
	}
	if u := strings.TrimSpace(os.Getenv("NEXUS_MODELS_DEV_URL")); u != "" {
		o.URL = u
	}
	return o
}

// New loads the on-disk cache (if any); call Start to keep it fresh.
func New(opts Options) *Registry {
	if opts.URL == "" {
		opts.URL = DefaultURL
	}
	if opts.URL == DefaultURL && opts.EmbeddingURL == "" {
		opts.EmbeddingURL = "https://models.dev/experimental/v2.0/api.json?type=embedding"
	}
	if opts.HTTP == nil {
		opts.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	r := &Registry{opts: opts}
	if opts.CachePath != "" {
		if opts.EmbeddingURL != "" {
			path := opts.CachePath + ".embeddings"
			if raw, err := os.ReadFile(path); err == nil && r.loadEmbeddings(raw) == nil {
				if st, err := os.Stat(path); err == nil {
					r.embeddingsAt = st.ModTime()
				}
			}
		}
		if raw, err := os.ReadFile(opts.CachePath); err == nil {
			if err := r.load(raw); err == nil {
				if st, err := os.Stat(opts.CachePath); err == nil {
					r.fetchedAt = st.ModTime()
				}
			}
		}
	}
	return r
}

// Start refreshes the catalogue when it is older than 24h, checking hourly; failures back off
// from 1 minute up to 6 hours. It returns immediately.
func (r *Registry) Start(ctx context.Context) {
	if r == nil || r.opts.Disabled {
		return
	}
	go func() {
		backoff := time.Minute
		for {
			wait := time.Hour
			if r.stale() {
				if err := r.Refresh(ctx); err != nil {
					log.Printf("⚠️ models.dev refresh failed (retry in %s): %v", backoff, err)
					wait = backoff
					if backoff *= 2; backoff > 6*time.Hour {
						backoff = 6 * time.Hour
					}
				} else {
					backoff = time.Minute
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
}

func (r *Registry) stale() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	now := r.opts.Now()
	return r.byProv == nil || now.Sub(r.fetchedAt) > 24*time.Hour || (r.opts.EmbeddingURL != "" && (r.embeddingPrices == nil || now.Sub(r.embeddingsAt) > 24*time.Hour))
}

// Refresh fetches the catalogue now and writes the cache file atomically.
func (r *Registry) Refresh(ctx context.Context) error {
	if r.opts.Disabled {
		return errors.New("models.dev disabled")
	}
	primary := r.fetch(ctx, r.opts.URL, "", r.load)
	var extra error
	if r.opts.EmbeddingURL != "" {
		extra = r.fetch(ctx, r.opts.EmbeddingURL, ".embeddings", r.loadEmbeddings)
	}
	err := errors.Join(primary, extra)
	r.mu.Lock()
	defer r.mu.Unlock()
	if primary == nil {
		r.fetchedAt = r.opts.Now()
	}
	if extra == nil && r.opts.EmbeddingURL != "" {
		r.embeddingsAt = r.opts.Now()
	}
	r.lastErr = ""
	if err != nil {
		r.lastErr = err.Error()
	}
	return err
}

func (r *Registry) fetch(ctx context.Context, url, suffix string, load func([]byte) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := r.opts.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("models.dev%s returned %d", suffix, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if err := load(raw); err != nil {
		return err
	}
	if r.opts.CachePath != "" {
		path := r.opts.CachePath + suffix
		tmp, err := os.CreateTemp(filepath.Dir(path), ".models-dev-*")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(raw)
		if err = errors.Join(err, tmp.Close()); err != nil {
			return err
		}
		return os.Rename(tmp.Name(), path)
	}
	return nil
}

// Keep v2 prices separate from the capability index. A nil rate blocks
// canonical fallback for listings billed in characters or unknown units.
func (r *Registry) loadEmbeddings(raw []byte) error {
	var doc map[string]struct {
		Models map[string]struct {
			Type string
			Cost struct {
				Text struct {
					Input struct {
						Price *float64
						Unit  string
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	prices := make(map[string]map[string]*float64)
	for pid, p := range doc {
		for mid, m := range p.Models {
			if m.Type != "embedding" {
				continue
			}
			if prices[pid] == nil {
				prices[pid] = make(map[string]*float64)
			}
			rate := m.Cost.Text.Input
			if rate.Unit != "" && rate.Unit != "token" {
				rate.Price = nil
			}
			prices[pid][mid] = rate.Price
		}
	}
	if len(prices) == 0 {
		return errors.New("empty models.dev embedding catalog")
	}
	r.mu.Lock()
	r.embeddingPrices = prices
	r.mu.Unlock()
	return nil
}

// Status reports catalogue freshness for the admin API.
func (r *Registry) Status() map[string]any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := 0
	for _, m := range r.byProv {
		n += len(m)
	}
	out := map[string]any{"models": n, "disabled": r.opts.Disabled}
	if !r.fetchedAt.IsZero() {
		out["fetched_at"] = r.fetchedAt.UTC().Format(time.RFC3339)
	}
	if r.lastErr != "" {
		out["error"] = r.lastErr
	}
	return out
}

type mdModel struct {
	Cost *struct {
		Input      float64 `json:"input"`
		Output     float64 `json:"output"`
		CacheRead  float64 `json:"cache_read"`
		CacheWrite float64 `json:"cache_write"`
	} `json:"cost"`
	Limit struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
	Modalities struct {
		Input  []string `json:"input"`
		Output []string `json:"output"`
	} `json:"modalities"`
	ToolCall  bool `json:"tool_call"`
	Reasoning bool `json:"reasoning"`
}

// firstParty are vendors whose own listing wins for canonical (cross-provider) lookups.
var firstParty = []string{"openai", "anthropic", "google", "deepseek", "moonshotai", "mistral", "xai", "alibaba", "zhipuai", "minimax"}

func (r *Registry) load(raw []byte) error {
	var doc map[string]struct {
		Models map[string]mdModel `json:"models"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	byProv := make(map[string]map[string]Meta, len(doc))
	for pid, p := range doc {
		ms := make(map[string]Meta, len(p.Models))
		for mid, m := range p.Models {
			ms[mid] = toMeta(m, "models.dev:"+pid)
		}
		byProv[pid] = ms
	}
	canonical := make(map[string]Meta)
	add := func(pid string) {
		for mid, m := range byProv[pid] {
			key := provider.CanonicalModelID(mid)
			if _, ok := canonical[key]; !ok && key != "" {
				m.Source = "canonical:" + pid
				canonical[key] = m
			}
		}
	}
	for _, pid := range firstParty {
		add(pid)
	}
	for pid := range byProv {
		add(pid)
	}
	if len(canonical) == 0 {
		return errors.New("empty models.dev catalog")
	}
	r.mu.Lock()
	r.byProv, r.canonical = byProv, canonical
	r.mu.Unlock()
	return nil
}

func toMeta(m mdModel, source string) Meta {
	out := Meta{Context: m.Limit.Context, MaxOutput: m.Limit.Output, Reasoning: m.Reasoning, Source: source,
		Inputs: m.Modalities.Input, Outputs: m.Modalities.Output, Tools: m.ToolCall}
	if m.Cost != nil {
		out.HasPrice = true
		out.Input, out.Output = m.Cost.Input, m.Cost.Output
		out.CacheRead, out.CacheWrite = m.Cost.CacheRead, m.Cost.CacheWrite
	}
	if len(m.Modalities.Input) > 0 {
		v := false
		for _, mod := range m.Modalities.Input {
			if mod == "image" {
				v = true
			}
		}
		out.Vision = &v
	}
	return out
}

// presetSource maps gateway presets onto models.dev provider ids.
var presetSource = map[string]string{
	"openai": "openai", "openrouter": "openrouter", "nvidia": "nvidia", "deepseek": "deepseek",
	"gemini": "google", "amd": "amd", "anthropic": "anthropic", "voyage": "voyage",
}

// ExactModel returns the source's own listing, without price overrides or cross-provider guesses.
func (r *Registry) ExactModel(preset, providerID, model string) (Meta, bool) {
	if r == nil {
		return Meta{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, id := range []string{providerID, presetSource[preset], preset} {
		if m, ok := r.byProv[id][strings.TrimPrefix(model, "models/")]; ok && id != "" {
			return m, true
		}
	}
	return Meta{}, false
}

// Lookup finds metadata for model as served by a provider of the given preset/id: user override,
// the provider's own models.dev listing, then the model's canonical listing.
func (r *Registry) Lookup(preset, providerID, model string) (Meta, bool) {
	if r == nil || model == "" {
		return Meta{}, false
	}
	if r.opts.Overrides != nil {
		if m, ok := r.opts.Overrides(providerID, model); ok {
			return m, true
		}
	}
	if preset == "ollama" || providerID == "ollama" {
		return Meta{HasPrice: true, Source: "local"}, true
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := presetSource[preset]
	if src == "" {
		src = presetSource[providerID]
	}
	if src == "" {
		src = providerID
	}
	bare := strings.TrimPrefix(model, "models/")
	m, listed := r.byProv[src][bare]
	if m.HasPrice {
		return m, true
	}
	if rate, ok := r.embeddingPrices[src][bare]; ok {
		if rate != nil {
			m.Input, m.HasPrice = *rate, true
		}
		m.Source = "models.dev:v2:" + src
		return m, true
	}
	if listed {
		return m, true
	}
	if m, ok := r.canonical[provider.CanonicalModelID(model)]; ok {
		return m, true
	}
	return Meta{}, false
}

// CachePathNear returns the cache file path next to the SQLite database at dbPath.
func CachePathNear(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "models.dev.json")
}
