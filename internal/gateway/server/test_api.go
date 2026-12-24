package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const (
	planTimeout                = 45 * time.Second
	testTimeout                = 3 * time.Minute // a long answer from a thinking model
	testMaxTokens              = 8192
	testEmbeddings ir.Protocol = "embeddings"
	testRerank     ir.Protocol = "rerank"
)

// gatewayTestRequest names a target and what to send it: the message made of Prompt, System, Image,
// Effort and Tool; or a capability check; or the body of an earlier request.
type gatewayTestRequest struct {
	Native           bool   `json:"native,omitempty"`
	ExpectedProvider string `json:"expected_provider,omitempty"`
	ExpectedModel    string `json:"expected_model,omitempty"`
	CandidateID      uint   `json:"candidate_id,omitempty"`
	Protocol         string `json:"protocol"`
	Model            string `json:"model"`
	Provider         string `json:"provider,omitempty"`
	Prompt           string `json:"prompt,omitempty"`
	System           string `json:"system,omitempty"`
	Image            string `json:"image,omitempty"` // data URL
	Effort           string `json:"effort,omitempty"`
	Tool             string `json:"tool,omitempty"` // the sample tool to offer: "function" or "custom"
	Stream           bool   `json:"stream,omitempty"`
	Check            string `json:"check,omitempty"`  // a capability from modelChecks; its result is kept
	Replay           string `json:"replay,omitempty"` // request ID whose logged body is sent again
}

type gatewayTestResponse struct {
	RouteUS           *int64         `json:"route_us"`
	CatalogWaitMS     int64          `json:"catalog_wait_ms"`
	Kind              string         `json:"kind,omitempty"`
	Code              string         `json:"code,omitempty"`
	OK                bool           `json:"ok"`
	Protocol          string         `json:"protocol"`
	Path              string         `json:"path"`
	Model             string         `json:"model"`
	RequestedProvider string         `json:"requested_provider,omitempty"`
	Provider          string         `json:"provider,omitempty"`
	UpstreamModel     string         `json:"upstream_model,omitempty"`
	Route             string         `json:"route,omitempty"`
	RouteSource       string         `json:"route_source,omitempty"`
	StatusCode        int            `json:"status_code"`
	DurationMS        int64          `json:"duration_ms"`
	Summary           string         `json:"summary"`
	Text              string         `json:"text,omitempty"`
	ToolCalls         []testToolCall `json:"tool_calls,omitempty"`
	FinishReason      string         `json:"finish_reason,omitempty"`
	Usage             any            `json:"usage,omitempty"`
	RequestPayload    string         `json:"request_payload,omitempty"`
	Snippet           string         `json:"snippet,omitempty"`
	Error             string         `json:"error,omitempty"`
	// Request is the call as the ledger has it: tokens, cost, first-token time. Conversion lists what
	// translation changed in it.
	Request    *requestRow     `json:"request,omitempty"`
	Conversion []ir.Conversion `json:"conversion,omitempty"`
}

type testToolCall struct {
	Name string `json:"name"`
	Args string `json:"args"`
}

