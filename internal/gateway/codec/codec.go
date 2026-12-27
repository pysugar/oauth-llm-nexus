// Package codec defines protocol codecs bridging wire JSON/SSE formats and the gateway IR.
package codec

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

// Quirks controls provider-specific request/response adaptations during codec translation.
type Quirks struct {
	MaxCompletionTokens   bool   // Use max_completion_tokens instead of max_tokens in OpenAI Chat
	EchoReasoningContent  bool   // Replay reasoning_content on assistant tool-calling turns (DeepSeek)
	IncludeUsageInStream  bool   // Attach stream_options.include_usage=true when building OpenAI Chat stream requests
	OmitStreamOptions     bool   // Suppress stream_options entirely if the backend rejects it
	OmitParallelToolCalls bool   // Suppress parallel_tool_calls if backend rejects it
	OmitStrictTools       bool   // Suppress strict=true inside tool schemas
	OmitReasoningEffort   bool   // Suppress reasoning_effort in body for backends that reject it
	ThoughtTagParsing     bool   // Parse <think>/<thought> tags out of OpenAI Chat text deltas
	StreamFirst           bool   // Use upstream SSE even for non-streaming requests to avoid header timeouts
	EmbeddingInputType    bool   // Forward OpenAI embeddings input_type (query/passage) instead of stripping it (NVIDIA)
	GeminiToolJSONSchema  bool   // Use parametersJsonSchema for free-form Gemini tool parameters
	CacheTTL              string // Anthropic prompt-cache TTL for gateway-placed marks ("" = 5m default, "1h")
	WebSearchMode         string // Built-in cloud web search dialect ("", "openrouter", "openai", "gemini", "anthropic")
}

// StreamDecoder decodes upstream SSE frames into protocol-neutral IR events.
type StreamDecoder interface {
	DecodeFrame(frame sse.Event) (events []ir.Event, done bool, err *ir.GatewayError)
	Flush() []ir.Event
	// Complete reports whether the protocol's end-of-reply marker was seen ([DONE] or a
	// finish_reason, message_stop, Gemini finishReason, response.completed). A stream that ends
	// without one was cut short and must not be reported as a finished reply.
	Complete() bool
}

// StreamEncoder converts IR events into downstream SSE frames for a specific client protocol.
type StreamEncoder interface {
	Encode(ev ir.Event, w *sse.Writer) error
	Finish(w *sse.Writer) error
}

// Codec parses client requests, builds upstream payloads, decodes/encodes streams, and formats errors.
type Codec interface {
	Protocol() ir.Protocol
	ParseRequest(modelHint string, body []byte) (*ir.Request, *ir.GatewayError)
	BuildRequest(req *ir.Request, upstreamModel string, stream bool, q Quirks) ([]byte, *ir.GatewayError)
	NewDecoder(q Quirks) StreamDecoder
	NewEncoder(model string) StreamEncoder
	EncodeResult(res *ir.Result) ([]byte, *ir.GatewayError)
	EncodeError(err *ir.GatewayError) []byte
}

// DropSearchTools takes the hosted web search tools out of a request body and leaves the rest as sent.
func DropSearchTools(body []byte) []byte {
	var obj map[string]json.RawMessage
	var tools []json.RawMessage
	if json.Unmarshal(body, &obj) != nil || json.Unmarshal(obj["tools"], &tools) != nil {
		return body
	}
	tools = slices.DeleteFunc(tools, func(raw json.RawMessage) bool {
		var tool struct {
			Type string `json:"type"`
		}
		return json.Unmarshal(raw, &tool) == nil && (strings.HasPrefix(tool.Type, "web_search") || tool.Type == "x_search")
	})
	obj["tools"], _ = json.Marshal(tools)
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}

// RewriteModelJSON updates the top-level "model" field in raw JSON while preserving all other fields.
func RewriteModelJSON(body []byte, targetModel string) ([]byte, error) {
	if targetModel == "" {
		return body, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		obj = make(map[string]json.RawMessage)
	}
	modelBytes, err := json.Marshal(targetModel)
	if err != nil {
		return nil, err
	}
	obj["model"] = json.RawMessage(modelBytes)
	return json.Marshal(obj)
}

// RewriteStreamJSON sets or updates the top-level "stream" field in a JSON object payload.
func RewriteStreamJSON(body []byte, stream bool) ([]byte, error) {
	return RewriteStreamOptionsJSON(body, stream, false)
}

// RewriteStreamOptionsJSON updates "stream" and optionally injects OpenAI Chat
// "stream_options":{"include_usage":true} when not already specified by the client.
func RewriteStreamOptionsJSON(body []byte, stream, includeUsage bool) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return body, nil
	}
	if stream {
		obj["stream"] = json.RawMessage("true")
		if includeUsage {
			if _, exists := obj["stream_options"]; !exists {
				obj["stream_options"] = json.RawMessage(`{"include_usage":true}`)
			}
		}
	} else {
		obj["stream"] = json.RawMessage("false")
	}
	return json.Marshal(obj)
}

