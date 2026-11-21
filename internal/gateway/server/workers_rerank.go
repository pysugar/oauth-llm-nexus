package server

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

type workersContext struct {
	Text string `json:"text"`
}

type workersRerankRequest struct {
	Query           string            `json:"query"`
	Documents       []json.RawMessage `json:"documents"`
	TopN            *int              `json:"top_n"`
	TopK            *int              `json:"top_k"`
	ReturnDocuments bool              `json:"return_documents"`
}

type rankedDocument struct {
	Index    int             `json:"index"`
	Score    float64         `json:"relevance_score"`
	Document json.RawMessage `json:"document,omitempty"`
}

func (s *Server) workersRerank(r *http.Request, cand router.Candidate, raw []byte, forced bool) ([]byte, *ir.GatewayError) {
	if ge := s.Registry.Catalog().CheckWorkersModel(r.Context(), cand.Provider, cand.UpstreamModel, provider.Rerank); ge != nil {
		return nil, ge
	}
	var req workersRerankRequest
	if err := json.Unmarshal(raw, &req); err != nil || len(req.Documents) == 0 {
		return nil, ir.NewError(400, "invalid_input", "rerank requires a non-empty array of documents")
	}
	if req.TopN != nil && req.TopK != nil && *req.TopN != *req.TopK {
		return nil, ir.NewError(400, "invalid_input", "top_n and top_k must agree")
	}
	limit := len(req.Documents)
	for _, value := range []*int{req.TopN, req.TopK} {
		if value != nil {
			if *value < 1 {
				return nil, ir.NewError(400, "invalid_input", "top_n and top_k must be positive")
			}
			limit = min(limit, *value)
		}
	}
	contexts := make([]workersContext, len(req.Documents))
	for i, doc := range req.Documents {
		var entry workersContext
		if json.Unmarshal(doc, &entry.Text) == nil && entry.Text != "" {
			req.Documents[i], _ = json.Marshal(entry)
		} else if json.Unmarshal(doc, &entry) != nil {
			return nil, ir.NewError(400, "invalid_input", "documents must be strings or objects with text")
		}
		if strings.TrimSpace(entry.Text) == "" {
			return nil, ir.NewError(400, "invalid_input", "document text must be non-empty")
		}
		contexts[i] = entry
	}
	payload, _ := json.Marshal(map[string]any{"query": req.Query, "contexts": contexts, "top_k": limit})
	body, ge := s.postJSONWithKeys(r, cand, ir.ProtoOpenAIChat, cand.Provider.WorkersRerankURL(), payload, forced)
	if ge != nil {
		return nil, ge
	}
	var wire struct {
		Success bool `json:"success"`
		Result  struct {
			Response []struct {
				ID    *int     `json:"id"`
				Score *float64 `json:"score"`
			} `json:"response"`
			Meta struct {
				Metric  string   `json:"cost_metric_name_1"`
				Tokens  int      `json:"cost_metric_value_1"`
				Neurons *float64 `json:"neurons"`
			} `json:"meta"`
		} `json:"result"`
	}
	invalid := ir.NewError(502, "invalid_upstream_response", "Cloudflare Workers AI returned an invalid rerank result")
	if json.Unmarshal(body, &wire) != nil || !wire.Success || len(wire.Result.Response) != limit {
		return nil, invalid
	}
	seen := make(map[int]bool, limit)
	results := make([]rankedDocument, 0, limit)
	for _, item := range wire.Result.Response {
		if item.ID == nil || *item.ID < 0 || *item.ID >= len(req.Documents) || seen[*item.ID] || item.Score == nil {
			return nil, invalid
		}
		seen[*item.ID] = true
		row := rankedDocument{Index: *item.ID, Score: *item.Score}
		if req.ReturnDocuments {
			row.Document = req.Documents[row.Index]
		}
		results = append(results, row)
	}
	slices.SortStableFunc(results, func(a, b rankedDocument) int { return cmp.Compare(b.Score, a.Score) })
	usage := map[string]any{}
	if m := wire.Result.Meta; m.Metric == "input_tokens" {
		usage["total_tokens"] = m.Tokens
	}
	if n := wire.Result.Meta.Neurons; n != nil {
		usage["neurons"] = *n
	}
	response, _ := json.Marshal(map[string]any{"model": cand.UpstreamModel, "results": results, "usage": usage})
	return response, nil
}
