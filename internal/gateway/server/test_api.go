package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const (
	testTimeout                   = 45 * time.Second
	defaultToolPrompt             = "Check the weather in Tokyo using the get_weather tool."
	testEmbeddings    ir.Protocol = "embeddings"
	testRerank        ir.Protocol = "rerank"
)

type gatewayTestRequest struct {
	Native           bool   `json:"native,omitempty"`
	ExpectedProvider string `json:"expected_provider,omitempty"`
	ExpectedModel    string `json:"expected_model,omitempty"`
	CandidateID      uint   `json:"candidate_id,omitempty"`
	Protocol         string `json:"protocol"`
	Model            string `json:"model"`
	Provider         string `json:"provider,omitempty"`
	Prompt           string `json:"prompt,omitempty"`
	Stream           bool   `json:"stream,omitempty"`
	Tools            bool   `json:"tools,omitempty"`
}

type gatewayTestResponse struct {
	RouteUS           *int64 `json:"route_us"`
	CatalogWaitMS     int64  `json:"catalog_wait_ms"`
	Kind              string `json:"kind,omitempty"`
	Code              string `json:"code,omitempty"`
	OK                bool   `json:"ok"`
	Protocol          string `json:"protocol"`
	Path              string `json:"path"`
	Model             string `json:"model"`
	RequestedProvider string `json:"requested_provider,omitempty"`
	Provider          string `json:"provider,omitempty"`
	UpstreamModel     string `json:"upstream_model,omitempty"`
	Route             string `json:"route,omitempty"`
	RouteSource       string `json:"route_source,omitempty"`
	StatusCode        int    `json:"status_code"`
	DurationMS        int64  `json:"duration_ms"`
	Summary           string `json:"summary"`
	Text              string `json:"text,omitempty"`
	FinishReason      string `json:"finish_reason,omitempty"`
	Usage             any    `json:"usage,omitempty"`
	RequestPayload    string `json:"request_payload,omitempty"`
	Snippet           string `json:"snippet,omitempty"`
	Error             string `json:"error,omitempty"`
}

