package anthropic

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

type anthInRequest struct {
	Model         string            `json:"model"`
	System        json.RawMessage   `json:"system,omitempty"`
	Messages      []anthInMessage   `json:"messages"`
	MaxTokens     int               `json:"max_tokens,omitempty"`
	Stream        bool              `json:"stream,omitempty"`
	Temperature   *float64          `json:"temperature,omitempty"`
	TopP          *float64          `json:"top_p,omitempty"`
	TopK          *int              `json:"top_k,omitempty"`
	StopSequences []string          `json:"stop_sequences,omitempty"`
	Tools         []anthInTool      `json:"tools,omitempty"`
	ToolChoice    *anthInToolChoice `json:"tool_choice,omitempty"`
	Thinking      *anthInThinking   `json:"thinking,omitempty"`
	OutputConfig  *anthOutputConfig `json:"output_config,omitempty"`
	Metadata      *struct {
		UserID string `json:"user_id,omitempty"`
	} `json:"metadata,omitempty"`
}

type anthInThinking struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens,omitempty"`
}

type anthOutputConfig struct {
	Effort string `json:"effort,omitempty"`
	Format *struct {
		Type   string          `json:"type"`
		Schema json.RawMessage `json:"schema,omitempty"`
	} `json:"format,omitempty"`
}

type anthInTool struct {
	Type              string          `json:"type,omitempty"`
	Name              string          `json:"name"`
	Description       string          `json:"description,omitempty"`
	InputSchema       json.RawMessage `json:"input_schema,omitempty"`
	Parameters        json.RawMessage `json:"parameters,omitempty"`
	Engine            string          `json:"engine,omitempty"`
	MaxResults        int             `json:"max_results,omitempty"`
	MaxTotalResults   int             `json:"max_total_results,omitempty"`
	MaxUses           int             `json:"max_uses,omitempty"`
	AllowedDomains    []string        `json:"allowed_domains,omitempty"`
	ExcludedDomains   []string        `json:"excluded_domains,omitempty"`
	BlockedDomains    []string        `json:"blocked_domains,omitempty"`
	SearchContextSize string          `json:"search_context_size,omitempty"`
	UserLocation      json.RawMessage `json:"user_location,omitempty"`
}

type anthInToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name,omitempty"`
	DisableParallelToolUse *bool  `json:"disable_parallel_tool_use,omitempty"`
}

type anthInMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type anthInBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	Thinking  string          `json:"thinking,omitempty"`
	Signature string          `json:"signature,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Source    *anthMediaSrc   `json:"source,omitempty"`
	Title     string          `json:"title,omitempty"`     // of a document or search_result
	Context   string          `json:"context,omitempty"`   // of a document
	ToolName  string          `json:"tool_name,omitempty"` // of a tool_reference
}

type anthMediaSrc struct {
	Type      string          `json:"type"`
	MediaType string          `json:"media_type,omitempty"`
	Data      string          `json:"data,omitempty"`
	URL       string          `json:"url,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"` // a string or text blocks
}

// UnmarshalJSON also takes a search_result's source, which is a string.
func (s *anthMediaSrc) UnmarshalJSON(raw []byte) error {
	if json.Unmarshal(raw, &s.URL) == nil {
		return nil
	}
	type plain anthMediaSrc
	return json.Unmarshal(raw, (*plain)(s))
}

// ParseRequest parses an Anthropic Messages API JSON payload into the gateway IR.
func (c *Codec) ParseRequest(modelHint string, body []byte) (*ir.Request, *ir.GatewayError) {
	var in anthInRequest
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, ir.NewError(400, "invalid_json", "invalid Anthropic messages JSON: "+err.Error())
	}

	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = strings.TrimSpace(modelHint)
	}
	if model == "" {
		return nil, ir.NewError(400, "missing_model", "model is required")
	}

	req := &ir.Request{
		Source:      ir.ProtoAnthropic,
		Model:       model,
		Stream:      in.Stream,
		MaxTokens:   in.MaxTokens,
		Temperature: in.Temperature,
		TopP:        in.TopP,
		TopK:        in.TopK,
		Stop:        in.StopSequences,
	}
	if in.Metadata != nil {
		req.User = in.Metadata.UserID
	}

	if len(in.System) > 0 && string(in.System) != "null" {
		req.System = parseSystemBlocks(in.System)
	}

	if in.Thinking != nil {
		switch strings.ToLower(in.Thinking.Type) {
		case "enabled":
			budget := in.Thinking.BudgetTokens
			req.Reasoning = ir.Reasoning{
				Budget: budget,
				Effort: ir.BudgetToEffort(budget),
				Raw:    true,
			}
		case "adaptive":
			req.Reasoning = ir.Reasoning{Effort: "medium", Raw: true}
		case "disabled":
			req.Reasoning = ir.Reasoning{Effort: "none", Raw: true}
		}
	}
	if in.OutputConfig != nil {
		if eff := ir.NormalizeEffort(in.OutputConfig.Effort); eff != "" {
			req.Reasoning.Effort = eff
			req.Reasoning.Raw = true
		}
		if in.OutputConfig.Format != nil && in.OutputConfig.Format.Type != "" {
			req.Format = &ir.Format{
				Type:   in.OutputConfig.Format.Type,
				Schema: in.OutputConfig.Format.Schema,
			}
		}
	}

	for _, t := range in.Tools {
		if t.Type == "openrouter:web_search" {
			ws, ge := websearch.ParseOpenRouterTool(
				t.Parameters, t.Engine, t.MaxResults, t.MaxTotalResults,
				t.AllowedDomains, t.ExcludedDomains, t.SearchContextSize, t.UserLocation,
			)
			if ge != nil {
				return nil, ge
			}
			req.WebSearch = ws
			continue
		}
		if strings.HasPrefix(t.Type, "web_search") {
			excl := t.ExcludedDomains
			if len(excl) == 0 {
				excl = t.BlockedDomains
			}
			ws, ge := websearch.ParseOpenRouterTool(
				t.Parameters, t.Engine, t.MaxResults, t.MaxTotalResults,
				t.AllowedDomains, excl, t.SearchContextSize, t.UserLocation,
			)
			if ge != nil {
				return nil, ge
			}
			ws.MaxUses = t.MaxUses
			ws.ToolVersion = t.Type
			ws.SourceDialect = "anthropic"
			req.WebSearch = ws
			continue
		}
		if strings.HasPrefix(t.Type, "tool_search_tool") {
			req.Dropped("tools.tool_search", "every deferred tool is listed instead")
			continue
		}
		if t.Type != "" && t.Type != "custom" && len(t.InputSchema) == 0 {
			if !clientRun(t.Type) {
				req.NativeTools = append(req.NativeTools, ir.NativeTool{Name: t.Type})
				continue
			}
			req.Rewrote("tools."+t.Name, "sent as a function without the schema built into Claude")
		}
		if t.Name == "" {
			continue
		}
		req.Tools = append(req.Tools, ir.Tool{
			Name:        t.Name,
			Description: t.Description,
			Schema:      t.InputSchema,
		})
	}

	if in.ToolChoice != nil {
		switch strings.ToLower(in.ToolChoice.Type) {
		case "auto":
			req.ToolChoice = ir.ToolChoice{Mode: "auto"}
		case "any":
			req.ToolChoice = ir.ToolChoice{Mode: "required"}
		case "none":
			req.ToolChoice = ir.ToolChoice{Mode: "none"}
		case "tool":
			req.ToolChoice = ir.ToolChoice{Mode: "tool", Name: in.ToolChoice.Name}
		}
		if in.ToolChoice.DisableParallelToolUse != nil {
			val := !*in.ToolChoice.DisableParallelToolUse
			req.ParallelToolCalls = &val
		}
	}

	for _, msg := range in.Messages {
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		blocks := parseAnthropicBlocks(msg.Content)
		if role == "system" {
			req.AddSystem(parseSystemBlocks(msg.Content))
			continue
		}
		if role == "assistant" {
			var parts []ir.Part
			for _, b := range blocks {
				switch b.Type {
				case "text":
					if b.Text != "" {
						parts = append(parts, ir.Part{Kind: ir.KindText, Text: b.Text})
					}
				case "thinking":
					if b.Signature != "" && b.Thinking != "" {
						ir.DefaultSigStore.SaveThought(b.Thinking, b.Signature)
					}
					parts = append(parts, ir.Part{
						Kind:      ir.KindThought,
						Text:      b.Thinking,
						Signature: b.Signature,
					})
				case "tool_use", "server_tool_use":
					callID := ir.UnsanitizeToolID(b.ID)
					if callID == "" {
						callID = ir.StableCallID(len(req.Messages), len(parts), b.Name, string(b.Input))
					}
					args := "{}"
					if len(b.Input) > 0 && string(b.Input) != "null" {
						args = string(b.Input)
					}
					parts = append(parts, ir.Part{
						Kind:   ir.KindToolCall,
						CallID: callID,
						Name:   b.Name,
						Args:   args,
					})
				}
			}
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleAssistant,
				Parts: parts,
			})
			continue
		}

		// User message may interleave tool_result blocks with text/image/document blocks.
		var toolResults []ir.Part
		var userParts []ir.Part
		blockToPart := func(b anthInBlock) (ir.Part, bool) {
			p, ok := blockToPart(b)
			if !ok && b.Type != "text" && b.Type != "" {
				req.Dropped("messages."+b.Type, "Nexus cannot read this block")
			}
			return p, ok
		}
		for _, b := range blocks {
			switch b.Type {
			case "tool_result":
				subBlocks := parseAnthropicBlocks(b.Content)
				var subParts []ir.Part
				for _, sb := range subBlocks {
					if p, ok := blockToPart(sb); ok {
						subParts = append(subParts, p)
					}
				}
				resText := ir.TextOf(subParts)
				toolResults = append(toolResults, ir.Part{
					Kind:        ir.KindToolResult,
					CallID:      ir.UnsanitizeToolID(b.ToolUseID),
					Result:      resText,
					IsError:     b.IsError,
					ResultParts: nonTextParts(subParts),
				})
			default:
				if p, ok := blockToPart(b); ok {
					userParts = append(userParts, p)
				}
			}
		}
		if len(toolResults) > 0 {
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleTool,
				Parts: toolResults,
			})
		}
		if len(userParts) > 0 || len(toolResults) == 0 {
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleUser,
				Parts: userParts,
			})
		}
	}

	return req, nil
}

// clientRun reports Claude's built-in tools that the client runs itself.
func clientRun(toolType string) bool {
	for _, prefix := range []string{"bash_", "text_editor_", "memory_", "computer_"} {
		if strings.HasPrefix(toolType, prefix) {
			return true
		}
	}
	return false
}

func parseSystemBlocks(raw json.RawMessage) []ir.Part {
	var str string
	if json.Unmarshal(raw, &str) == nil {
		if str == "" {
			return nil
		}
		return []ir.Part{{Kind: ir.KindText, Text: str}}
	}
	var blocks []anthInBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	var out []ir.Part
	for _, b := range blocks {
		if b.Text != "" {
			out = append(out, ir.Part{Kind: ir.KindText, Text: b.Text})
		}
	}
	return out
}

func parseAnthropicBlocks(raw json.RawMessage) []anthInBlock {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		if str == "" {
			return nil
		}
		return []anthInBlock{{Type: "text", Text: str}}
	}
	var blocks []anthInBlock
	_ = json.Unmarshal(raw, &blocks) // a field of an unexpected type leaves the rest readable
	return blocks
}

// taggedText is a block only Claude has, as text that still says what it is.
func taggedText(tag, title, source, text string) ir.Part {
	head := "<" + tag
	if title != "" {
		head += " title=" + strconv.Quote(title)
	}
	if source != "" {
		head += " source=" + strconv.Quote(source)
	}
	return ir.Part{Kind: ir.KindText, Text: head + ">\n" + text + "\n</" + tag + ">\n"}
}

func blockToPart(b anthInBlock) (ir.Part, bool) {
	switch b.Type {
	case "text", "":
		if b.Text == "" {
			return ir.Part{}, false
		}
		return ir.Part{Kind: ir.KindText, Text: b.Text}, true
	case "image":
		if b.Source == nil {
			return ir.Part{}, false
		}
		if b.Source.Type == "base64" && b.Source.Data != "" {
			data, err := base64.StdEncoding.DecodeString(b.Source.Data)
			if err != nil {
				return ir.Part{}, false
			}
			return ir.Part{
				Kind: ir.KindImage,
				Mime: b.Source.MediaType,
				Data: data,
				URL:  codec.EncodeDataURL(b.Source.MediaType, data),
			}, true
		}
		if b.Source.URL != "" {
			return ir.Part{Kind: ir.KindImage, URL: b.Source.URL}, true
		}
	case "tool_reference":
		return ir.Part{Kind: ir.KindText, Text: "Tool " + b.ToolName + " is now available to call.\n"}, b.ToolName != ""
	case "search_result":
		text := ""
		for _, p := range parseSystemBlocks(b.Content) {
			text += p.Text
		}
		source := ""
		if b.Source != nil {
			source = b.Source.URL
		}
		return taggedText("search_result", b.Title, source, text), text != ""
	case "document":
		if b.Source == nil {
			return ir.Part{}, false
		}
		text := ""
		switch b.Source.Type {
		case "text":
			text = b.Source.Data
		case "content":
			for _, p := range parseSystemBlocks(b.Source.Content) {
				text += p.Text
			}
		case "url":
			return ir.Part{Kind: ir.KindFile, Mime: "application/pdf", URL: b.Source.URL, Filename: b.Title}, b.Source.URL != ""
		}
		if text != "" {
			if b.Context != "" {
				text = b.Context + "\n\n" + text
			}
			return taggedText("document", b.Title, "", text), true
		}
		if b.Source.Type == "base64" && b.Source.Data != "" {
			data, err := base64.StdEncoding.DecodeString(b.Source.Data)
			if err != nil {
				return ir.Part{}, false
			}
			return ir.Part{
				Kind:     ir.KindFile,
				Mime:     b.Source.MediaType,
				Data:     data,
				URL:      codec.EncodeDataURL(b.Source.MediaType, data),
				Filename: b.Title,
			}, true
		}
	}
	return ir.Part{}, false
}

func nonTextParts(parts []ir.Part) []ir.Part {
	var out []ir.Part
	for _, p := range parts {
		if p.Kind != ir.KindText && p.Kind != "" {
			out = append(out, p)
		}
	}
	return out
}
