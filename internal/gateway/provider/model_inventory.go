package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// Kinds are ordered by primary use in the dashboard, independently of route priority.
type ModelKind string

const (
	Chat       ModelKind = "chat"
	Embedding  ModelKind = "embedding"
	Rerank     ModelKind = "rerank"
	Image      ModelKind = "image"
	Audio      ModelKind = "audio"
	Video      ModelKind = "video"
	Moderation ModelKind = "moderation"
	Other      ModelKind = "other"
	Unknown    ModelKind = "unknown"
)

var kindOrder = []ModelKind{Chat, Embedding, Rerank, Image, Audio, Video, Moderation, Other, Unknown}

// ModelDate identifies the authority and precision of one date on this backend.
type ModelDate struct {
	Event     string `json:"event,omitempty"`
	timestamp string
	Date      string `json:"date"`
	Source    string `json:"source"`
	Earliest  bool   `json:"earliest,omitempty"`
}

// ReleaseTimestamp supplies the full instant when available, or a day-precision date at UTC midnight.
func (d *ModelDate) ReleaseTimestamp() string {
	if d == nil {
		return ""
	}
	if d.timestamp != "" {
		return d.timestamp
	}
	if len(d.Date) == len(time.DateOnly) {
		return d.Date + "T00:00:00Z"
	}
	return ""
}

type modelCatalogItem struct {
	Type                string   `json:"type"`
	Task                string   `json:"pipeline_tag"`
	SupportedParameters []string `json:"supported_parameters"`
	openAIModelCatalogItem
	Name               string          `json:"name"`
	Methods            []string        `json:"supportedGenerationMethods"`
	Endpoints          []string        `json:"endpoints"`
	SupportedEndpoints json.RawMessage `json:"supported_endpoints"`
	EndpointTypes      json.RawMessage `json:"supported_endpoint_types"`
	Capabilities       json.RawMessage `json:"capabilities"`
	Created            json.RawMessage `json:"created"`
	CreatedAt          string          `json:"created_at"`
	ReleasedOn         string          `json:"release_date"`
	ListedOn           string          `json:"listed_at"`
	RetiresAt          string          `json:"retires_at"`
	Shutdown           string          `json:"shutdown_date"`
	Expiration         string          `json:"expiration_date"`
	Lifecycle          string          `json:"lifecycle"`
}