// HandleGatewayTest serves POST /api/gateway/test and executes an internal request
// through the live gateway handlers across OpenAI Chat, OpenAI Responses, Anthropic Messages,
// or Gemini protocols so callers and the Dashboard can verify compatibility end-to-end.
func (s *Server) HandleGatewayTest(w http.ResponseWriter, r *http.Request) {
	var req gatewayTestRequest
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json request body"})
			return
		}
	}

	req.Model = strings.TrimSpace(req.Model)
	if req.Model == "" {
		req.Model = strings.TrimSpace(r.URL.Query().Get("model"))
	}
	if req.Protocol == "" {
		req.Protocol = strings.TrimSpace(r.URL.Query().Get("protocol"))
	}
	if req.Provider == "" {
		req.Provider = strings.TrimSpace(r.URL.Query().Get("provider"))
	}
	if req.Model == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "model is required"})
		return
	}

	proto, err := normalizeTestProtocol(req.Protocol)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	plan, ge := s.modelTestPlan(ctx, req.Model, req.Provider, req.Native, req.CandidateID)
	res := gatewayTestResponse{Model: req.Model, RequestedProvider: req.Provider, Protocol: string(proto)}
	if ge != nil {
		res.Code, res.StatusCode, res.Error = ge.Code, ge.HTTPStatus, ge.Message
		writeJSON(w, http.StatusOK, res)
		return
	}
	res.Kind, res.Provider, res.UpstreamModel = string(plan.Kind), plan.Provider, plan.UpstreamModel
	if (req.ExpectedProvider != "" && req.ExpectedProvider != plan.Provider) || (req.ExpectedModel != "" && req.ExpectedModel != plan.UpstreamModel) {
		res.Code, res.StatusCode, res.Error = "test_target_changed", 409, "the test target changed; select the model again"
		writeJSON(w, http.StatusConflict, res)
		return
	}
	if proto == "" && len(plan.Profiles) > 0 {
		proto = ir.Protocol(plan.Profiles[0])
	}
	res.Protocol = string(proto)
	aux := proto == testEmbeddings || proto == testRerank
	if !slices.Contains(plan.Profiles, string(proto)) || (aux && (req.Stream || req.Tools)) {
		res.Code, res.StatusCode, res.Error = "not_applicable", 422, "the selected test or mode does not apply to this model"
		writeJSON(w, http.StatusUnprocessableEntity, res)
		return
	}

	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		if req.Tools {
			prompt = defaultToolPrompt
		} else {
			prompt = "Reply briefly with OK."
		}
	}

	path, payload, err := buildTestPayload(proto, plan, prompt, req.Stream, req.Tools)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	ctx = context.WithValue(ctx, probeTargetKey{}, plan)

	subReq := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload)).WithContext(ctx)
	// Preserve the origin of the request that triggered this in-process probe.
	subReq.RemoteAddr = r.RemoteAddr
	if agent := r.UserAgent(); agent != "" {
		subReq.Header.Set("User-Agent", agent)
	}
	subReq.Header.Set("Content-Type", "application/json")
	if proto == ir.ProtoAnthropic {
		subReq.Header.Set("anthropic-version", "2023-06-01")
	}
	if req.Provider != "" {
		subReq.Header.Set("X-Nexus-Provider", req.Provider)
	}

	rec := httptest.NewRecorder()
	start := time.Now()
	switch proto {
	case testEmbeddings:
		s.HandleOpenAIEmbeddings(rec, subReq)
	case testRerank:
		s.HandleRerank(rec, subReq)
	case ir.ProtoOpenAIChat:
		s.HandleOpenAIChat(rec, subReq)
	case ir.ProtoOpenAIResp:
		s.HandleOpenAIResponses(rec, subReq)
	case ir.ProtoAnthropic:
		s.HandleAnthropicMessages(rec, subReq)
	case ir.ProtoGemini:
		s.HandleGeminiModels(rec, subReq)
	}
	durMS := time.Since(start).Milliseconds()

	rawBody := rec.Body.Bytes()
	res = gatewayTestResponse{
		Kind:              string(plan.Kind),
		OK:                rec.Code >= 200 && rec.Code < 300,
		Protocol:          string(proto),
		Path:              path,
		Model:             req.Model,
		RequestedProvider: req.Provider,
		Provider:          rec.Header().Get("X-Nexus-Provider"),
		UpstreamModel:     rec.Header().Get("X-Nexus-Upstream-Model"),
		Route:             rec.Header().Get("X-Nexus-Route"),
		RouteSource:       rec.Header().Get("X-Nexus-Route-Source"),
		StatusCode:        rec.Code,
		DurationMS:        durMS,
		RequestPayload:    truncateText(string(payload), 2048),
		Snippet:           truncateText(strings.TrimSpace(string(rawBody)), 4096),
	}

	if ci := plan.call; ci != nil && ci.routeDuration != nil {
		us := ci.routeDuration.Microseconds()
		res.RouteUS = &us
		res.CatalogWaitMS = ci.catalogWait.Milliseconds()
	}
	if res.Provider == "" {
		res.Provider = plan.Provider
	}
	if res.UpstreamModel == "" {
		res.UpstreamModel = plan.UpstreamModel
	}
	checkTestResponse(proto, rawBody, req, &res)
	if res.OK {
		if res.Provider != "" {
			res.Summary = "HTTP " + itoa(res.StatusCode) + " via " + res.Provider
		} else {
			res.Summary = "HTTP " + itoa(res.StatusCode)
		}
	} else {
		if res.Error != "" {
			res.Summary = "HTTP " + itoa(res.StatusCode) + ": " + res.Error
		} else {
			res.Summary = "HTTP " + itoa(res.StatusCode)
		}
	}

	writeJSON(w, http.StatusOK, res)
}

