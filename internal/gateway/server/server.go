// Package server implements the HTTP protocol gateway bridging unified frontend endpoints
// to multi-backend passthrough, protocol translation, key rotation, and failover.
package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/modelmeta"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/redact"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/usage"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
	"gorm.io/gorm"
)

const maxRequestBodyBytes = 32 * 1024 * 1024

// Server coordinates incoming inference requests across 4 frontend protocols and N backends.
type Server struct {
	Compiler    *routing.Compiler
	Registry    *provider.Registry
	Cooldown    *router.Cooldown
	RespStore   *ir.ResponseStore
	Metrics     *Metrics
	DB          *gorm.DB
	Monitor     *monitor.ProxyMonitor
	exporter    *prometheusMetrics
	catalogWait time.Duration

	// Stream overrides DefaultStreamPolicy (tests shrink the timers).
	Stream *StreamPolicy
	// Meta answers pricing, context windows and modalities (nil until EnableModelMeta).
	Meta *modelmeta.Registry
	// Ledger persists per-call usage (nil until EnableUsageLedger).
	Ledger *usage.Ledger

	caps    capState
	routing routingState
	// respRefused remembers provider|model pairs whose native Responses API refused a request
	// shape, so later Responses requests for them go through Chat translation at once.
	respRefused sync.Map
	// toolsRefused remembers provider|model pairs whose Chat API refused tools with reasoning, so
	// later requests for both go to the Responses API at once.
	toolsRefused      sync.Map
	rejectedReasoning rejectedReasoningCache
	masking           *maskState
	chatRules         chatRulesStore
	modelHealth       modelHealth
	routingDocs       sync.RWMutex // serialize conditional writes through publication and readback

	pricesMu sync.RWMutex
	prices   map[string]modelmeta.Meta
	efforts  familyEfforts

	overridesMu sync.Mutex // serializes read-modify-write of persisted provider overrides
}

// New creates a gateway Server initialized with the provider registry, database and proxy monitor.
func New(reg *provider.Registry, database *gorm.DB, pm *monitor.ProxyMonitor) *Server {
	cd := router.NewCooldown()
	s := &Server{
		Registry:    reg,
		Cooldown:    cd,
		RespStore:   ir.NewResponseStore(0, 0),
		Metrics:     NewMetrics(),
		DB:          database,
		Monitor:     pm,
		exporter:    newPrometheusMetrics(),
		catalogWait: catalogWaitFromEnv(),
	}
	if reg != nil {
		s.Compiler = routing.NewCompiler(reg, database)
	}
	s.loadFamilyEfforts()
	s.registerCatalogMetrics()
	return s
}

// HandleOpenAIChat handles POST /v1/chat/completions.
func (s *Server) HandleOpenAIChat(w http.ResponseWriter, r *http.Request) {
	s.handleInference(w, r, ir.ProtoOpenAIChat, "", false, false)
}

// HandleOpenAIResponses handles POST /v1/responses.
func (s *Server) HandleOpenAIResponses(w http.ResponseWriter, r *http.Request) {
	s.handleInference(w, r, ir.ProtoOpenAIResp, "", false, false)
}

// HandleAnthropicMessages handles POST /anthropic/v1/messages and POST /v1/messages.
func (s *Server) HandleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	s.handleInference(w, r, ir.ProtoAnthropic, "", false, false)
}

