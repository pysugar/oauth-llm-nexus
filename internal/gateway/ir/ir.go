// Package ir defines the protocol-neutral intermediate representation for the LLM API aggregation gateway.
package ir

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Protocol identifies one of the four supported frontend/backend wire formats.
type Protocol string

const (
	ProtoOpenAIChat Protocol = "openai-chat"
	ProtoOpenAIResp Protocol = "openai-responses"
	ProtoAnthropic  Protocol = "anthropic"
	ProtoGemini     Protocol = "gemini"
)

// Role identifies the speaker role of a conversation message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// PartKind identifies the content kind of a Part inside a message or response.
type PartKind string

const (
	KindText       PartKind = "text"
	KindThought    PartKind = "thought"
	KindImage      PartKind = "image"
	KindFile       PartKind = "file"
	KindToolCall   PartKind = "tool_call"
	KindToolResult PartKind = "tool_result"
	KindRefusal    PartKind = "refusal"
)

// Finish reason constants normalized across protocols.
const (
	FinishStop          = "stop"
	FinishLength        = "length"
	FinishToolCalls     = "tool_calls"
	FinishContentFilter = "content_filter"
	FinishError         = "error"
)

// Part represents a single content element inside a message or model output.
type Part struct {
	Kind             PartKind
	Text             string
	Signature        string
	URL              string
	Mime             string
	Data             []byte
	Filename         string
	Detail           string
	CallID           string
	Name             string
	Args             string
	ThoughtSignature string
	Result           string
	IsError          bool
	ResultParts      []Part
	Client           ClientTool // set on tool calls the client knows under another type or name
}

// Message represents a single turn in the conversation history.
type Message struct {
	Role  Role
	Name  string
	Parts []Part
}

// Tool declares a callable function tool in JSON Schema form.
type Tool struct {
	Name        string
	Description string
	Schema      json.RawMessage
	Strict      bool
	Client      ClientTool
	Native      json.RawMessage // the Responses API declaration of a custom tool
}

// ToolChoice specifies how the model should select among declared tools.
type ToolChoice struct {
	Mode    string   // "", "auto", "none", "required", "tool"
	Name    string   // Tool name when Mode == "tool"
	Allowed []string // when set, only these tools may be called (Mode "auto" or "required")
}

// Reasoning configures thinking/reasoning effort or token budget.
type Reasoning struct {
	Effort string // "", "none", "minimal", "low", "medium", "high", "xhigh", "max"
	Budget int    // >0 explicit token budget, -1 dynamic, 0 unset
	Raw    bool   // true when the client explicitly supplied reasoning/thinking controls
}

// Format configures structured JSON or schema-constrained output.
type Format struct {
	Type        string // "", "text", "json_object", "json_schema"
	Name        string
	Description string
	Schema      json.RawMessage
	Strict      *bool
}

