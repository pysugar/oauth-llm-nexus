package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/usage"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
	"github.com/pysugar/oauth-llm-nexus/internal/upstream/keyproxy"
)

// GenericCompatProxyHandler forwards a provider-prefixed path using current registry state.
func GenericCompatProxyHandler(reg *provider.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "provider")
		p, ok := reg.Get(id)
		// Workers AI exposes an account API. Serve it through the catalog-checked inference routes only.
		if !ok || p.IsWorkersAI() {
			http.NotFound(w, r)
			return
		}
		subpath := strings.TrimPrefix(r.URL.EscapedPath(), "/"+id)
		forwardRegisteredRequest(w, r, reg, p, keyproxy.DeriveRootURL(p.BaseURL()), subpath)
	}
}

// VertexPublisherProxyHandler serves the publisher alias for an explicitly registered Vertex endpoint.
func VertexPublisherProxyHandler(reg *provider.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := reg.Get("vertex")
		if !ok || p.Endpoints.Gemini == "" {
			http.NotFound(w, r)
			return
		}
		suffix := strings.TrimPrefix(r.URL.EscapedPath(), "/v1/publishers/google")
		_, action, ok := strings.Cut(suffix, ":")
		if !ok || (action != "generateContent" && action != "streamGenerateContent" && action != "countTokens") {
			writeOpenAIError(w, "Unsupported Vertex model action", http.StatusBadRequest)
			return
		}
		forwardRegisteredRequest(w, r, reg, p, strings.TrimRight(p.Endpoints.Gemini, "/"), suffix)
	}
}

func forwardRegisteredRequest(w http.ResponseWriter, r *http.Request, reg *provider.Registry, p *provider.Provider, base, subpath string) {
	if !p.Available() || base == "" {
		writeOpenAIError(w, "Provider is unavailable: "+p.ID, http.StatusServiceUnavailable)
		return
	}
	ctx := r.Context()
	if p.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.Timeout)
		defer cancel()
	}
	up, err := http.NewRequestWithContext(ctx, r.Method, base+subpath, r.Body)
	if err != nil {
		writeOpenAIError(w, "Invalid upstream configuration", http.StatusBadGateway)
		return
	}
	up.ContentLength = r.ContentLength
	query := r.URL.Query()
	query.Del("key")
	up.URL.RawQuery = query.Encode()
	keyproxy.CopyForwardHeaders(up.Header, r.Header)
	key := ""
	if p.Keys != nil {
		key = p.Keys.Acquire()
	}
	if key == "" && !p.NoKey && (p.Keys == nil || !p.Keys.IsNoKey()) {
		writeOpenAIError(w, "Provider has no available key: "+p.ID, http.StatusServiceUnavailable)
		return
	}
	// For transparent paths the configured auth mode determines the upstream credential.
	p.ApplyHeaders(up, ir.ProtoOpenAIChat, key)
	if ct := r.Header.Get("Content-Type"); ct != "" {
		up.Header.Set("Content-Type", ct)
	}
	resp, err := monitor.DoUpstream(reg.HTTPClient(), up, models.UpstreamTiming{Provider: p.ID})
	if err != nil {
		if errors.Is(r.Context().Err(), context.Canceled) {
			writeOpenAIError(w, "client canceled request", 499)
			return
		}
		writeOpenAIError(w, "Provider request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if err := keyproxy.CopyResponse(w, resp); err != nil {
		log.Printf("Provider response copy failed: provider=%s err=%v", p.ID, err)
	}
}

// GenericCompatProxyHandlerWithMonitor wraps GenericCompatProxyHandler with the request log and the
// usage ledger, so passthrough calls show up next to every other request.
func GenericCompatProxyHandlerWithMonitor(reg *provider.Registry, pm *monitor.ProxyMonitor, ledger *usage.Ledger) http.HandlerFunc {
	baseHandler := GenericCompatProxyHandler(reg)
	return func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()
		r = monitor.TraceRequest(r)
		id := ir.NewID("req_")
		w.Header().Set("X-Nexus-Request-Id", id)

		bodyBytes, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

		// Extract model and stream flag – works for both OpenAI and Anthropic request bodies.
		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		_ = json.Unmarshal(bodyBytes, &req)

		entry := models.RequestLog{
			ID:          id,
			Timestamp:   startTime.UnixMilli(),
			Provider:    strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider"))),
			Model:       req.Model,
			MappedModel: req.Model,
			RequestBody: string(bodyBytes),
		}
		if req.Stream {
			sw := &streamSnippetRecorder{ResponseWriter: w, statusCode: http.StatusOK}
			baseHandler(sw, r)
			entry.Status, entry.Error, entry.ResponseBody = sw.statusCode, streamStatusError(sw.statusCode), sw.Snippet()
		} else {
			rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
			baseHandler(rec, r)
			entry.Status, entry.ResponseBody = rec.statusCode, rec.body.String()
			entry.InputTokens, entry.OutputTokens = extractUsageTokens(entry.ResponseBody)
			if entry.Status >= 400 {
				entry.Error = extractErrorMessage(entry.ResponseBody)
			}
		}
		entry.Duration = time.Since(startTime).Milliseconds()

		call := models.UsageRecord{
			RequestID: id, Kind: "proxy", Route: "passthrough", Provider: entry.Provider,
			ClientModel: req.Model, UpstreamModel: req.Model, Status: entry.Status, Error: entry.Error, LatencyMS: entry.Duration,
			InputTokens: entry.InputTokens, OutputTokens: entry.OutputTokens, Attempts: len(monitor.UpstreamTimings(r, entry.Status)),
			Test: r.Header.Get("X-Nexus-Test") != "",
		}
		if len(call.Error) > 300 {
			call.Error = strings.ToValidUTF8(call.Error[:300], "")
		}
		if caller := clientkey.FromContext(r.Context()); caller != nil {
			call.CallerID, call.CallerName = caller.ID, caller.Name
		}
		ledger.Record(call)
		if pm != nil {
			pm.LogHTTPRequest(r, entry)
		}
	}
}

// extractUsageTokens parses token usage from either OpenAI or Anthropic response body.
// OpenAI:    prompt_tokens / completion_tokens
// Anthropic: input_tokens  / output_tokens
func extractUsageTokens(respBody string) (inputTokens, outputTokens int) {
	var openaiResp struct {
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal([]byte(respBody), &openaiResp) == nil && openaiResp.Usage.PromptTokens > 0 {
		return openaiResp.Usage.PromptTokens, openaiResp.Usage.CompletionTokens
	}

	var anthropicResp struct {
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal([]byte(respBody), &anthropicResp) == nil {
		return anthropicResp.Usage.InputTokens, anthropicResp.Usage.OutputTokens
	}
	return 0, 0
}

// extractErrorMessage extracts a human-readable error from an OpenAI or Anthropic error body.
func extractErrorMessage(respBody string) string {
	var openaiErr struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(respBody), &openaiErr) == nil && openaiErr.Error.Message != "" {
		return openaiErr.Error.Message
	}
	if len(respBody) < 500 {
		return respBody
	}
	return ""
}