func normalizeTestProtocol(raw string) (ir.Protocol, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return "", nil
	case "embeddings", "embedding":
		return testEmbeddings, nil
	case "rerank":
		return testRerank, nil
	case "openai-chat", "openai_chat", "chat", "openai":
		return ir.ProtoOpenAIChat, nil
	case "openai-responses", "openai_responses", "responses":
		return ir.ProtoOpenAIResp, nil
	case "anthropic", "anthropic-messages", "anthropic_messages", "messages", "claude":
		return ir.ProtoAnthropic, nil
	case "gemini", "gemini-api", "gemini_api", "genai":
		return ir.ProtoGemini, nil
	default:
		return "", ir.NewError(400, "unsupported_protocol", "unsupported protocol: "+raw)
	}
}

func buildTestPayload(proto ir.Protocol, plan *modelTestPlan, prompt string, stream, withTools bool) (string, []byte, error) {
	model := plan.Model
	toolParams := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"city": map[string]any{"type": "string", "description": "City name"},
		},
		"required": []string{"city"},
	}

	switch proto {
	case testEmbeddings:
		b, err := json.Marshal(map[string]any{"model": model, "input": []string{"An apple is a fruit.", "A bicycle has two wheels."}, "input_type": "query"})
		return "/v1/embeddings", b, err
	case testRerank:
		limit := "top_n"
		if plan.candidate.Provider.Preset == "voyage" || plan.Provider == "voyage" {
			limit = "top_k"
		}
		b, err := json.Marshal(map[string]any{limit: 2, "model": model, "query": "What is the capital of France?", "documents": []string{"Bicycles have two wheels.", "Paris is the capital of France."}})
		return "/v1/rerank", b, err
	case ir.ProtoOpenAIChat:
		body := map[string]any{
			"model":      model,
			"messages":   []map[string]any{{"role": "user", "content": prompt}},
			"max_tokens": 256,
			"stream":     stream,
		}
		if withTools {
			body["tools"] = []map[string]any{{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Get weather for a city",
					"parameters":  toolParams,
				},
			}}
		}
		b, err := json.Marshal(body)
		return "/v1/chat/completions", b, err

	case ir.ProtoOpenAIResp:
		body := map[string]any{
			"model":             model,
			"input":             prompt,
			"max_output_tokens": 256,
			"stream":            stream,
		}
		if withTools {
			body["tools"] = []map[string]any{{
				"type":        "function",
				"name":        "get_weather",
				"description": "Get weather for a city",
				"parameters":  toolParams,
			}}
		}
		b, err := json.Marshal(body)
		return "/v1/responses", b, err

	case ir.ProtoAnthropic:
		body := map[string]any{
			"model":      model,
			"max_tokens": 256,
			"messages":   []map[string]any{{"role": "user", "content": prompt}},
			"stream":     stream,
		}
		if withTools {
			body["tools"] = []map[string]any{{
				"name":         "get_weather",
				"description":  "Get weather for a city",
				"input_schema": toolParams,
			}}
		}
		b, err := json.Marshal(body)
		return "/anthropic/v1/messages", b, err

	case ir.ProtoGemini:
		action := "generateContent"
		if stream {
			action = "streamGenerateContent"
		}
		body := map[string]any{
			"contents": []map[string]any{
				{"role": "user", "parts": []map[string]any{{"text": prompt}}},
			},
			"generationConfig": map[string]any{"maxOutputTokens": 256},
		}
		if withTools {
			body["tools"] = []map[string]any{{
				"functionDeclarations": []map[string]any{{
					"name":        "get_weather",
					"description": "Get weather for a city",
					"parameters":  toolParams,
				}},
			}}
		}
		b, err := json.Marshal(body)
		return "/v1beta/models/" + url.PathEscape(model) + ":" + action, b, err

	default:
		return "", nil, ir.NewError(400, "unsupported_protocol", "unsupported protocol")
	}
}

func truncateText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
