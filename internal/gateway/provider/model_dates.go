package provider

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// Each record covers exact IDs on the named first-party API. Mirrors have their own schedules.
type publishedDates struct {
	host, ids, release, releaseSource, retirement, retirementSource string
	earliest                                                        bool
}

const (
	googleSchedule  = "https://aistudio.google.com/docs/deprecations"
	openAISchedule  = "https://developers.openai.com/api/docs/deprecations"
	openAIChangelog = "https://developers.openai.com/api/docs/changelog"
	openAI41        = "https://openai.com/index/gpt-4-1/"
	voyageBlog      = "https://blog.voyageai.com/"
)

var publications = []publishedDates{
	{"api.deepseek.com", "deepseek-flash", "2026-09-10", "https://api-docs.deepseek.com/updates/", "", "", false},
	{"api.deepseek.com", "deepseek-v4-pro deepseek-v4-flash", "2026-04-24", "https://api-docs.deepseek.com/news/news260424/", "", "", false},
	{"api.deepseek.com", "deepseek-v4-flash-vision-exp", "2026-08-21", "https://api-docs.deepseek.com/updates/", "", "", false},
	{"api.deepseek.com", "deepseek-chat", "", "", "2026-07-24", "https://api-docs.deepseek.com/news/news260424/", false},
	{"api.deepseek.com", "deepseek-reasoner", "2025-01-20", "https://api-docs.deepseek.com/news/news250120/", "2026-07-24", "https://api-docs.deepseek.com/news/news260424/", false},

	{"api.openai.com", "text-embedding-3-small text-embedding-3-large", "2024-01-25", "https://openai.com/index/new-embedding-models-and-api-updates/", "", "", false},
	{"api.openai.com", "gpt-6-luna gpt-6-sol", "2026-09-22", openAIChangelog, "", "", false},
	{"api.openai.com", "gpt-6.1-terra", "2026-10-26", openAIChangelog, "", "", false},
	{"api.openai.com", "gpt-image-2.6-flare gpt-image-2.6-sunburst", "2026-11-04", openAIChangelog, "", "", false},
	{"api.openai.com", "gpt-6.2-sol gpt-6.2-astra", "2026-11-17", openAIChangelog, "", "", false},
	{"api.openai.com", "gpt-4.1 gpt-4.1-mini", "2025-04-14", openAI41, "", "", false},
	{"api.openai.com", "gpt-4.1-2025-04-14 gpt-4.1-mini-2025-04-14", "2025-04-14", openAI41, "2027-01-14", openAISchedule, false},
	{"api.openai.com", "gpt-4.1-nano gpt-4.1-nano-2025-04-14", "2025-04-14", openAI41, "2026-10-23", openAISchedule, false},
	{"api.openai.com", "gpt-4o-mini", "2024-07-18", "https://openai.com/index/gpt-4o-mini-advancing-cost-efficient-intelligence/", "", "", false},
	{"api.openai.com", "gpt-4o-mini-2024-07-18", "2024-07-18", "https://openai.com/index/gpt-4o-mini-advancing-cost-efficient-intelligence/", "2027-01-14", openAISchedule, false},
	{"api.voyageai.com", "voyage-4 voyage-4-large voyage-4-lite", "2026-01-15", voyageBlog + "2026/01/15/voyage-4/", "", "", false},
	{"api.voyageai.com", "voyage-code-4", "2026-08-13", voyageBlog + "2026/08/13/voyage-code-4/", "", "", false},
	{"api.voyageai.com", "voyage-3.5 voyage-3.5-lite", "2025-05-20", voyageBlog + "2025/05/20/voyage-3-5/", "", "", false},
	{"api.voyageai.com", "voyage-3-large", "2025-01-07", voyageBlog + "2025/01/07/voyage-3-large/", "", "", false},
	{"api.voyageai.com", "voyage-code-3", "2024-12-04", voyageBlog + "2024/12/04/voyage-code-3/", "", "", false},
	{"api.voyageai.com", "voyage-finance-2", "2024-06-03", voyageBlog + "2024/06/03/domain-specific-embeddings-finance-edition-voyage-finance-2/", "", "", false},
	{"api.voyageai.com", "voyage-law-2", "2024-04-15", voyageBlog + "2024/04/15/domain-specific-embeddings-and-retrieval-legal-edition-voyage-law-2/", "", "", false},
	{"api.voyageai.com", "rerank-2.5 rerank-2.5-lite", "2025-08-11", voyageBlog + "2025/08/11/rerank-2-5/", "", "", false},
	{"api.voyageai.com", "rerank-3 rerank-3-lite", "2026-09-30", voyageBlog + "2026/09/30/rerank-3/", "", "", false},
}