// HandleGatewayTest serves POST /api/gateway/test and executes an internal request
// through the live gateway handlers across OpenAI Chat, OpenAI Responses, Anthropic Messages,
// or Gemini protocols so callers and the Dashboard can verify compatibility end-to-end.
func (s *Server) HandleGatewayTest(w http.ResponseWriter, r *http.Request) {
	var req gatewayTestRequest
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&req); err != nil {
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

	var sample *ir.Request
	var check *modelCheck
	switch {
	case req.Check != "":
		if check = findCheck(req.Check); check == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown check " + req.Check})
			return
		}
		sample, req.Stream = check.request(), true
	case req.Replay == "":
		if sample, err = req.sample(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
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
	if !slices.Contains(plan.Profiles, string(proto)) || aux && (req.Stream || req.Replay != "") || check != nil && !slices.Contains(check.Protocols, proto) {
		res.Code, res.StatusCode, res.Error = "not_applicable", 422, "the selected test or mode does not apply to this model"
		writeJSON(w, http.StatusUnprocessableEntity, res)
		return
	}

	var path string
	var payload []byte
	switch {
	case aux:
		path, payload, err = auxTestPayload(proto, plan)
	case req.Replay != "":
		path, payload, req.Stream, err = s.replayPayload(req.Replay, proto, plan.Model)
	default:
		path, payload, err = chatTestPayload(proto, sample, plan.Model, req.Stream)
	}
	if err != nil {
		res.Code, res.StatusCode, res.Error = "test_not_sent", 422, err.Error()
		writeJSON(w, http.StatusUnprocessableEntity, res)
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

	if ci := plan.call; ci != nil {
		if ci.routeDuration != nil {
			us := ci.routeDuration.Microseconds()
			res.RouteUS = &us
			res.CatalogWaitMS = ci.catalogWait.Milliseconds()
		}
		res.Conversion = ci.conversion
		if ci.record != nil {
			row := s.requestRow(*ci.record)
			res.Request = &row
		}
	}
	if res.Provider == "" {
		res.Provider = plan.Provider
	}
	if res.UpstreamModel == "" {
		res.UpstreamModel = plan.UpstreamModel
	}
	checkTestResponse(proto, rawBody, req.Stream, check, &res)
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

	if check != nil && r.Context().Err() == nil {
		s.saveCheck(check.ID, plan, &res)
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

// sample is the message to try as a protocol-neutral request.
func (req gatewayTestRequest) sample() (*ir.Request, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		prompt = textCheckPrompt
	}
	parts := []ir.Part{{Kind: ir.KindText, Text: prompt}}
	if req.Image != "" {
		mime, data, ok := codec.DecodeDataURL(req.Image)
		if !ok || !strings.HasPrefix(mime, "image/") {
			return nil, errors.New("image must be a data URL of an image")
		}
		parts = append(parts, ir.Part{Kind: ir.KindImage, Mime: mime, Data: data})
	}
	out := &ir.Request{Messages: []ir.Message{{Role: ir.RoleUser, Parts: parts}}, MaxTokens: testMaxTokens}
	if system := strings.TrimSpace(req.System); system != "" {
		out.System = []ir.Part{{Kind: ir.KindText, Text: system}}
	}
	if effort := ir.NormalizeEffort(req.Effort); effort != "" {
		out.Reasoning = ir.Reasoning{Effort: effort, Raw: true}
	}
	switch req.Tool {
	case "":
	case "function":
		out.Tools = []ir.Tool{weatherTool}
	case "custom":
		out.Tools = []ir.Tool{noteTool}
	default:
		return nil, errors.New("tool must be function or custom")
	}
	return out, nil
}

// nativeModels stand in for the tested model while a body is written, so that it takes the form the
// protocol's own clients send instead of one adapted to another vendor's model.
var nativeModels = map[ir.Protocol]string{
	ir.ProtoOpenAIChat: "gpt-6-luna", ir.ProtoOpenAIResp: "gpt-6-luna", ir.ProtoAnthropic: "claude-opus-5-6", ir.ProtoGemini: "gemini-4-hydrogen",
}

// chatTestPayload writes req the way a client of proto does and says where the client sends it.
func chatTestPayload(proto ir.Protocol, req *ir.Request, model string, stream bool) (string, []byte, error) {
	body, ge := codecs.MustFor(proto).BuildRequest(req, nativeModels[proto], stream, codec.Quirks{})
	if ge != nil {
		return "", nil, ge
	}
	if proto == ir.ProtoOpenAIChat && len(req.Tools) == 1 && req.Tools[0].Client.Type == ir.ToolCustom {
		// Toward an upstream the codec turns custom tools into functions; a client declares them as such.
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			return "", nil, err
		}
		tool := map[string]string{"name": req.Tools[0].Name, "description": req.Tools[0].Description}
		fields["tools"], _ = json.Marshal([]any{map[string]any{"type": "custom", "custom": tool}})
		body, _ = json.Marshal(fields)
	}
	return clientRequest(proto, body, model, stream)
}

// clientRequest puts model into a client body of proto and returns the path that takes it.
func clientRequest(proto ir.Protocol, body []byte, model string, stream bool) (string, []byte, error) {
	if proto == ir.ProtoGemini {
		action := "generateContent"
		if stream {
			action = "streamGenerateContent"
		}
		return "/v1beta/models/" + url.PathEscape(model) + ":" + action, body, nil
	}
	body, err := codec.RewriteModelJSON(body, model)
	return map[ir.Protocol]string{ir.ProtoOpenAIChat: "/v1/chat/completions", ir.ProtoOpenAIResp: "/v1/responses", ir.ProtoAnthropic: "/anthropic/v1/messages"}[proto], body, err
}

// replayPayload is the logged body of request id, addressed to model. The body decides whether the
// reply streams; proto must be the protocol it was written in.
func (s *Server) replayPayload(id string, proto ir.Protocol, model string) (path string, body []byte, stream bool, err error) {
	var entry *models.RequestLog
	if s.Monitor != nil {
		entry = s.Monitor.Get(id)
	}
	if entry == nil || entry.RequestBody == "" {
		return "", nil, false, errors.New("the body of this request was not kept")
	}
	var wire struct {
		Stream bool `json:"stream"`
	}
	if json.Unmarshal([]byte(entry.RequestBody), &wire) != nil {
		return "", nil, false, errors.New("only part of this request's body was kept, so it cannot be sent again")
	}
	if written, ok := protocolOfPath(entry.URL); !ok || written != proto {
		return "", nil, false, errors.New("this request was written for another protocol")
	}
	stream = wire.Stream || strings.Contains(entry.URL, ":streamGenerateContent")
	path, body, err = clientRequest(proto, []byte(entry.RequestBody), model, stream)
	return path, body, stream, err
}

// protocolOfPath tells which client protocol a chat request's address belongs to.
func protocolOfPath(address string) (ir.Protocol, bool) {
	path, _, _ := strings.Cut(address, "?")
	switch {
	case strings.HasSuffix(path, "/chat/completions"):
		return ir.ProtoOpenAIChat, true
	case strings.HasSuffix(path, "/responses"):
		return ir.ProtoOpenAIResp, true
	case strings.HasSuffix(path, "/messages"):
		return ir.ProtoAnthropic, true
	case strings.HasSuffix(strings.ToLower(path), "generatecontent"):
		return ir.ProtoGemini, true
	}
	return "", false
}

func auxTestPayload(proto ir.Protocol, plan *modelTestPlan) (string, []byte, error) {
	if proto == testEmbeddings {
		b, err := json.Marshal(map[string]any{"model": plan.Model, "input": []string{"An apple is a fruit.", "A bicycle has two wheels."}, "input_type": "query"})
		return "/v1/embeddings", b, err
	}
	limit := "top_n"
	if plan.candidate.Provider.Preset == "voyage" || plan.Provider == "voyage" {
		limit = "top_k"
	}
	b, err := json.Marshal(map[string]any{limit: 2, "model": plan.Model, "query": "What is the capital of France?", "documents": []string{"Bicycles have two wheels.", "Paris is the capital of France."}})
	return "/v1/rerank", b, err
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