func parseInventory(p *Provider, proto ir.Protocol, body []byte) ([]ModelInfo, error) {
	var wire struct {
		Data   []modelCatalogItem `json:"data"`
		Models []modelCatalogItem `json:"models"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("invalid model catalog: %w", err)
	}
	if wire.Data == nil && wire.Models == nil {
		return nil, fmt.Errorf("model catalog has no data or models array")
	}
	freeOnly := p.IsFreeOnly()
	var entries []ModelInfo
	for _, item := range append(wire.Data, wire.Models...) {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = strings.TrimPrefix(strings.TrimSpace(item.Name), "models/")
		}
		if id == "" {
			continue
		}
		item.ID = id
		if freeOnly && !isCatalogItemFree(item.openAIModelCatalogItem) {
			continue
		}
		m := describeModel(p, id, item)
		m.OwnedBy = item.OwnedBy
		if m.OwnedBy == "" && proto == ir.ProtoGemini {
			m.OwnedBy = "google"
		}
		if m.OwnedBy == "" {
			m.OwnedBy = p.ID
		}
		applyCatalogDates(p, item, &m)
		entries = append(entries, m)
	}
	return mergeModelInfoLists(entries, nil), nil
}

// Bare model inventories (such as /v1/models) often expose only IDs. Match recognized
// text model names conservatively; private or new families can declare capabilities.
var chatModelName = regexp.MustCompile("^(?:" + strings.Join([]string{
	`(?:gpt-(?:[456](?:\.\d+)?o?|3\.5-turbo|oss(?:-(?:20b|120b))?)|chatgpt-4o|o[134])(?:-(?:mini|nano|pro|turbo|preview|latest|chat|codex|search|deep|research|astra|sol|terra|luna|[0-9]+))*`,
	`claude-(?:(?:sonnet|haiku|opus|instant)-[0-9]|[0-9].*-(?:sonnet|haiku|opus)).*`,
	`gemini-(?:[1-4](?:\.\d+)?-)?(?:pro|flash|ultra|neon|hydrogen|carbon|argon)(?:-(?:pro|flash|lite|vision|thinking|latest|preview|exp|[0-9]+))*`,
	`deepseek-(?:flash|chat|reasoner|[rv][0-9][a-z0-9.-]*)`,
	`(?:qwen[0-9]|llama-?[0-9]|gemma-?[0-9])(?:\.[0-9]+)?(?:-(?:[0-9]+[bm]|a[0-9]+b|it|instruct|chat|vl|coder|thinking|next|latest|[0-9]+))*`,
	`mistral-(?:large|small|medium|nemo)(?:-(?:latest|instruct|[0-9]+[bt]?|a[0-9]+b))*`,
	`glm-[45](?:\.[0-9]+)?v?(?:-(?:air|flash|plus|turbo|instruct|[0-9]+b|a[0-9]+b))*`,
	`nemotron-3(?:\.[0-9]+)?-(?:nano|super|ultra|bolt|lightning)(?:-(?:omni|vl|reasoning|instruct|[ae]?[0-9]+b))*`,
	`kimi-k[0-9]+(?:\.[0-9]+)?(?:-(?:code|pro|preview|thinking|[0-9]+[bt]|a[0-9]+b))*`,
	`minimax-m[0-9]+(?:\.[0-9]+)?(?:-(?:flash|highspeed|preview))*`,
	`step-[0-9]+(?:\.[0-9]+)?-(?:flash|preview)`,
	`muse-glimmer-[0-9]+b`,
	`laguna-xs-[0-9]+(?:\.[0-9]+)?`,
	`cosmos-reason2-[0-9]+b`,
	`ising-calibration-[0-9]+(?:\.[0-9]+)?-[0-9]+b`,
	`riva-translate-[0-9]+b-instruct-v[0-9]+`,
}, "|") + ")$")

func nameKind(providerID, id string) ModelKind {
	lower := strings.ToLower(id)
	base := lower[strings.LastIndex(lower, "/")+1:]
	switch {
	case IsRerankModel(base):
		return Rerank
	case IsEmbeddingModel(base):
		return Embedding
	case strings.Contains(base, "moderation"), strings.Contains(base, "guard-"), strings.Contains(base, "safetyguard"), strings.Contains(base, "content-safety"):
		return Moderation
	case strings.HasPrefix(base, "veo-"), strings.HasPrefix(base, "sora-"), strings.HasPrefix(base, "genie-"), strings.Contains(base, "text-to-video"):
		return Video
	case strings.Contains(base, "tts"), strings.Contains(base, "audio"), strings.Contains(base, "transcrib"), strings.Contains(base, "realtime"), strings.Contains(base, "-live"), strings.Contains(base, "-asr"), strings.Contains(base, "speech"), strings.Contains(base, "voice"), strings.HasPrefix(base, "whisper"), strings.HasPrefix(base, "lyria-"):
		return Audio
	case strings.Contains(base, "nano-banana"), strings.Contains(base, "-image"), strings.HasPrefix(base, "imagen"), strings.HasPrefix(base, "dall-e"), strings.HasPrefix(base, "flux"):
		return Image
	case strings.Contains(base, "-computer-use"), strings.HasPrefix(base, "gemini-robotics"), strings.HasPrefix(base, "gemini-decision"), strings.HasPrefix(base, "gpt-3.5-turbo-instruct"), strings.HasPrefix(base, "gemini-omni"):
		return Other
	case lower == "bigcode/starcoder2-15b", lower == "fastino/gliner2-pii", lower == "nvidia/ai-synthetic-video-detector":
		return Other
	case !IsChatCapableModel(providerID, id):
		return Other
	}
	// Ollama stores size, quantization, and cloud placement in tags after the family name.
	name, _, _ := strings.Cut(base, ":")
	if chatModelName.MatchString(name) || lower == "openrouter/free" {
		return Chat
	}
	return Unknown
}

func declaredKind(op string) ModelKind {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "chat", "completion", "generatecontent", "streamgeneratecontent", "/api/v1/chat/completions", "/v1/chat/completions", "/v1/messages", "/api/v1/messages", "/v1/responses", "/api/v1/responses":
		return Chat
	case "feature-extraction", "embedding", "embeddings", "embedcontent", "batchembedcontents", "/v1/embeddings", "/api/v1/embeddings":
		return Embedding
	case "reranker", "text-ranking", "rerank", "reranking", "/v1/rerank", "/api/v1/rerank":
		return Rerank
	case "text-to-image", "image", "/v1/images/generations", "/api/v1/images/generations":
		return Image
	case "automatic-speech-recognition", "text-to-speech", "audio", "bidigeneratecontent":
		return Audio
	case "text-to-video", "video", "predictlongrunning":
		return Video
	case "moderation", "/v1/moderations":
		return Moderation
	case "other":
		return Other
	default:
		return Unknown
	}
}

// Some relays list paths, others list endpoint types. Keep only recognized
// names for diagnostics. The list can be partial and says nothing about key
// access or text support, so it never adds a route or changes model grants.
func (item modelCatalogItem) advertisedProtocols() []ir.Protocol {
	var out []ir.Protocol
	add := func(name string) {
		var protocol ir.Protocol
		switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), "/") {
		case "openai", "openai-chat", "chat", "/chat/completions", "/v1/chat/completions", "/api/v1/chat/completions":
			protocol = ir.ProtoOpenAIChat
		case "openai-response", "openai-responses", "responses", "/responses", "/v1/responses", "/api/v1/responses":
			protocol = ir.ProtoOpenAIResp
		case "anthropic", "messages", "/messages", "/v1/messages", "/api/v1/messages":
			protocol = ir.ProtoAnthropic
		case "gemini", "generatecontent", "streamgeneratecontent":
			protocol = ir.ProtoGemini
		default:
			return
		}
		if !slices.Contains(out, protocol) {
			out = append(out, protocol)
		}
	}
	for _, path := range item.Endpoints {
		add(path)
	}
	for _, raw := range []json.RawMessage{item.SupportedEndpoints, item.EndpointTypes} {
		var names []any
		if len(raw) == 0 || json.Unmarshal(raw, &names) != nil {
			continue
		}
		for _, name := range names {
			if value, ok := name.(string); ok {
				add(value)
			}
		}
	}
	return out
}

func describeModel(p *Provider, id string, item modelCatalogItem) ModelInfo {
	m := ModelInfo{ID: id, ProviderID: p.ID, OwnedBy: p.ID, Kind: Unknown, TypeSource: "unknown"}
	m.Task = strings.ToLower(strings.Join(strings.Fields(item.Task), "-"))
	m.SupportedParameters = item.SupportedParameters
	m.AdvertisedProtocols = item.advertisedProtocols()
	if item.Architecture != nil {
		m.InputModalities = item.Architecture.InputModalities
		m.OutputModalities = item.Architecture.OutputModalities
	}
	hint := nameKind(p.ID, id)
	declared := map[ModelKind]bool{}
	explicit, override := p.ModelCapabilities[id]
	if override {
		for _, op := range explicit {
			declared[declaredKind(op)] = true
		}
		if reported := declaredKind(item.Task); reported != Unknown && !declared[reported] {
			m.Task = ""
		}
		m.TypeSource = "config"
	} else {
		var caps []string
		_ = json.Unmarshal(item.Capabilities, &caps)
		ops := append(slices.Clone(item.Methods), item.Endpoints...)
		ops = append(ops, caps...)
		for _, v := range []string{item.Type, item.Task} {
			if declaredKind(v) != Unknown {
				ops = append(ops, v)
			}
		}
		outputs := []string(nil)
		if item.Architecture != nil {
			outputs = item.Architecture.OutputModalities
		}
		for _, op := range ops {
			if kind := declaredKind(op); kind != Unknown {
				declared[kind] = true
			}
		}
		hasText := false
		for _, mod := range outputs {
			if strings.EqualFold(strings.TrimSpace(mod), "text") {
				hasText = true
				if len(ops) == 0 {
					declared[Chat] = true
				}
			} else if kind := declaredKind(mod); kind != Unknown {
				declared[kind] = true
			}
		}
		// Generation endpoints also serve image/audio models; a transport alone does not
		// prove text conversation. Vision input with a text output is conversational.
		declaredType := declaredKind(item.Type)
		if declaredType == Unknown {
			declaredType = declaredKind(item.Task)
		}
		explicitChat := declaredType == Chat || slices.ContainsFunc(caps, func(op string) bool { return declaredKind(op) == Chat })
		if hasText && slices.ContainsFunc(item.Endpoints, func(op string) bool { return declaredKind(op) == Chat }) {
			explicitChat = true
		}
		if (len(outputs) > 0 && !hasText) || (declaredType != Unknown && declaredType != Chat) || (!explicitChat && hint != Chat && hint != Unknown) {
			delete(declared, Chat)
		}
		if len(ops) > 0 || len(outputs) > 0 {
			m.TypeSource = "catalog"
		}
		if len(declared) == 0 && hint != Unknown && (hint != Chat || m.TypeSource == "unknown") {
			declared[hint] = true
			m.TypeSource = "model_id"
		}
	}
	if p.NoChat {
		delete(declared, Chat)
	}
	for _, k := range kindOrder {
		if declared[k] && k != Unknown {
			m.Operations = append(m.Operations, k)
		}
	}
	if len(m.Operations) > 0 {
		m.Kind = m.Operations[0]
	}
	m.TestProfiles = []string{}
	for _, k := range m.Operations {
		switch k {
		case Chat:
			m.TestProfiles = append(m.TestProfiles, string(ir.ProtoOpenAIChat), string(ir.ProtoOpenAIResp), string(ir.ProtoAnthropic), string(ir.ProtoGemini))
		case Embedding:
			if p.SupportsEmbeddings() {
				m.TestProfiles = append(m.TestProfiles, "embeddings")
			}
		case Rerank:
			if p.SupportsRerank() {
				m.TestProfiles = append(m.TestProfiles, "rerank")
			}
		}
	}
	applyPublishedDates(p, &m)
	return m
}

func (p *Provider) staticInventory() []ModelInfo {
	out := make([]ModelInfo, 0, len(p.StaticModels))
	for _, id := range p.StaticModels {
		m := describeModel(p, id, modelCatalogItem{})
		m.Static = true
		out = append(out, m)
	}
	return out
}

// ModelEntries returns a sorted display copy. Routing continues to use catalog and binding order.
func (c *Catalog) ModelEntries(p *Provider) ([]ModelInfo, time.Time, string) {
	snap, lastErr := c.snapshot(p.ID)
	if snap == nil {
		return nil, time.Time{}, lastErr
	}
	out := slices.Clone(snap.inventory)
	today := time.Now().UTC().Format(time.DateOnly)
	for i := range out {
		out[i].Status = out[i].StatusOn(today)
	}
	slices.SortFunc(out, CompareModels)
	return out, snap.fetchedAt, lastErr
}

// ModelDetails looks up an exact native ID, keeping private aliases and lifecycle data backend-scoped.
func (c *Catalog) ModelDetails(p *Provider, id string) ModelInfo {
	if snap, _ := c.snapshot(p.ID); snap != nil {
		if m, ok := snap.byID[id]; ok {
			return m
		}
	}
	m := describeModel(p, id, modelCatalogItem{})
	m.Static = slices.Contains(p.StaticModels, id)
	return m
}

// StatusOn resolves the lifecycle at a UTC calendar date.
func (m ModelInfo) StatusOn(today string) string {
	if m.Status == "retired" || m.Status == "scheduled" {
		return m.Status
	}
	if m.RetiresOn != nil {
		if m.Status != "active" && m.RetiresOn.Event != "endpoint_deprecation" && !m.RetiresOn.Earliest && len(m.RetiresOn.Date) == len(time.DateOnly) && m.RetiresOn.Date <= today {
			return "retired"
		}
		return "scheduled"
	}
	if m.Status != "" {
		return m.Status
	}
	if m.Static {
		return "unknown"
	}
	return "active"
}

// CompareModels orders inventory entries by use, lifecycle, date and natural model ID.
func CompareModels(a, b ModelInfo) int {
	if d := slices.Index(kindOrder, a.Kind) - slices.Index(kindOrder, b.Kind); d != 0 {
		return d
	}
	ranks := [...]string{"active", "scheduled", "unknown", "retired"}
	if d := slices.Index(ranks[:], a.Status) - slices.Index(ranks[:], b.Status); d != 0 {
		return d
	}
	date := func(m ModelInfo) string {
		if m.ListedOn != nil {
			return m.ListedOn.Date
		}
		if m.ReleasedOn != nil {
			return m.ReleasedOn.Date
		}
		return ""
	}
	if d := strings.Compare(date(b), date(a)); d != 0 {
		return d
	}
	return naturalCompare(a.ID, b.ID)
}

func naturalCompare(a, b string) int {
	x, y := strings.ToLower(a), strings.ToLower(b)
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	for len(x) > 0 && len(y) > 0 {
		if digit(x[0]) && digit(y[0]) {
			i, j := 0, 0
			for i < len(x) && digit(x[i]) {
				i++
			}
			for j < len(y) && digit(y[j]) {
				j++
			}
			n, m := strings.TrimLeft(x[:i], "0"), strings.TrimLeft(y[:j], "0")
			if len(n) != len(m) {
				return len(n) - len(m)
			}
			if d := strings.Compare(n, m); d != 0 {
				return d
			}
			x, y = x[i:], y[j:]
		} else {
			if x[0] != y[0] {
				return int(x[0]) - int(y[0])
			}
			x, y = x[1:], y[1:]
		}
	}
	if len(x) != len(y) {
		return len(x) - len(y)
	}
	return strings.Compare(a, b)
}

// InventoryLookup exposes all model kinds to the router used by the test bench.
type InventoryLookup struct{ Catalog *Catalog }

func (v InventoryLookup) HasExactModel(_ context.Context, p *Provider, id string) bool {
	snap, _ := v.Catalog.snapshot(p.ID)
	if snap == nil {
		return false
	}
	_, ok := snap.inv.exact[id]
	return ok
}

func (v InventoryLookup) MatchCanonicalModel(_ context.Context, p *Provider, id string) (string, bool) {
	snap, _ := v.Catalog.snapshot(p.ID)
	if snap == nil {
		return "", false
	}
	return snap.inv.match(id)
}