// ApplyOpenAIChatQuirksJSON adapts raw OpenAI Chat Completions JSON bodies on passthrough
// routes so provider quirks (e.g., max_completion_tokens on GPT-5/o-series) are respected
// without full IR lossy re-encoding.
func ApplyOpenAIChatQuirksJSON(body []byte, q Quirks) ([]byte, error) {
	if !q.MaxCompletionTokens && !q.OmitStreamOptions && !q.OmitParallelToolCalls && !q.OmitReasoningEffort {
		return body, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return body, nil
	}
	changed := false
	if q.MaxCompletionTokens {
		if mt, hasMT := obj["max_tokens"]; hasMT {
			if _, hasMCT := obj["max_completion_tokens"]; !hasMCT {
				obj["max_completion_tokens"] = mt
			}
			delete(obj, "max_tokens")
			changed = true
		}
	}
	if q.OmitStreamOptions {
		if _, ok := obj["stream_options"]; ok {
			delete(obj, "stream_options")
			changed = true
		}
	}
	if q.OmitParallelToolCalls {
		if _, ok := obj["parallel_tool_calls"]; ok {
			delete(obj, "parallel_tool_calls")
			changed = true
		}
	}
	if q.OmitReasoningEffort {
		if _, ok := obj["reasoning_effort"]; ok {
			delete(obj, "reasoning_effort")
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return json.Marshal(obj)
}

// IsStrictReasoningModel reports whether modelID belongs to OpenAI's o-series / GPT-5
// family that rejects sampling parameters such as temperature and top_p.
func IsStrictReasoningModel(modelID string) bool {
	base := strings.ToLower(strings.TrimSpace(modelID))
	if slash := strings.LastIndexByte(base, '/'); slash >= 0 {
		base = base[slash+1:]
	}
	if base == "" || strings.Contains(base, "-chat") {
		return false
	}
	for _, prefix := range []string{"o1", "o3", "o4", "gpt-5", "gpt-6"} {
		if base == prefix || strings.HasPrefix(base, prefix+"-") || strings.HasPrefix(base, prefix+".") {
			return true
		}
	}
	return false
}

// StripReasoningSamplingJSON removes temperature and top_p from raw OpenAI payloads
// when targeting a strict reasoning model under MaxCompletionTokens-enabled providers.
func StripReasoningSamplingJSON(body []byte, model string, q Quirks) ([]byte, error) {
	if !q.MaxCompletionTokens || !IsStrictReasoningModel(model) {
		return body, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return body, nil
	}
	changed := false
	for _, field := range []string{"temperature", "top_p"} {
		if _, ok := obj[field]; ok {
			delete(obj, field)
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return json.Marshal(obj)
}

// DecodeDataURL parses an RFC 2397 data URL into MIME type and decoded bytes.
func DecodeDataURL(rawURL string) (mime string, data []byte, ok bool) {
	if !strings.HasPrefix(rawURL, "data:") {
		return "", nil, false
	}
	rest := strings.TrimPrefix(rawURL, "data:")
	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return "", nil, false
	}
	meta := rest[:comma]
	payload := rest[comma+1:]
	if !strings.Contains(meta, ";base64") {
		return "", nil, false
	}
	mime = strings.TrimSuffix(meta, ";base64")
	if idx := strings.IndexByte(mime, ';'); idx >= 0 {
		mime = mime[:idx]
	}
	mime = strings.TrimSpace(mime)
	if mime == "" {
		mime = "application/octet-stream"
	}
	decoded, err := DecodeBase64Lenient(payload)
	if err != nil {
		return "", nil, false
	}
	return mime, decoded, true
}

// EncodeDataURL encodes MIME type and bytes into a base64 data URL.
func EncodeDataURL(mime string, data []byte) string {
	if mime == "" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// ParseUpstreamError extracts a structured GatewayError from OpenAI, Anthropic, Gemini,
// AMD Token Factory (nested detail.error), or RFC 7807 problem+json error bodies.
func ParseUpstreamError(status int, body []byte) *ir.GatewayError {
	if status == 0 {
		status = 502
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ir.NewError(status, "", fmt.Sprintf("upstream returned HTTP %d", status))
	}

	if ge := parseErrorJSON(status, []byte(trimmed), 0); ge != nil {
		return ge
	}

	if len(trimmed) > 512 {
		trimmed = trimmed[:512] + "..."
	}
	return ir.NewError(status, "", trimmed)
}

// ParseStreamError reads an error sent inside a 200 stream or body. The HTTP status says nothing
// there, so the error's own code or type decides which failure it is (502 when neither is known).
func ParseStreamError(body []byte) *ir.GatewayError {
	ge := ParseUpstreamError(502, body)
	return streamErrorAs(ge, ge.Code, ge.Type)
}

// StreamError is ParseStreamError for a decoder that already took the error apart.
func StreamError(code, typ, message string) *ir.GatewayError {
	return streamErrorAs(ir.NewError(502, code, message), code, typ)
}

func streamErrorAs(ge *ir.GatewayError, words ...string) *ir.GatewayError {
	status := 0
	for _, w := range words {
		switch w = strings.ToLower(w); {
		case strings.Contains(w, "rate_limit") || w == "resource_exhausted" || w == "too_many_requests":
			status = 429
		case strings.Contains(w, "overloaded") || w == "slow_down" || w == "unavailable":
			status = 503
		default:
			if n, err := strconv.Atoi(w); err == nil && n >= 400 && n <= 599 {
				status = n
			}
		}
		if status != 0 {
			break
		}
	}
	// An endpoint refusal may be the first event inside a successful HTTP
	// response. Preserve any explicit status, including auth and quota errors.
	if status == 0 && (strings.EqualFold(ge.Code, "endpoint_not_supported") || strings.EqualFold(ge.Type, "endpoint_not_supported")) {
		status = 400
	}
	if status == 0 {
		return ge
	}
	out := ir.NewError(status, ge.Code, ge.Message)
	if ge.Type != "server_error" {
		out.Type = ge.Type
	}
	out.RetryAfter = ge.RetryAfter
	return out
}

func parseErrorJSON(status int, raw []byte, depth int) *ir.GatewayError {
	if depth > 4 {
		return nil
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil
	}

	// Unwrap top-level JSON array (e.g. Gemini streaming error envelope: [{"error": {...}}]).
	if strings.HasPrefix(trimmed, "[") {
		var arr []json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil && len(arr) > 0 {
			return parseErrorJSON(status, arr[0], depth+1)
		}
		return nil
	}
	if !strings.HasPrefix(trimmed, "{") {
		return nil
	}

	var envelope struct {
		Type    string          `json:"type"`
		Error   json.RawMessage `json:"error"`
		Code    any             `json:"code"`
		Message string          `json:"message"`
		Detail  json.RawMessage `json:"detail"`
		Title   string          `json:"title"`
	}
	if err := json.Unmarshal([]byte(trimmed), &envelope); err != nil {
		return nil
	}

	if len(envelope.Error) > 0 && string(envelope.Error) != "null" {
		var errStr string
		if json.Unmarshal(envelope.Error, &errStr) == nil && strings.TrimSpace(errStr) != "" {
			return ir.NewError(status, "", strings.TrimSpace(errStr))
		}
		var errObj struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
			Status  string `json:"status"`
			Details []struct {
				Reason     string `json:"reason"`
				RetryDelay string `json:"retryDelay"` // Google RetryInfo, e.g. "7s"
			} `json:"details"`
		}
		if json.Unmarshal(envelope.Error, &errObj) == nil && errObj.Message != "" {
			code := formatAnyCode(errObj.Code)
			for _, d := range errObj.Details {
				if r := strings.TrimSpace(d.Reason); r != "" {
					code = r
					break
				}
			}
			if code == "" {
				code = errObj.Status
			}
			ge := ir.NewError(status, code, errObj.Message)
			if errObj.Type != "" {
				ge.Type = errObj.Type
			}
			for _, d := range errObj.Details {
				if wait, err := time.ParseDuration(d.RetryDelay); err == nil && wait > 0 {
					ge.RetryAfter = min(max(wait, time.Second), 15*time.Minute) // as router bounds the header
				}
			}
			return ge
		}
	}

	// AMD Token Factory and FastAPI relays often wrap OpenAI errors under {"detail": {"error": {...}}} or {"detail": "..."}.
	if len(envelope.Detail) > 0 && string(envelope.Detail) != "null" {
		var detailStr string
		if json.Unmarshal(envelope.Detail, &detailStr) == nil && strings.TrimSpace(detailStr) != "" {
			return ir.NewError(status, "", strings.TrimSpace(detailStr))
		}
		if nested := parseErrorJSON(status, envelope.Detail, depth+1); nested != nil {
			return nested
		}
	}

	if strings.TrimSpace(envelope.Message) != "" {
		return ir.NewError(status, formatAnyCode(envelope.Code), strings.TrimSpace(envelope.Message))
	}
	if strings.TrimSpace(envelope.Title) != "" {
		return ir.NewError(status, "", strings.TrimSpace(envelope.Title))
	}
	return nil
}

func formatAnyCode(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case float64:
		return fmt.Sprintf("%.0f", c)
	default:
		return ""
	}
}

// DecodeBase64Lenient accepts standard and URL-safe base64, padded or not.
func DecodeBase64Lenient(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		var b []byte
		if b, err = enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, err
}

// InputAudio is the input_audio content part of the OpenAI protocols.
type InputAudio struct {
	Data   string `json:"data"`
	Format string `json:"format"`
}

// Parts returns the audio as a file part, or nothing when there is no readable data.
func (a InputAudio) Parts() []ir.Part {
	data, err := DecodeBase64Lenient(a.Data)
	if err != nil || len(data) == 0 {
		return nil
	}
	mime := "audio/" + a.Format
	return []ir.Part{{Kind: ir.KindFile, Mime: mime, Data: data, URL: EncodeDataURL(mime, data)}}
}
