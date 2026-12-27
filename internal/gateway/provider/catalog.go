package provider

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// ModelInfo describes a model discovered from or configured on a provider.
type ModelInfo struct {
	ID                  string        `json:"id"`
	ProviderID          string        `json:"provider_id"`
	OwnedBy             string        `json:"owned_by,omitempty"`
	Static              bool          `json:"static,omitempty"`
	Kind                ModelKind     `json:"kind"`
	Task                string        `json:"task,omitempty"`
	InputModalities     []string      `json:"input_modalities,omitempty"`
	OutputModalities    []string      `json:"output_modalities,omitempty"`
	SupportedParameters []string      `json:"supported_parameters,omitempty"`
	AdvertisedProtocols []ir.Protocol `json:"advertised_protocols,omitempty"`
	Operations          []ModelKind   `json:"operations,omitempty"`
	TypeSource          string        `json:"type_source"`
	TestProfiles        []string      `json:"test_profiles"`
	ReleasedOn          *ModelDate    `json:"released_on,omitempty"`
	ListedOn            *ModelDate    `json:"listed_on,omitempty"`
	RetiresOn           *ModelDate    `json:"retires_on,omitempty"`
	Created             int64         `json:"created,omitempty"`
	Status              string        `json:"status,omitempty"`
}

type catalogSnapshot struct {
	fetchedAt  time.Time
	discovered []ModelInfo
	inventory  []ModelInfo
	models     []ModelInfo
	byID       map[string]ModelInfo
	route, inv modelIndex
	aux        map[ModelKind][]ModelInfo
	auxIndex   map[ModelKind]modelIndex
}

type modelIndex struct {
	variants                      map[string][]string
	exact, fold, canon, canonFree map[string]string
}

func indexModels(models []ModelInfo) modelIndex {
	x := modelIndex{exact: map[string]string{}, fold: map[string]string{}, canon: map[string]string{}, canonFree: map[string]string{}, variants: map[string][]string{}}
	for _, m := range models {
		if _, ok := x.exact[m.ID]; !ok {
			x.exact[m.ID] = m.ID
		}
		key := foldModelID(m.ID)
		if _, ok := x.fold[key]; !ok {
			x.fold[key] = m.ID
		}
		canon := CanonicalModelID(m.ID)
		index := x.canon
		if strings.HasSuffix(strings.ToLower(m.ID), ":free") {
			index = x.canonFree
		} else if first, ok := index[canon]; ok && first != m.ID {
			x.variants[canon] = append(x.variants[canon], m.ID)
		}
		if _, ok := index[canon]; !ok {
			index[canon] = m.ID
		}
	}
	return x
}

func foldModelID(id string) string {
	return strings.Map(func(r rune) rune {
		lowest := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			lowest = min(lowest, next)
		}
		return lowest
	}, id)
}

func (x modelIndex) match(id string) (string, bool) {
	canon := CanonicalModelID(id)
	if canon == "" {
		return "", false
	}
	if m, ok := x.exact[id]; ok {
		return m, true
	}
	if m, ok := x.fold[foldModelID(id)]; ok {
		return m, true
	}
	if m, ok := x.canon[canon]; ok {
		return m, true
	}
	m, ok := x.canonFree[canon]
	return m, ok
}

func makeCatalogSnapshot(p *Provider, discovered []ModelInfo, fetched time.Time) *catalogSnapshot {
	static := p.staticInventory()
	inventory := mergeModelInfoLists(discovered, static)
	models := mergeModelInfoLists(routingModels(p, discovered), routingModels(p, static))
	s := &catalogSnapshot{fetchedAt: fetched, discovered: discovered, inventory: inventory, models: models,
		route: indexModels(models), inv: indexModels(inventory), byID: make(map[string]ModelInfo, len(inventory)),
		aux: make(map[ModelKind][]ModelInfo), auxIndex: make(map[ModelKind]modelIndex)}
	for _, m := range inventory {
		s.byID[m.ID] = m
		for _, kind := range m.Operations {
			if kind == Embedding || kind == Rerank {
				s.aux[kind] = append(s.aux[kind], m)
			}
		}
	}
	for kind, entries := range s.aux {
		s.auxIndex[kind] = indexModels(entries)
	}
	return s
}

// Catalog serves immutable, in-memory provider snapshots.
type Catalog struct {
	mu              sync.RWMutex
	generation      uint64
	onPublish       func()
	client          *http.Client
	ttl             time.Duration
	refreshInterval time.Duration
	now             func() time.Time
	slots           map[string]*providerCatalog
	configured      bool
	queue           chan struct{}
	background      context.Context
	started         bool
	onRefresh       func(RefreshEvent)
	onWait          func(WaitEvent)
}