// HandleGeminiModels handles GET/POST /v1beta/models and /v1beta/models/*.
func (s *Server) HandleGeminiModels(w http.ResponseWriter, r *http.Request) {
	modelID, action, isList, isModelGet := parseGeminiModelsPath(r.Method, r.URL.Path)
	if isList {
		s.HandleGeminiModelsList(w, r)
		return
	}
	if isModelGet {
		s.handleGeminiModelGet(w, r, modelID)
		return
	}

	switch action {
	case "generateContent":
		s.handleInference(w, r, ir.ProtoGemini, modelID, true, false)
	case "streamGenerateContent":
		s.handleInference(w, r, ir.ProtoGemini, modelID, true, true)
	default:
		// Native auxiliary actions use the registered Gemini API key ring.
		if modelID == "" || action == "" {
			s.writeError(w, codecs.MustFor(ir.ProtoGemini), ir.NewError(400, "invalid_action", "a model and Gemini action are required"))
			return
		}
		if id := strings.TrimSpace(r.Header.Get("X-Nexus-Provider")); id != "" && (!s.Registry.Has(id) || !strings.EqualFold(id, "gemini")) {
			status, code := http.StatusBadRequest, "unsupported_action"
			if !s.Registry.Has(id) {
				status, code = http.StatusNotFound, "unknown_provider"
			}
			s.writeError(w, codecs.MustFor(ir.ProtoGemini), ir.NewError(status, code, "native Gemini actions require the gemini provider"))
			return
		}
		if ge := s.checkCallerDirect(clientkey.FromContext(r.Context()), "gemini", modelID); ge != nil {
			s.recordError(r, "", modelID, ge.HTTPStatus, 0, ge.Message) // denied before any upstream: not a provider error
			s.writeError(w, codecs.MustFor(ir.ProtoGemini), ge)
			return
		}
		// List/get metadata returned above. Only countTokens is a free POST.
		if action != "countTokens" {
			if ge := s.checkCallerCap(w, r); ge != nil {
				r, _ = withCall(w, r, "gemini_action", ir.ProtoGemini)
				s.recordError(r, "", modelID, ge.HTTPStatus, 0, ge.Message)
				s.writeError(w, codecs.MustFor(ir.ProtoGemini), ge)
				return
			}
		}
		if s.forwardGeminiProviderAction(w, r, modelID, action) {
			return
		}
		s.writeError(w, codecs.MustFor(ir.ProtoGemini),
			ir.NewError(503, "provider_unavailable", "the Gemini API provider is unavailable"))
	}
}

func sanitizeUpstreamQuery(rawQuery string) string {
	if strings.TrimSpace(rawQuery) == "" {
		return ""
	}
	q, _ := url.ParseQuery(rawQuery)
	q.Del("key")
	return q.Encode()
}