// Calendar of exact Gemini API model IDs, checked against googleSchedule on 2026-11-20.
var googleCalendar = []struct {
	ids, release, retirement string
	earliest                 bool
}{
	{"gemini-4-neon", "2026-11-18", "", false},
	{"gemini-4-hydrogen", "2026-11-12", "", false},
	{"gemini-decision-1", "2026-11-11", "", false},
	{"gemini-4-carbon", "2026-11-10", "", false},
	{"gemini-omni-1.2-flash", "2026-11-05", "", false},
	{"gemini-4-argon", "2026-10-13", "", false},
	{"gemini-nano-banana-2.1", "2026-10-06", "", false},
	{"gemini-3.8-flash-lite-tts gemini-3.8-flash-tts", "2026-09-22", "", false},
	{"gemini-3.8-live gemini-3.8-live-extended-thinking", "2026-09-15", "", false},
	{"lyria-3.5", "2026-09-03", "", false},
	{"gemini-3.8-flash", "2026-09-02", "", false},
	{"gemini-omni-1.1-flash", "2026-08-27", "2026-12-03", true},
	{"gemini-3.7-flash", "2026-08-13", "", false},
	{"gemini-3.5-transcribe gemini-3.5-transcribe-live", "2026-08", "", false},
	{"gemini-robotics-er-2-preview gemini-robotics-er-2-streaming-preview", "2026-07-30", "", false},
	{"gemini-3.5-flash-lite gemini-3.6-flash", "2026-07-21", "", false},
	{"gemini-omni-flash-preview", "2026-06-30", "2026-10-22", false},
	{"gemini-3.1-flash-lite-image", "2026-06-30", "", false},
	{"gemini-3.5-live-translate-preview", "2026-06", "", false},
	{"gemini-3-pro-image gemini-3.1-flash-image", "2026-05-28", "", false},
	{"gemini-3.5-flash", "2026-05-19", "", false},
	{"gemini-3.1-flash-lite", "2026-05-07", "2027-05-07", true},
	{"gemini-embedding-2", "2026-04-22", "", false},
	{"gemini-robotics-er-1.6-preview", "2026-04-14", "2026-08-31", false},
	{"veo-3.1-lite-generate-preview", "2026-03-31", "2026-10-22", false},
	{"lyria-3-clip-preview lyria-3-pro-preview", "2026-03-25", "", false},
	{"gemini-3.1-flash-live-preview", "2026-03-11", "", false},
	{"gemini-embedding-2-preview", "2026-03-10", "2026-11-06", false},
	{"gemini-3.1-flash-lite-preview", "2026-03-03", "2026-05-25", false},
	{"gemini-3.1-flash-tts-preview", "2026-02-26", "2026-12-18", true},
	{"gemini-3.1-flash-image-preview", "2026-02-26", "2026-06-25", false},
	{"gemini-3.1-pro-preview", "2026-02-19", "", false},
	{"gemini-3-flash-preview", "2025-12-17", "", false},
	{"gemini-2.5-flash-native-audio-preview-12-2025", "2025-12-12", "2027-03-31", true},
	{"gemini-3-pro-image-preview", "2025-11-20", "2026-06-25", false},
	{"gemini-3-pro-preview", "2025-11-18", "2026-03-09", false},
	{"veo-3.1-fast-generate-preview veo-3.1-generate-preview", "2025-10-15", "2026-10-22", false},
	{"gemini-2.5-computer-use-preview-10-2025", "2025-10-07", "2026-07-28", false},
	{"gemini-2.5-flash-image", "2025-10-02", "2027-03-15", true},
	{"gemini-robotics-er-1.5-preview", "2025-09-25", "2026-04-30", false},
	{"gemini-2.5-flash-lite-preview-09-2025", "2025-09-25", "2026-03-31", false},
	{"gemini-2.5-flash-preview-09-2025", "2025-09-25", "2026-02-17", false},
	{"veo-3.0-fast-generate-001 veo-3.0-generate-001", "2025-09-09", "2026-06-30", false},
	{"veo-3.0-fast-generate-preview veo-3.0-generate-preview", "2025-07-31", "2025-11-12", false},
	{"gemini-2.5-flash-lite", "2025-07-22", "", false},
	{"gemini-embedding-001", "2025-07-14", "2028-05-14", true},
	{"imagen-4.0-fast-generate-001 imagen-4.0-generate-001 imagen-4.0-ultra-generate-001", "2025-06-24", "2026-08-17", false},
	{"imagen-4.0-generate-preview-06-06 imagen-4.0-ultra-generate-preview-06-06", "2025-06-24", "2026-02-17", false},
	{"gemini-2.5-flash gemini-2.5-pro", "2025-06-17", "2026-12-01", true},
	{"gemini-live-2.5-flash-preview", "2025-06-17", "2025-12-09", false},
	{"gemini-2.5-pro-preview-06-05", "2025-06-05", "2025-12-02", false},
	{"gemini-2.5-flash-preview-tts gemini-2.5-pro-preview-tts", "2025-05-20", "2026-12-18", true},
	{"gemini-2.5-flash-preview-05-20", "2025-05-20", "2025-11-18", false},
	{"lyria-realtime-exp", "2025-05-20", "", false},
	{"gemini-2.5-flash-image-preview", "2025-05-07", "2026-01-15", false},
	{"gemini-2.0-flash-preview-image-generation", "2025-05-07", "2025-11-14", false},
	{"gemini-2.5-pro-preview-05-06", "2025-05-06", "2025-12-02", false},
	{"veo-2.0-generate-001", "2025-04-09", "2026-06-30", false},
	{"gemini-2.0-flash-live-001", "2025-04-09", "2025-12-09", false},
	{"gemini-2.5-pro-preview-03-25", "2025-03-03", "2025-12-02", false},
	{"gemini-2.0-flash-lite gemini-2.0-flash-lite-001", "2025-02-25", "2026-06-01", false},
	{"imagen-3.0-generate-002", "2025-02-06", "2025-11-10", false},
	{"gemini-2.0-flash gemini-2.0-flash-001", "2025-02-05", "2026-06-01", false},
	{"gemini-2.0-flash-lite-preview gemini-2.0-flash-lite-preview-02-05", "2025-02-05", "2025-12-09", false},
	{"text-embedding-004", "2024-04-09", "2026-01-14", false},
	{"embedding-001", "2024-04-09", "2025-10-30", false},
	{"embedding-gecko-001 gemini-embedding-exp gemini-embedding-exp-03-07", "", "2025-10-30", false},
}