func NewCatalog(client *http.Client) *Catalog {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &Catalog{client: client, ttl: 10 * time.Minute, refreshInterval: time.Minute, now: time.Now,
		slots: make(map[string]*providerCatalog), queue: make(chan struct{}, 4), background: context.Background()}
}

func (c *Catalog) snapshot(providerID string) (*catalogSnapshot, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if state := c.slots[providerID]; state != nil {
		if state.snap != nil {
			return state.snap, state.lastErr
		}
		return state.static, state.lastErr
	}
	return nil, ""
}

// Snapshot returns published routing models without performing upstream I/O.
func (c *Catalog) Snapshot(providerID string) ([]ModelInfo, time.Time, string) {
	snap, issue := c.snapshot(providerID)
	if snap == nil {
		return nil, time.Time{}, issue
	}
	return slices.Clone(snap.models), snap.fetchedAt, issue
}

// Refresh is the synchronous administrative entry point. Canceling the waiter never cancels discovery.
func (c *Catalog) Refresh(ctx context.Context, p *Provider) ([]ModelInfo, error) {
	return c.RefreshNow(ctx, p, "admin")
}

func (c *Catalog) fetchInventory(ctx context.Context, p *Provider) ([]ModelInfo, error) {
	urlStr, proto := p.ModelsListURL()
	if urlStr == "" {
		return nil, nil
	}

	maxKeys := 1
	if p.Keys != nil && p.Keys.Count() > 1 {
		maxKeys = p.Keys.Count()
	}

	tried := make(map[string]bool, maxKeys)
	var key string
	if p.Keys != nil {
		key = p.Keys.Acquire()
	}

	var lastErr error
	for keyTry := 0; keyTry < maxKeys; keyTry++ {
		if key != "" {
			tried[key] = true
		}
		reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, urlStr, nil)
		if err != nil {
			cancel()
			return nil, err
		}
		p.ApplyHeaders(req, proto, key)

		resp, err := c.client.Do(req)
		if err != nil {
			cancel()
			err = p.SafeError(err)
			return nil, err
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		resp.Body.Close()
		cancel()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			ge := p.SafeError(parseHTTPStatusError(resp.StatusCode, body))
			lastErr = ge
			if shouldRotateCatalogKey(resp.StatusCode, body) && p.Keys != nil {
				dur := parseRetryAfterHeader(resp.Header)
				if resp.StatusCode == 400 && dur == 0 {
					dur = time.Hour
				}
				p.Keys.MarkFailureDetailed(key, resp.StatusCode, ge.Error(), dur)
				if keyTry+1 < maxKeys {
					if nextKey, ok := p.Keys.NextHealthyExcluding(tried); ok {
						key = nextKey
						continue
					}
				}
			}
			return nil, ge
		}

		if p.Keys != nil {
			p.Keys.MarkSuccess(key)
		}
		var inventory []ModelInfo
		if p.IsWorkersAI() {
			pageCtx, stop := context.WithTimeout(ctx, 15*time.Second)
			inventory, err = c.workersInventory(pageCtx, p, key, body)
			stop()
		} else {
			inventory, err = parseInventory(p, proto, body)
		}
		if err != nil {
			return nil, err
		}
		return inventory, nil
	}

	return nil, lastErr
}

func (c *Catalog) HasExactModel(_ context.Context, p *Provider, id string) bool {
	if p == nil || !p.Available() {
		return false
	}
	snap, _ := c.snapshot(p.ID)
	if snap == nil {
		return false
	}
	_, ok := snap.route.exact[id]
	return ok
}

func (c *Catalog) MatchCanonicalModel(_ context.Context, p *Provider, id string) (string, bool) {
	if p == nil || !p.Available() {
		return "", false
	}
	return c.SnapshotCanonicalMatch(p.ID, id)
}

func (c *Catalog) SnapshotCanonicalMatch(id, model string) (string, bool) {
	snap, _ := c.snapshot(id)
	if snap == nil {
		return "", false
	}
	return snap.route.match(model)
}

func shouldRotateCatalogKey(status int, body []byte) bool {
	if status == 401 || status == 402 || status == 403 || status == 429 || status == 503 || status == 529 {
		return true
	}
	if status == 400 {
		lower := strings.ToLower(string(body))
		return strings.Contains(lower, "api_key_invalid") || strings.Contains(lower, "api key not valid")
	}
	return false
}

