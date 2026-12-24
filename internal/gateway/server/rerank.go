package server

import (
	"encoding/json"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"net/http"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

// HandleRerank serves the common documents-based rerank API, translating Workers AI's native format.
func (s *Server) HandleRerank(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	errCodec := codecs.MustFor(ir.ProtoOpenAIChat)
	r, _ = withCall(w, r, "rerank", ir.ProtoOpenAIChat)
	rawBody, err := readBodyLimited(r.Body, maxRequestBodyBytes)
	if err != nil {
		s.writeError(w, errCodec, ir.NewError(400, "read_body_failed", err.Error()))
		return
	}
	var req struct {
		Model     string          `json:"model"`
		Query     string          `json:"query"`
		Documents json.RawMessage `json:"documents"`
	}
	if err := json.Unmarshal(rawBody, &req); err != nil {
		s.writeError(w, errCodec, ir.NewError(400, "invalid_json", "invalid rerank request JSON: "+err.Error()))
		return
	}
	req.Model = strings.TrimSpace(req.Model)
	if strings.TrimSpace(req.Query) == "" || len(req.Documents) == 0 || string(req.Documents) == "null" {
		s.writeError(w, errCodec, ir.NewError(400, "missing_input", "query and documents are required"))
		return
	}

	plan, ge := s.planExecution(w, r, provider.Rerank, req.Model, nil)
	if ge != nil {
		s.refuse(w, r, errCodec, "", req.Model, nil, start, ge)
		return
	}

	var lastErr *ir.GatewayError
	var lastProvider string
	for _, cand := range plan.Candidates {
		lastProvider = cand.Provider.ID
		body, route, attemptErr := s.attemptRerank(r, cand, rawBody, plan.Forced)
		if attemptErr == nil {
			setProvenanceHeaders(w, cand, route)
			callFrom(r).Route = route
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			tokens := rerankTokens(body)
			s.recordSuccess(r, cand.Provider.ID, req.Model, http.StatusOK, time.Since(start), ir.Usage{InputTokens: tokens})
			// Documents are not masked, so the log gets how the call went without its bodies.
			s.logMonitorSuccess(r, req.Model, attemptOutcome{ProviderID: cand.Provider.ID, UpstreamModel: cand.UpstreamModel, InputTokens: tokens}, nil, start)
			return
		}
		lastErr = attemptErr
		if attemptErr.HTTPStatus == 499 {
			break
		}
		if action, _ := router.ClassifyGatewayError(attemptErr); !action.Failover || plan.Forced {
			break
		}
	}
	if lastErr == nil {
		lastErr = ir.NewError(502, "all_attempts_failed", "all rerank backend candidates failed")
	}
	s.refuse(w, r, errCodec, lastProvider, req.Model, nil, start, lastErr)
}

func (s *Server) attemptRerank(r *http.Request, cand routing.Candidate, raw []byte, forced bool) ([]byte, string, *ir.GatewayError) {
	if cand.Provider.IsWorkersAI() {
		body, ge := s.workersRerank(r, cand, raw, forced)
		return body, "translated:workers-ai", ge
	}
	payload, err := codec.RewriteModelJSON(raw, cand.UpstreamModel)
	if err != nil {
		return nil, "", ir.NewError(400, "invalid_json", err.Error())
	}
	endpoint := strings.TrimSpace(cand.Provider.Endpoints.Rerank)
	if endpoint == "" {
		endpoint = strings.TrimRight(strings.TrimSpace(cand.Provider.EndpointFor(ir.ProtoOpenAIChat)), "/") + "/rerank"
	}
	body, ge := s.postJSONWithKeys(r, cand, ir.ProtoOpenAIChat, endpoint, payload, forced)
	return body, "passthrough", ge
}

// rerankTokens reads usage from Voyage/Jina (usage.total_tokens) or Cohere (billed search units).
func rerankTokens(body []byte) int {
	var probe struct {
		Usage struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
		Meta struct {
			BilledUnits struct {
				SearchUnits int `json:"search_units"`
			} `json:"billed_units"`
		} `json:"meta"`
	}
	_ = json.Unmarshal(body, &probe)
	if probe.Usage.TotalTokens > 0 {
		return probe.Usage.TotalTokens
	}
	return probe.Meta.BilledUnits.SearchUnits
}
