package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const WorkersReranker = "@cf/baai/bge-reranker-base"
const workersCatalogSource = "https://developers.cloudflare.com/api/resources/ai/subresources/models/methods/list/"
const workersPageSize = 100

var workersAccountID = regexp.MustCompile("^[0-9a-fA-F]{32}$")
var workersHostedID = regexp.MustCompile("^@cf/[[:alnum:]][[:alnum:]_.-]*/[[:alnum:]][[:alnum:]_.-]*$")

func (p *Provider) IsWorkersAI() bool { return p != nil && p.Preset == "cloudflare" }

func (p *Provider) workersAIBase() string {
	return strings.TrimRight(p.Endpoints.OpenAIChat, "/") + "/accounts/" + p.workersAccount + "/ai"
}

func (p *Provider) workersModelsURL(page int) string {
	return fmt.Sprintf("%s/models/search?source=1&per_page=%d&page=%d", p.workersAIBase(), workersPageSize, page)
}

func (p *Provider) WorkersRerankURL() string { return p.workersAIBase() + "/run/" + WorkersReranker }

// SafeError removes the account identifier from transport diagnostics before they are logged or returned.
func (p *Provider) SafeError(err error) error {
	if p.IsWorkersAI() && p.workersAccount != "" && err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), p.workersAccount, "{account}"))
	}
	return err
}

type workersModel struct {
	Name      string   `json:"name"`
	Source    int      `json:"source"`
	CreatedAt string   `json:"created_at"`
	Tags      []string `json:"tags"`
	Task      struct {
		Name string `json:"name"`
	} `json:"task"`
	Properties []struct {
		ID    string          `json:"property_id"`
		Value json.RawMessage `json:"value"`
	} `json:"properties"`
}

func (m workersModel) eligible() bool {
	if m.Source != 1 || !workersHostedID.MatchString(m.Name) || m.Properties == nil {
		return false
	}
	for _, prop := range m.Properties {
		if prop.ID == "require_workers_paid" && string(prop.Value) != "false" && string(prop.Value) != `"false"` {
			return false
		}
	}
	return true
}

func (m workersModel) kind() ModelKind {
	switch m.Task.Name {
	case "Text Generation":
		if slices.Contains(m.Tags, "moderation") || nameKind("cloudflare", m.Name) == Moderation {
			return Moderation
		}
		return Chat
	case "Text Embeddings":
		return Embedding
	case "Text Classification":
		if m.Name == WorkersReranker {
			return Rerank
		}
	case "Text-to-Image":
		return Image
	case "Text-to-Speech", "Automatic Speech Recognition", "Voice Activity Detection":
		return Audio
	case "Text-to-Video":
		return Video
	}
	return Other
}

func (c *Catalog) workersInventory(ctx context.Context, p *Provider, key string, body []byte) ([]ModelInfo, error) {
	var entries []ModelInfo
	for page := 1; ; page++ {
		var wire struct {
			Success bool           `json:"success"`
			Result  []workersModel `json:"result"`
			Info    struct {
				TotalCount int `json:"total_count"`
			} `json:"result_info"`
		}
		if err := json.Unmarshal(body, &wire); err != nil || !wire.Success || wire.Result == nil {
			return nil, errors.New("invalid Workers AI model catalog")
		}
		for _, row := range wire.Result {
			if !row.eligible() {
				continue
			}
			m := describeModel(p, row.Name, modelCatalogItem{Type: string(row.kind())})
			m.Task = strings.ToLower(strings.Join(strings.Fields(row.Task.Name), "-"))
			m.ListedOn = reportedDate(row.CreatedAt, workersCatalogSource)
			// Model Search also reports timestamps without a time zone. Keep their calendar date.
			if m.ListedOn == nil {
				if listed, err := time.Parse("2006-01-02 15:04:05", row.CreatedAt); err == nil {
					m.ListedOn = reportedDate(listed.Format(time.DateOnly), workersCatalogSource)
				}
			}
			entries = append(entries, m)
		}
		// total_count may include other sources. An empty filtered page is the end.
		if len(wire.Result) == 0 || (wire.Info.TotalCount > 0 && page*workersPageSize >= wire.Info.TotalCount) ||
			(wire.Info.TotalCount == 0 && len(wire.Result) < workersPageSize) {
			return mergeModelInfoLists(entries, nil), nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.workersModelsURL(page+1), nil)
		if err != nil {
			return nil, p.SafeError(err)
		}
		p.ApplyHeaders(req, ir.ProtoOpenAIChat, key)
		resp, err := c.client.Do(req)
		if err != nil {
			return nil, p.SafeError(err)
		}
		body, err = io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err != nil {
			return nil, p.SafeError(err)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, errors.New("Workers AI catalog page returned HTTP " + strconv.Itoa(resp.StatusCode))
		}
	}
}

// CheckWorkersModel also covers explicit provider headers and persisted routes, which can name uncataloged models.
func (c *Catalog) CheckWorkersModel(ctx context.Context, p *Provider, id string, kind ModelKind) *ir.GatewayError {
	return c.CheckWorkersModelScoped(ctx, p, id, kind, DefaultCatalogWait, nil)
}

// CheckWorkersModelScoped can share the server's discovery budget with routing.
func (c *Catalog) CheckWorkersModelScoped(ctx context.Context, p *Provider, id string, kind ModelKind, wait time.Duration, onWait func(WaitEvent)) *ir.GatewayError {
	if !p.IsWorkersAI() {
		return nil
	}
	if workersHostedID.MatchString(id) {
		if c.State(p) == CatalogCold {
			event := c.Await(ctx, []*Provider{p}, "cold", wait)
			if onWait != nil && event.Reason != "" {
				onWait(event)
			}
		} else {
			c.RefreshStale(p)
		}
		return c.checkWorkersCatalog(p, id, kind)
	}
	return ir.NewError(400, "workers_ai_model_unavailable", "model is not in the Cloudflare-hosted free-plan catalog for this operation")
}

func (c *Catalog) checkWorkersCatalog(p *Provider, id string, kind ModelKind) *ir.GatewayError {
	c.mu.RLock()
	slot := c.slots[p.ID]
	catalogReady := slot != nil && slot.attempted && slot.snap != nil && slot.lastErr == ""
	eligible := catalogReady && slices.Contains(slot.snap.byID[id].Operations, kind)
	c.mu.RUnlock()
	if !catalogReady {
		return ir.NewError(503, "workers_ai_catalog_unavailable", "Cloudflare Workers AI eligibility could not be verified")
	}
	if eligible {
		return nil
	}
	return ir.NewError(400, "workers_ai_model_unavailable", "model is not in the Cloudflare-hosted free-plan catalog for this operation")
}