type openAIModelCatalogItem struct {
	ID           string         `json:"id"`
	OwnedBy      string         `json:"owned_by"`
	Pricing      map[string]any `json:"pricing,omitempty"`
	Architecture *struct {
		InputModalities  []string `json:"input_modalities,omitempty"`
		OutputModalities []string `json:"output_modalities,omitempty"`
	} `json:"architecture,omitempty"`
}

func routingModels(p *Provider, entries []ModelInfo) []ModelInfo {
	if p.NoChat {
		return nil
	}
	if p.IsIncludeNonChat() {
		return entries
	}
	out := make([]ModelInfo, 0, len(entries))
	for _, m := range entries {
		// Opaque IDs remain discoverable for ordinary clients. Automatic tests require
		// affirmative evidence of an operation and do not infer chat from this view.
		if slices.Contains(m.Operations, Chat) || (m.Kind == Unknown && m.TypeSource == "unknown") {
			out = append(out, m)
		}
	}
	return out
}

// IsChatCapableModel filters out pure TTS, transcription, image generation, embedding,
// moderation, and AMD systemone endpoints from gateway chat/responses/messages catalogs.
func IsChatCapableModel(providerID, modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if lower == "" {
		return false
	}

	if providerID == "amd" {
		switch lower {
		case "clef", "d3", "d3-flash":
			return false
		}
	}

	// Shared non-chat capability markers across OpenAI, NVIDIA, Gemini, Ollama, and OpenRouter.
	for _, substr := range []string{
		"text-embedding",
		"-embedding",
		"embedding-",
		"nv-embed",
		"nemoretriever",
		"rerank",
		"moderation",
		"-tts",
		"tts-",
		"whisper-",
		"dall-e-",
		"gpt-image-",
		"chatgpt-image-",
		"imagen-",
		"veo-",
		"sora-",
		"lyria-",
		"gpt-realtime",
		"gpt-audio",
		"-audio-",
		"-realtime-",
	} {
		if strings.Contains(lower, substr) {
			return false
		}
	}
	switch lower {
	case "tts-1", "tts-1-hd", "babbage-002", "davinci-002", "aqa":
		return false
	}
	if strings.HasSuffix(lower, "-embed") || strings.HasSuffix(lower, "-retriever") {
		return false
	}
	// Catch-all for embedding models such as nvidia/nemotron-3.5-embed-8b or snowflake/arctic-embed-l,
	// which are served via /v1/embeddings instead of chat routing.
	return !IsEmbeddingModel(lower)
}

func parseRetryAfterHeader(h http.Header) time.Duration {
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		d := time.Duration(secs) * time.Second
		if d > 15*time.Minute {
			return 15 * time.Minute
		}
		return d
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			if d > 15*time.Minute {
				return 15 * time.Minute
			}
			return d
		}
	}
	return 0
}

// isCatalogItemFree filters catalog entries (e.g., OpenRouter /models) to zero-cost models.
func isCatalogItemFree(m openAIModelCatalogItem) bool {
	if hasFreeSuffixOrRouter(m.ID) && len(m.Pricing) == 0 {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(m.ID), "openrouter/free") {
		return true
	}
	if len(m.Pricing) == 0 {
		return false
	}

	// OpenRouter signals free models with "0" prompt and completion prices.
	promptPrice, hasPrompt := parsePricingFloat(m.Pricing["prompt"])
	compPrice, hasComp := parsePricingFloat(m.Pricing["completion"])
	if !hasPrompt || !hasComp || promptPrice != 0 || compPrice != 0 {
		return false
	}
	for _, extraKey := range []string{"request", "internal_reasoning", "image", "image_output", "audio", "audio_output", "embeddings", "rerank"} {
		raw, exists := m.Pricing[extraKey]
		if !exists || raw == nil {
			continue
		}
		if price, ok := parsePricingFloat(raw); ok && price != 0 {
			return false
		}
	}
	return true
}

func hasFreeSuffixOrRouter(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	return lower == "openrouter/free" || strings.HasSuffix(lower, ":free")
}

func parsePricingFloat(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func mergeModelInfoLists(primary, fallback []ModelInfo) []ModelInfo {
	seen := make(map[string]bool, len(primary)+len(fallback))
	out := make([]ModelInfo, 0, len(primary)+len(fallback))
	for _, m := range primary {
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	for _, m := range fallback {
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	return out
}

func parseHTTPStatusError(status int, body []byte) error {
	msg := strings.TrimSpace(string(body))
	if len(msg) > 256 {
		msg = msg[:256] + "..."
	}
	return ir.NewError(status, "catalog_fetch_failed", msg)
}