var datesByHost = func() map[string]map[string]publishedDates {
	out := make(map[string]map[string]publishedDates)
	rows := append([]publishedDates(nil), publications...)
	for _, g := range googleCalendar {
		rows = append(rows, publishedDates{"generativelanguage.googleapis.com", g.ids, g.release, googleSchedule, g.retirement, googleSchedule, g.earliest})
	}
	for _, row := range rows {
		if out[row.host] == nil {
			out[row.host] = make(map[string]publishedDates)
		}
		for _, id := range strings.Fields(row.ids) {
			out[row.host][id] = row
		}
	}
	return out
}()

// CatalogHost identifies the HTTPS origin used for provider-specific model facts.
func (p *Provider) CatalogHost() string {
	endpoint, _ := p.ModelsListURL()
	if endpoint == "" {
		endpoint = p.BaseURL()
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func applyPublishedDates(p *Provider, m *ModelInfo) {
	d, ok := datesByHost[p.CatalogHost()][m.ID]
	if !ok {
		return
	}
	if d.release != "" {
		m.ReleasedOn = &ModelDate{Date: d.release, Source: d.releaseSource}
	}
	if d.retirement != "" {
		m.RetiresOn = &ModelDate{Date: d.retirement, Source: d.retirementSource, Earliest: d.earliest}
	}
}

func reportedDate(value, source string) *ModelDate {
	if month, err := time.Parse("2006-01", value); err == nil && month.Unix() > 0 {
		return &ModelDate{Date: value, Source: source}
	}
	for _, format := range []string{time.DateOnly, time.RFC3339} {
		if t, err := time.Parse(format, value); err == nil && t.Unix() > 0 {
			d := &ModelDate{Date: t.UTC().Format(time.DateOnly), Source: source}
			if format == time.RFC3339 {
				d.timestamp = t.UTC().Format(time.RFC3339Nano)
			}
			return d
		}
	}
	return nil
}

func applyCatalogDates(p *Provider, item modelCatalogItem, m *ModelInfo) {
	// Private endpoint URLs may contain credentials. Attribute their explicit metadata
	// to the registered backend without publishing the configured URL.
	var created int64
	if json.Unmarshal(item.Created, &created) == nil && created > 0 && created <= 253402300799 {
		m.Created = created
	}
	source := "provider:" + p.ID + "/models"
	switch p.CatalogHost() {
	case "api.anthropic.com":
		source = "https://platform.claude.com/docs/en/api/models/list"
		if d := reportedDate(item.CreatedAt, source); d != nil {
			m.ReleasedOn = d
		}
	case "openrouter.ai":
		source = "https://openrouter.ai/docs/guides/overview/models"
		if m.Created > 0 {
			m.ListedOn = reportedDate(time.Unix(m.Created, 0).UTC().Format(time.DateOnly), source)
		}
		if d := reportedDate(item.Expiration, source); d != nil {
			d.Event = "endpoint_deprecation"
			m.RetiresOn = d
		}
	case "api.openai.com":
		source = "https://developers.openai.com/api/reference/resources/models/methods/list"
	}
	if d := reportedDate(item.ReleasedOn, source); d != nil {
		m.ReleasedOn = d
	}
	if d := reportedDate(item.ListedOn, source); d != nil {
		m.ListedOn = d
	}
	for _, v := range []string{item.RetiresAt, item.Shutdown} {
		if d := reportedDate(v, source); d != nil {
			m.RetiresOn = d
			break
		}
	}
	switch item.Lifecycle {
	case "active", "retired":
		m.Status = item.Lifecycle
	case "deprecated":
		m.Status = "scheduled"
	}
}