// WebSearchLocation provides coarse regional context for localized web search results.
type WebSearchLocation struct {
	Country   string   `json:"country,omitempty"`
	Region    string   `json:"region,omitempty"`
	City      string   `json:"city,omitempty"`
	Timezone  string   `json:"timezone,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

// WebSearchConfig holds normalized built-in cloud web search settings.
// Nexus only supports OpenRouter-style "auto" and "native" search engines.
type WebSearchConfig struct {
	Engine            string // "auto" or "native"
	MaxResults        int
	MaxTotalResults   int
	MaxUses           int // Anthropic-native max_uses (kept separate from OpenRouter MaxTotalResults)
	AllowedDomains    []string
	ExcludedDomains   []string
	SearchContextSize string // "", "low", "medium", "high"
	UserLocation      *WebSearchLocation
	Recency           string // "", "hour", "day", "week", "month", "year"
	Forced            bool   // The client's tool_choice names the search itself
	IncludeSocial     bool   // Enable x_search alongside web_search on xAI
	ToolVersion       string // Preserves versioned tool names (e.g. web_search_20260209)
	SourceDialect     string // "openrouter", "openai", "anthropic", "gemini", "litellm", "xai", "perplexity", "alibaba"
}

// ParseWebSearchEngine normalizes and validates a requested web search engine.
// Only "", "auto", and "native" are accepted.
func ParseWebSearchEngine(raw string) (string, *GatewayError) {
	eng := strings.ToLower(strings.TrimSpace(raw))
	switch eng {
	case "", "auto":
		return "auto", nil
	case "native":
		return "native", nil
	default:
		return "", NewError(400, "unsupported_web_search_engine",
			fmt.Sprintf("unsupported web search engine %q: only \"auto\" and \"native\" are supported", raw))
	}
}

// URLCitation represents a standardized web search source attribution attached to a reply.
type URLCitation struct {
	URL            string `json:"url"`
	Title          string `json:"title,omitempty"`
	Content        string `json:"content,omitempty"`
	StartIndex     int    `json:"start_index,omitempty"`
	EndIndex       int    `json:"end_index,omitempty"`
	EncryptedIndex string `json:"encrypted_index,omitempty"`
}

// Request is the protocol-neutral representation of an inference request.
type Request struct {
	// InputTokenHint supplies an estimated prompt size without allocating synthetic text.
	InputTokenHint     int `json:"-"`
	Source             Protocol
	Model              string
	System             []Part
	Messages           []Message
	Tools              []Tool
	WebSearch          *WebSearchConfig
	ToolChoice         ToolChoice
	ParallelToolCalls  *bool
	Stream             bool
	MaxTokens          int
	Temperature        *float64
	TopP               *float64
	TopK               *int
	Seed               *int64
	Stop               []string
	PresencePenalty    *float64
	FrequencyPenalty   *float64
	Reasoning          Reasoning
	Format             *Format
	IncludeUsage       *bool
	User               string
	Store              *bool
	PreviousResponseID string
	Verbosity          string // "", "low", "medium", "high"
	PromptCacheKey     string
	ServiceTier        string
	// Conversion lists what translation dropped or rewrote. The parser fills in what the IR cannot
	// hold; each translation attempt adds what its target protocol cannot take.
	Conversion []Conversion
	// NativeTools are the declared tools that only the client's own protocol can carry.
	NativeTools []NativeTool
	// UsageInjected is gateway-internal: the attempt added stream_options.include_usage the client
	// did not ask for, so the usage-only chunk is read for accounting but not forwarded.
	UsageInjected bool
	// SkipRespStore is gateway-internal: the request went unmasked to a provider that skips
	// privacy masking, so its turn must not enter the shared ResponseStore (a later turn could
	// replay it, unmasked, to another backend).
	SkipRespStore bool
}

// NativeTool is a tool the API provider runs itself (file search, code interpreter, ...), or one
// whose calls have no function form.
type NativeTool struct {
	Name string
	Raw  json.RawMessage
}

// AddSystem adds a system or developer message: to the system prompt when it opens the
// conversation, else in its place among the messages, as it may only hold from there on.
func (r *Request) AddSystem(parts []Part) {
	var texts []Part
	for _, p := range parts {
		if p.Text != "" {
			texts = append(texts, Part{Kind: KindText, Text: p.Text})
		}
	}
	if len(texts) == 0 {
		return
	}
	if len(r.Messages) == 0 && r.PreviousResponseID == "" {
		r.System = append(r.System, texts...)
		return
	}
	r.Messages = append(r.Messages, Message{Role: RoleSystem, Parts: texts})
}

// OfferedTools returns the declared tools the tool choice lets the model call.
func (r *Request) OfferedTools() []Tool {
	if len(r.ToolChoice.Allowed) == 0 {
		return r.Tools
	}
	var out []Tool
	for _, t := range r.Tools {
		if slices.Contains(r.ToolChoice.Allowed, t.Name) {
			out = append(out, t)
		}
	}
	return out
}

// SystemText joins all KindText system parts with double newlines.
func (r *Request) SystemText() string {
	var parts []string
	for _, p := range r.System {
		if p.Text != "" {
			parts = append(parts, p.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// EventKind distinguishes streaming IR deltas and lifecycle markers.
type EventKind int

const (
	EventStart EventKind = iota
	EventText
	EventThought
	EventThoughtSignature
	EventToolCallStart
	EventToolCallDelta
	EventToolCallDone
	EventAnnotation
	EventServerActivity
	EventOpaque // a finished output item the IR has no form for; only passthrough can deliver it
	EventUsage
	EventFinish
	EventError
)

// Usage tracks token counts across protocols.
// InputTokens stores total input tokens (including cached tokens).
// OutputTokens stores total output tokens (including reasoning tokens).
type Usage struct {
	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheWriteTokens int
	ReasoningTokens  int
}

// UncachedInputTokens returns InputTokens minus cached read/write tokens, floored at 0.
func (u Usage) UncachedInputTokens() int {
	v := u.InputTokens - u.CacheReadTokens - u.CacheWriteTokens
	if v < 0 {
		return 0
	}
	return v
}

// NonReasoningOutputTokens returns OutputTokens minus ReasoningTokens, floored at 0.
func (u Usage) NonReasoningOutputTokens() int {
	v := u.OutputTokens - u.ReasoningTokens
	if v < 0 {
		return 0
	}
	return v
}

// TotalTokens returns InputTokens + OutputTokens.
func (u Usage) TotalTokens() int {
	return u.InputTokens + u.OutputTokens
}

// GatewayError represents a structured HTTP/API error from an upstream or codec.
type GatewayError struct {
	HTTPStatus int
	Type       string
	Code       string
	Message    string
	RetryAfter time.Duration // how long the upstream asked to wait (0 = it did not say)
}

func (e *GatewayError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return fmt.Sprintf("gateway error (%d %s): %s", e.HTTPStatus, e.Code, e.Message)
	}
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("gateway error (%d): %s", e.HTTPStatus, e.Message)
	}
	return e.Message
}

// NewError creates a GatewayError with the given HTTP status, code, and message.
func NewError(status int, code, message string) *GatewayError {
	errType := "invalid_request_error"
	if status >= 500 {
		errType = "server_error"
	} else if status == 401 || status == 403 {
		errType = "authentication_error"
	} else if status == 429 {
		errType = "rate_limit_error"
	} else if status == 404 {
		errType = "not_found_error"
	}
	return &GatewayError{
		HTTPStatus: status,
		Type:       errType,
		Code:       code,
		Message:    message,
	}
}

// Event is a single incremental output emitted by a upstream StreamDecoder.
type Event struct {
	Kind             EventKind
	ResponseID       string
	Model            string
	Text             string
	Signature        string
	CallID           string
	Name             string
	Args             string
	ThoughtSignature string
	Annotation       *URLCitation
	FinishReason     string
	Usage            Usage
	Err              *GatewayError
	Client           ClientTool // on tool-call events, as on Part
}

// Result is the collected non-streaming output aggregated from Events.
type Result struct {
	ID           string
	Model        string
	Content      []Part
	Annotations  []URLCitation
	FinishReason string
	Usage        Usage
}

// NewID generates a random hex identifier with the given prefix.
func NewID(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

// TextOf extracts concatenated plain text from a slice of parts.
func TextOf(parts []Part) string {
	var b strings.Builder
	for _, p := range parts {
		if p.Kind == KindText || p.Kind == KindRefusal || p.Kind == "" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// ArgsOrEmpty ensures tool arguments are a valid JSON object string, defaulting to "{}".
func ArgsOrEmpty(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "{}"
	}
	return trimmed
}

// ParseArgs decodes JSON tool arguments into a map, falling back to an empty map on blank/invalid JSON.
func ParseArgs(raw string) map[string]any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return map[string]any{}
	}
	var out map[string]any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

// MergeUsage combines delta/final usage counters while keeping non-zero prior estimates.
func MergeUsage(dst *Usage, src Usage) {
	if src.InputTokens > 0 {
		dst.InputTokens = src.InputTokens
	}
	if src.OutputTokens > 0 {
		dst.OutputTokens = src.OutputTokens
	}
	if src.CacheReadTokens > 0 {
		dst.CacheReadTokens = src.CacheReadTokens
	}
	if src.CacheWriteTokens > 0 {
		dst.CacheWriteTokens = src.CacheWriteTokens
	}
	if src.ReasoningTokens > 0 {
		dst.ReasoningTokens = src.ReasoningTokens
	}
}

const geminiSigSep = "__gsig_"

// EncodeGeminiCallSig embeds a thought signature suffix into a synthetic call ID when needed
// so clients running through OpenAI/Anthropic codecs preserve it across turns.
func EncodeGeminiCallSig(callID, sig string) string {
	if sig == "" || strings.Contains(callID, geminiSigSep) {
		return callID
	}
	if callID == "" {
		callID = NewID("call_")
	}
	return callID + geminiSigSep + base64.RawURLEncoding.EncodeToString([]byte(sig))
}

// DecodeGeminiCallSig extracts the base call ID and optional embedded thought signature.
func DecodeGeminiCallSig(id string) (callID string, sig string) {
	idx := strings.Index(id, geminiSigSep)
	if idx < 0 {
		return id, ""
	}
	rawSig, err := base64.RawURLEncoding.DecodeString(id[idx+len(geminiSigSep):])
	if err != nil {
		return id[:idx], ""
	}
	return id[:idx], string(rawSig)
}

// SanitizeToolID encodes arbitrary call IDs into Anthropic-safe [A-Za-z0-9_-] tokens.
func SanitizeToolID(id string) string {
	if id == "" {
		return NewID("toolu_")
	}
	clean := true
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			clean = false
			break
		}
	}
	if clean {
		return id
	}
	return "mp_" + base64.RawURLEncoding.EncodeToString([]byte(id))
}

// UnsanitizeToolID decodes tool IDs previously produced by SanitizeToolID.
func UnsanitizeToolID(id string) string {
	if !strings.HasPrefix(id, "mp_") {
		return id
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(id, "mp_"))
	if err != nil || len(raw) == 0 {
		return id
	}
	return string(raw)
}