func geminiActionUsage(action string, body, response []byte) ir.Usage {
	if action == "countTokens" {
		return ir.Usage{}
	}
	var result struct {
		Usage *struct {
			Prompt     int `json:"promptTokenCount"`
			Candidates int `json:"candidatesTokenCount"`
			Cached     int `json:"cachedContentTokenCount"`
			Thoughts   int `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	if json.Unmarshal(response, &result) == nil && result.Usage != nil {
		u := result.Usage
		return ir.Usage{InputTokens: u.Prompt, OutputTokens: u.Candidates + u.Thoughts, CacheReadTokens: u.Cached, ReasoningTokens: u.Thoughts}
	}
	if action != "embedContent" && action != "batchEmbedContents" {
		return ir.Usage{}
	}
	// Older embedding responses omit usage. Approximate text as in routing.estimateTokens,
	// rounding up per input. Binary parts have no reliable local token estimate.
	type embedding struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	}
	var req struct {
		embedding
		Requests []embedding `json:"requests"`
	}
	if json.Unmarshal(body, &req) != nil {
		return ir.Usage{}
	}
	inputs := req.Requests
	if action == "embedContent" {
		inputs = []embedding{req.embedding}
	}
	tokens := 0
	for _, input := range inputs {
		size := 0
		for _, part := range input.Content.Parts {
			size += len(part.Text)
		}
		tokens += (size + 3) / 4
	}
	return ir.Usage{InputTokens: tokens}
}

func (s *Server) forwardGeminiProviderAction(w http.ResponseWriter, r *http.Request, modelID, action string) bool {
	if s.Registry == nil || modelID == "" || (action == "" && r.Method != http.MethodGet) {
		return false
	}
	start := time.Now()
	r, ci := withCall(w, r, "gemini_action", ir.ProtoGemini)
	ci.nativeEmbedding = action == "embedContent" || action == "batchEmbedContents"
	p, ok := s.Registry.Get("gemini")
	if !ok || !p.Available() {
		return false
	}
	base := strings.TrimRight(strings.TrimSpace(p.EndpointFor(ir.ProtoGemini)), "/")
	if base == "" {
		return false
	}
	ci.routePath = "passthrough"
	noteRoute(r, start, nil)
	body, err := readBodyLimited(r.Body, maxRequestBodyBytes)
	recordFailure := func(status int, message string) {
		s.recordError(r, p.ID, modelID, status, time.Since(start), message)
		s.logMonitorError(r, modelID, p.ID, body, status, start, message)
	}
	writeFailure := func(ge *ir.GatewayError) bool {
		recordFailure(ge.HTTPStatus, ge.Message)
		s.writeError(w, codecs.MustFor(ir.ProtoGemini), ge)
		return true
	}
	if err != nil {
		return writeFailure(ir.NewError(400, "read_body_failed", err.Error()))
	}
	targetURL := base + "/models/" + url.PathEscape(modelID)
	if action != "" {
		targetURL += ":" + url.PathEscape(action)
	}
	if cleanQuery := sanitizeUpstreamQuery(r.URL.RawQuery); cleanQuery != "" {
		targetURL += "?" + cleanQuery
	}

	maxKeys := 1
	if p.Keys != nil && p.Keys.Count() > 1 {
		maxKeys = p.Keys.Count()
	}
	tried := make(map[string]bool, maxKeys)
	key := ""
	if p.Keys != nil {
		key = p.Keys.Acquire()
	}

	if key == "" && !p.NoKey && (p.Keys == nil || !p.Keys.IsNoKey()) {
		return false
	}
	for keyTry := 0; keyTry < maxKeys; keyTry++ {
		if key != "" {
			tried[key] = true
		}
		upReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, bytes.NewReader(body))
		if err != nil {
			return writeFailure(ir.NewError(500, "request_build_failed", err.Error()))
		}
		p.ApplyHeaders(upReq, ir.ProtoGemini, key)
		noteAttempt(r, modelID, key, "passthrough", nil)
		resp, err := s.doInferenceUpstream(r, s.Registry.HTTPClient(), upReq, p.ID, modelID, ir.ProtoGemini, key)
		if err != nil {
			ge := ir.NewError(502, "upstream_transport_error", err.Error())
			noteAttemptError(r, ge, key)
			return writeFailure(ge)
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxRequestBodyBytes))
		resp.Body.Close()

		var upstreamError *ir.GatewayError
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			upstreamError = codec.ParseUpstreamError(resp.StatusCode, respBody)
			noteAttemptError(r, upstreamError, key)
			act, classDur := router.ClassifyGatewayError(upstreamError)
			if p.Keys != nil && key != "" {
				p.Keys.MarkFailureDetailed(key, resp.StatusCode, upstreamError.Message, classDur)
			}
			if act.RotateKey && p.Keys != nil && keyTry+1 < maxKeys {
				if nextKey, rotated := p.Keys.NextHealthyExcluding(tried); rotated {
					key = nextKey
					continue
				}
			}
		} else if p.Keys != nil && key != "" {
			p.Keys.MarkSuccess(key)
		}

		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		w.Header().Set("X-Nexus-Provider", p.ID)
		w.Header().Set("X-Nexus-Upstream-Model", modelID)
		w.Header().Set("X-Nexus-Route", "passthrough")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
		if upstreamError != nil {
			recordFailure(resp.StatusCode, upstreamError.Message)
		} else {
			usage := geminiActionUsage(action, body, respBody)
			s.recordSuccess(r, p.ID, modelID, resp.StatusCode, time.Since(start), usage)
			s.logMonitorSuccess(r, modelID, attemptOutcome{
				ProviderID: p.ID, UpstreamModel: modelID, Status: resp.StatusCode, ResponseBody: string(respBody),
				InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, CachedTokens: usage.CacheReadTokens, ReasoningTokens: usage.ReasoningTokens,
			}, body, start)
		}
		return true
	}
	return true
}

func (s *Server) handleInference(
	w http.ResponseWriter,
	r *http.Request,
	clientProto ir.Protocol,
	modelHint string,
	streamHintKnown bool,
	streamHint bool,
) {
	startTime := time.Now()
	clientCodec := codecs.MustFor(clientProto)
	r, ci := withCall(w, r, "chat", clientProto)

	rawBody, err := readBodyLimited(r.Body, maxRequestBodyBytes)
	if err != nil {
		s.writeError(w, clientCodec, ir.NewError(400, "read_body_failed", err.Error()))
		return
	}

	parse := func(body []byte) (*ir.Request, *ir.GatewayError) {
		req, ge := clientCodec.ParseRequest(modelHint, body)
		if ge == nil && streamHintKnown {
			req.Stream = streamHint
		}
		return req, ge
	}

	// Privacy masking runs on the client-protocol body before anything parses or forwards it, so
	// passthrough and translation see the masked body (fail closed).
	plainBody := rawBody
	maskedBody, hits, ge := s.maskBody(rawBody)
	if ge != nil {
		s.refuse(w, r, clientCodec, "", modelHint, nil, startTime, ge)
		return
	}
	rawBody = maskedBody
	var plain *plainRequest
	if redact.Masked(hits) > 0 {
		plain = &plainRequest{body: plainBody, parse: parse}
	}
	w, finishRestore := s.restoringWriter(w, hits)
	defer finishRestore()

	irReq, ge := parse(rawBody)
	if ge != nil {
		s.refuse(w, r, clientCodec, "", modelHint, rawBody, startTime, ge)
		return
	}
	ci.Session = sessionID(r, irReq)

	plan, ge := s.planExecution(w, r, provider.Chat, irReq.Model, irReq)
	if ge != nil {
		s.refuse(w, r, clientCodec, "", irReq.Model, rawBody, startTime, ge)
		return
	}

	// Execute ordered gateway candidate attempts with pre-commit key rotation & failover.
	// Streaming clients share one clientStream across failover candidates so keepalives can be
	// sent while attempts are held, and a later candidate can stream into the same response.
	if irReq.Stream {
		w = newClientStream(w, clientProto, s.streamPolicy())
	}
	result, ge := s.executePlan(w, r, clientProto, clientCodec, irReq, rawBody, plain, plan, startTime)
	if ge != nil {
		s.refuse(w, r, clientCodec, result.ProviderID, irReq.Model, rawBody, startTime, explainEmptyReply(ge, irReq))
		return
	}

	s.observeRouting(ci.Session, irReq.Model, result.ProviderID, ir.Usage{
		InputTokens: result.InputTokens, OutputTokens: result.OutputTokens,
		CacheReadTokens: result.CachedTokens, CacheWriteTokens: result.CacheWriteTokens,
	})
	s.recordSuccess(r, result.ProviderID, irReq.Model, result.Status, time.Since(startTime), ir.Usage{
		InputTokens:      result.InputTokens,
		OutputTokens:     result.OutputTokens,
		CacheReadTokens:  result.CachedTokens,
		CacheWriteTokens: result.CacheWriteTokens,
		ReasoningTokens:  result.ReasoningTokens,
	})
	s.logMonitorSuccess(r, irReq.Model, result, rawBody, startTime)
}

// refuse records a call that ended in ge and answers the client. A nil body stays out of the log.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, c codec.Codec, providerID, model string, body []byte, start time.Time, ge *ir.GatewayError) {
	s.recordError(r, providerID, model, ge.HTTPStatus, time.Since(start), ge.Message)
	s.logMonitorError(r, model, providerID, body, ge.HTTPStatus, start, ge.Message)
	s.writeError(w, c, ge)
}

func (s *Server) writeError(w http.ResponseWriter, c codec.Codec, ge *ir.GatewayError) {
	if ge == nil {
		ge = ir.NewError(500, "internal_error", "unknown error")
	}
	if ge.Code == "model_catalog_unavailable" {
		w.Header().Set("Retry-After", "2")
	} else if ge.RetryAfter > 0 && (ge.HTTPStatus == http.StatusTooManyRequests || ge.HTTPStatus >= 500) {
		w.Header().Set("Retry-After", strconv.Itoa(int((ge.RetryAfter+time.Second-1)/time.Second)))
	}
	if cs, ok := w.(*clientStream); ok && cs.headersSent {
		cs.writeStreamError(c, ge)
		return
	}
	status := ge.HTTPStatus
	if status < 400 || status > 599 {
		status = 500
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(c.EncodeError(ge))
}

func readBodyLimited(rc io.ReadCloser, limit int64) ([]byte, error) {
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

func parseGeminiModelsPath(method, path string) (model string, action string, isList bool, isGetModel bool) {
	trimmed := strings.TrimPrefix(path, "/v1beta")
	for strings.HasPrefix(trimmed, "/models") {
		next := strings.TrimPrefix(trimmed, "/models")
		if next == "" || next == "/" || strings.HasPrefix(next, "/") {
			trimmed = next
		} else {
			break
		}
	}
	if trimmed == "" || trimmed == "/" {
		if method == http.MethodGet {
			return "", "", true, false
		}
		return "", "", false, false
	}
	rest := strings.TrimPrefix(trimmed, "/")
	if decoded, err := url.PathUnescape(rest); err == nil {
		rest = decoded
	}
	if method == http.MethodGet {
		return rest, "", false, true
	}
	if colon := strings.LastIndexByte(rest, ':'); colon > 0 {
		return rest[:colon], rest[colon+1:], false, false
	}
	return rest, "", false, false
}

func (s *Server) handleGeminiModelGet(w http.ResponseWriter, r *http.Request, modelID string) {
	ctx := r.Context()
	caller := clientkey.FromContext(ctx)
	if ge := s.checkCallerModel(caller, modelID); ge != nil {
		s.writeError(w, codecs.MustFor(ir.ProtoGemini), ge)
		return
	}
	models, _, _ := s.collectModelsForCaller(ctx, false, caller)
	for _, m := range models {
		if m.ID == modelID {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "models/" + m.ID, "displayName": m.ID, "provider": m.Provider, "supportedGenerationMethods": m.geminiMethods()})
			return
		}
	}
	// The chat catalog omits embedding models. Preserve their official metadata for Gemini SDKs.
	if entry, _ := s.Compiler.Latest().Lookup(modelID); entry.Origin != routing.Alias && caller.AllowsProvider("gemini") {
		if p, ok := s.Registry.Get("gemini"); ok && p.Available() {
			if _, exact, _ := s.Registry.Catalog().MatchEmbeddingModel(ctx, p, modelID); exact && s.forwardGeminiProviderAction(w, r, modelID, "") {
				return
			}
		}
	}
	s.writeError(w, codecs.MustFor(ir.ProtoGemini),
		ir.NewError(404, "model_not_found", "model "+modelID+" not found"))
}

type attemptOutcome struct {
	ProviderID       string
	UpstreamModel    string
	AccountLabel     string
	Status           int
	InputTokens      int
	OutputTokens     int
	CachedTokens     int
	ReasoningTokens  int
	ResponseBody     string
	CacheWriteTokens int
	FirstContent     time.Time        // when a stream's first content arrived
	StreamErr        *ir.GatewayError // set when a committed stream ended with an in-stream error
	KeyFP            string           // fingerprint of the upstream key used
	CutOff           bool             // the reply limit ended a reply that has no answer
	ReasoningOnly    bool             // a stream already sent to the client ended without an answer
	send             func()           // answers the client with a reply held back for want of an answer
}

func (s *Server) logMonitorSuccess(r *http.Request, clientModel string, out attemptOutcome, rawBody []byte, start time.Time) {
	if firstPartyChat(r) || s.Monitor == nil || !s.Monitor.IsEnabled() {
		return
	}
	status := out.Status
	if status == 0 {
		status = http.StatusOK
	}
	s.logMonitorRequest(r, models.RequestLog{
		Timestamp:    start.UnixMilli(),
		Status:       status,
		Duration:     time.Since(start).Milliseconds(),
		Provider:     out.ProviderID,
		Model:        clientModel,
		MappedModel:  out.UpstreamModel,
		AccountEmail: out.AccountLabel,
		RequestBody:  string(rawBody),
		ResponseBody: out.ResponseBody,
		InputTokens:  out.InputTokens,
		OutputTokens: out.OutputTokens,
	})
}

func (s *Server) logMonitorError(r *http.Request, clientModel, provID string, rawBody []byte, status int, start time.Time, errMsg string) {
	if firstPartyChat(r) || s.Monitor == nil || !s.Monitor.IsEnabled() {
		return
	}
	s.logMonitorRequest(r, models.RequestLog{
		Timestamp:   start.UnixMilli(),
		Status:      status,
		Duration:    time.Since(start).Milliseconds(),
		Provider:    provID,
		Model:       clientModel,
		Error:       errMsg,
		RequestBody: string(rawBody),
	})
}

func (s *Server) logMonitorRequest(r *http.Request, entry models.RequestLog) {
	if ci := callFrom(r); ci != nil {
		entry.ID, entry.Routing = ci.ID, ci.routing
		if entry.MappedModel == "" {
			entry.MappedModel = ci.UpstreamModel
		}
		if entry.Error == "" {
			entry.Error = ci.StreamErr
		}
		for _, c := range ci.conversion {
			entry.Conversion = append(entry.Conversion, models.Conversion(c))
		}
		if entry.RequestBody != "" && string(ci.upstreamBody) != entry.RequestBody {
			entry.UpstreamBody = string(ci.upstreamBody)
		}
		if ci.unredacted && s.maskingOn() && entry.ResponseBody != "" {
			// A stream can split a value between frames, so mask the reply it adds up to.
			reply := []byte(entry.ResponseBody)
			if whole := assembleSSE(ci.Proto, entry.ResponseBody); whole != nil {
				reply = whole
			}
			entry.ResponseBody = string(s.maskForLog(reply))
		}
		if ci.routeDuration != nil {
			routeUS := ci.routeDuration.Microseconds()
			waitMS := ci.catalogWait.Milliseconds()
			entry.RouteUS = &routeUS
			entry.CatalogWaitMS, entry.CatalogWaitReason = &waitMS, ci.catalogWaitReason
		}
	}
	if _, ok := r.Context().Value(probeTargetKey{}).(*modelTestPlan); ok {
		entry.CallerName = "Nexus Test Console"
	}
	s.Monitor.LogHTTPRequest(r, entry)
}
