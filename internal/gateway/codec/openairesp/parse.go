package openairesp

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

type respInRequest struct {
	Model              string            `json:"model"`
	Instructions       string            `json:"instructions,omitempty"`
	Input              json.RawMessage   `json:"input"`
	Tools              []respInTool      `json:"tools,omitempty"`
	ToolChoice         json.RawMessage   `json:"tool_choice,omitempty"`
	ParallelToolCalls  *bool             `json:"parallel_tool_calls,omitempty"`
	Stream             bool              `json:"stream,omitempty"`
	MaxOutputTokens    int               `json:"max_output_tokens,omitempty"`
	Temperature        *float64          `json:"temperature,omitempty"`
	TopP               *float64          `json:"top_p,omitempty"`
	Reasoning          *respInReasoning  `json:"reasoning,omitempty"`
	Text               *respInTextConfig `json:"text,omitempty"`
	User               string            `json:"user,omitempty"`
	Store              *bool             `json:"store,omitempty"`
	PreviousResponseID string            `json:"previous_response_id,omitempty"`
	PromptCacheKey     string            `json:"prompt_cache_key,omitempty"`
	ServiceTier        string            `json:"service_tier,omitempty"`
}

type respInReasoning struct {
	Effort string `json:"effort,omitempty"`
}

type respInTextConfig struct {
	Format    *respInFormat `json:"format,omitempty"`
	Verbosity string        `json:"verbosity,omitempty"`
}

type respInFormat struct {
	Type        string          `json:"type"`
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"schema,omitempty"`
	Strict      *bool           `json:"strict,omitempty"`
}

type respInTool struct {
	raw               json.RawMessage
	Type              string          `json:"type"`
	Format            json.RawMessage `json:"format,omitempty"`
	Execution         string          `json:"execution,omitempty"`
	Tools             []respInTool    `json:"tools,omitempty"` // of a namespace
	Name              string          `json:"name,omitempty"`
	Description       string          `json:"description,omitempty"`
	Parameters        json.RawMessage `json:"parameters,omitempty"`
	Strict            *bool           `json:"strict,omitempty"`
	Engine            string          `json:"engine,omitempty"`
	MaxResults        int             `json:"max_results,omitempty"`
	MaxTotalResults   int             `json:"max_total_results,omitempty"`
	AllowedDomains    []string        `json:"allowed_domains,omitempty"`
	ExcludedDomains   []string        `json:"excluded_domains,omitempty"`
	SearchContextSize string          `json:"search_context_size,omitempty"`
	UserLocation      json.RawMessage `json:"user_location,omitempty"`
	Filters           *struct {
		AllowedDomains  []string `json:"allowed_domains,omitempty"`
		BlockedDomains  []string `json:"blocked_domains,omitempty"`
		ExcludedDomains []string `json:"excluded_domains,omitempty"`
	} `json:"filters,omitempty"`
	Function *struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters,omitempty"`
		Strict      *bool           `json:"strict,omitempty"`
	} `json:"function,omitempty"`
}

func (t *respInTool) UnmarshalJSON(raw []byte) error {
	type plain respInTool
	if err := json.Unmarshal(raw, (*plain)(t)); err != nil {
		return err
	}
	t.raw = slices.Clone(raw)
	return nil
}

type respInItem struct {
	Type      string          `json:"type"`
	ID        string          `json:"id,omitempty"`
	Role      string          `json:"role,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Namespace string          `json:"namespace,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"` // a JSON string; an object on tool_search_call
	Input     string          `json:"input,omitempty"`
	Action    json.RawMessage `json:"action,omitempty"`
	Execution string          `json:"execution,omitempty"`
	Output    json.RawMessage `json:"output,omitempty"`
	Summary   []respTextItem  `json:"summary,omitempty"`
	Tools     []respInTool    `json:"tools,omitempty"` // of additional_tools and tool_search_output
}

type respTextItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ParseRequest parses an OpenAI Responses API JSON request into the gateway IR.
func (c *Codec) ParseRequest(modelHint string, body []byte) (*ir.Request, *ir.GatewayError) {
	var in respInRequest
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, ir.NewError(400, "invalid_json", "invalid OpenAI responses JSON: "+err.Error())
	}

	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = strings.TrimSpace(modelHint)
	}
	if model == "" {
		return nil, ir.NewError(400, "missing_model", "model is required")
	}

	req := &ir.Request{
		Source:             ir.ProtoOpenAIResp,
		Model:              model,
		Stream:             in.Stream,
		MaxTokens:          in.MaxOutputTokens,
		Temperature:        in.Temperature,
		TopP:               in.TopP,
		ParallelToolCalls:  in.ParallelToolCalls,
		User:               in.User,
		Store:              in.Store,
		PreviousResponseID: strings.TrimSpace(in.PreviousResponseID),
		PromptCacheKey:     in.PromptCacheKey,
		ServiceTier:        in.ServiceTier,
	}
	if in.Text != nil {
		req.Verbosity = in.Text.Verbosity
	}

	if in.Instructions != "" {
		req.System = append(req.System, ir.Part{Kind: ir.KindText, Text: in.Instructions})
	}

	if in.Reasoning != nil {
		if eff := ir.NormalizeEffort(in.Reasoning.Effort); eff != "" {
			req.Reasoning = ir.Reasoning{Effort: eff, Raw: true}
		}
	}

	if in.Text != nil && in.Text.Format != nil && in.Text.Format.Type != "" {
		req.Format = &ir.Format{
			Type:        in.Text.Format.Type,
			Name:        in.Text.Format.Name,
			Description: in.Text.Format.Description,
			Schema:      in.Text.Format.Schema,
			Strict:      in.Text.Format.Strict,
		}
	}

	if ge := addRespTools(req, in.Tools, ""); ge != nil {
		return nil, ge
	}

	if len(in.ToolChoice) > 0 && string(in.ToolChoice) != "null" {
		req.ToolChoice = parseRespToolChoice(in.ToolChoice)
		var named struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(in.ToolChoice, &named) == nil && req.WebSearch != nil {
			req.WebSearch.Forced = strings.HasPrefix(named.Type, "web_search")
		}
	}

	if err := parseRespInput(in.Input, req); err != nil {
		return nil, err
	}

	return req, nil
}

// addRespTools declares tools on req; namespace is the one that groups them, "" at the top level.
func addRespTools(req *ir.Request, tools []respInTool, namespace string) *ir.GatewayError {
	for _, t := range tools {
		switch {
		case t.Type == "openrouter:web_search":
			social := req.WebSearch != nil && req.WebSearch.IncludeSocial
			ws, ge := websearch.ParseOpenRouterTool(
				t.Parameters, t.Engine, t.MaxResults, t.MaxTotalResults,
				t.AllowedDomains, t.ExcludedDomains, t.SearchContextSize, t.UserLocation,
			)
			if ge != nil {
				return ge
			}
			ws.IncludeSocial = ws.IncludeSocial || social
			req.WebSearch = ws
			continue
		case t.Type == "x_search":
			if req.WebSearch == nil {
				req.WebSearch = &ir.WebSearchConfig{Engine: "auto", IncludeSocial: true, SourceDialect: "xai"}
			} else {
				req.WebSearch.IncludeSocial = true
			}
			continue
		case strings.HasPrefix(t.Type, "web_search"):
			allow := t.AllowedDomains
			excl := t.ExcludedDomains
			if t.Filters != nil {
				if len(allow) == 0 {
					allow = t.Filters.AllowedDomains
				}
				if len(excl) == 0 {
					excl = t.Filters.BlockedDomains
				}
				if len(excl) == 0 {
					excl = t.Filters.ExcludedDomains
				}
			}
			social := req.WebSearch != nil && req.WebSearch.IncludeSocial
			ws, ge := websearch.ParseOpenRouterTool(
				t.Parameters, t.Engine, t.MaxResults, t.MaxTotalResults,
				allow, excl, t.SearchContextSize, t.UserLocation,
			)
			if ge != nil {
				return ge
			}
			ws.SourceDialect = "openai"
			ws.IncludeSocial = ws.IncludeSocial || social
			req.WebSearch = ws
			continue
		}
		if t.Name == "" && t.Function != nil {
			t.Name, t.Description, t.Parameters, t.Strict = t.Function.Name, t.Function.Description, t.Function.Parameters, t.Function.Strict
		}
		switch t.Type {
		case "", "function":
			if t.Name == "" {
				continue
			}
			name, client := ir.NamespacedTool("", namespace, t.Name)
			req.AddTool(ir.Tool{
				Name:        name,
				Description: t.Description,
				Schema:      unsealedSchema(t.Parameters),
				Strict:      t.Strict != nil && *t.Strict,
				Client:      client,
			})
		case ir.ToolCustom:
			var format *ir.CustomFormat
			_ = json.Unmarshal(t.Format, &format)
			req.AddTool(ir.NewCustomTool(namespace, t.Name, t.Description, format))
		case "namespace":
			if ge := addRespTools(req, t.Tools, t.Name); ge != nil {
				return ge
			}
			req.Rewrote("tools.namespace", "each tool is sent as namespace__tool, without the namespace description")
		case ir.ToolLocalShell:
			req.AddTool(ir.NewLocalShellTool())
			req.Rewrote("tools.local_shell", "sent as a function")
		case ir.ToolSearch:
			if t.Execution != "client" {
				req.Dropped("tools.tool_search", "every deferred tool is listed instead")
				continue
			}
			req.AddTool(ir.Tool{
				Name:        ir.ToolSearch,
				Description: t.Description,
				Schema:      t.Parameters,
				Client:      ir.ClientTool{Type: ir.ToolSearch},
			})
		default:
			req.NativeTools = append(req.NativeTools, ir.NativeTool{Name: t.Type, Raw: t.raw})
		}
	}
	return nil
}

// unsealedSchema is a schema without the "encrypted" marks Codex puts on some parameters: only
// OpenAI's backend seals arguments, and the calls go back to Codex as plain ones.
func unsealedSchema(schema json.RawMessage) json.RawMessage {
	if !bytes.Contains(schema, []byte(`"encrypted"`)) {
		return schema
	}
	var v any
	if json.Unmarshal(schema, &v) != nil {
		return schema
	}
	var strip func(any)
	strip = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if _, mark := x["encrypted"].(bool); mark {
				delete(x, "encrypted")
			}
			for _, c := range x {
				strip(c)
			}
		case []any:
			for _, c := range x {
				strip(c)
			}
		}
	}
	strip(v)
	out, _ := json.Marshal(v)
	return out
}

func parseRespToolChoice(raw json.RawMessage) ir.ToolChoice {
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return ir.ToolChoice{Mode: strings.ToLower(str)}
	}
	type ref struct {
		Type      string `json:"type"`
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	}
	var obj struct {
		ref
		Mode  string `json:"mode"`
		Tools []ref  `json:"tools"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return ir.ToolChoice{}
	}
	upstreamName := func(r ref) string {
		if r.Name == "" && (r.Type == ir.ToolLocalShell || r.Type == ir.ToolSearch) {
			return r.Type
		}
		return ir.FlatToolName(r.Namespace, r.Name)
	}
	if obj.Type == "allowed_tools" {
		choice := ir.ToolChoice{Mode: obj.Mode}
		for _, t := range obj.Tools {
			if name := upstreamName(t); name != "" {
				choice.Allowed = append(choice.Allowed, name)
			}
		}
		return choice
	}
	if name := upstreamName(obj.ref); name != "" {
		return ir.ToolChoice{Mode: "tool", Name: name}
	}
	return ir.ToolChoice{}
}

func parseRespInput(raw json.RawMessage, req *ir.Request) *ir.GatewayError {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		if str != "" {
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleUser,
				Parts: []ir.Part{{Kind: ir.KindText, Text: str}},
			})
		}
		return nil
	}

	var items []respInItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return ir.NewError(400, "invalid_input", "input must be a string or array of items")
	}

	appendAssistantPart := func(p ir.Part) {
		n := len(req.Messages)
		if n > 0 && req.Messages[n-1].Role == ir.RoleAssistant {
			req.Messages[n-1].Parts = append(req.Messages[n-1].Parts, p)
			return
		}
		req.Messages = append(req.Messages, ir.Message{
			Role:  ir.RoleAssistant,
			Parts: []ir.Part{p},
		})
	}

	for _, it := range items {
		itemType := it.Type
		if itemType == "" && it.Role != "" {
			itemType = "message"
		}
		switch itemType {
		case "message":
			role := strings.ToLower(strings.TrimSpace(it.Role))
			codec.NoteUploads(req, it.Content)
			parts := parseRespContent(it.Content)
			switch role {
			case "system", "developer":
				req.AddSystem(parts)
			case "assistant":
				for _, p := range parts {
					appendAssistantPart(p)
				}
			default:
				req.Messages = append(req.Messages, ir.Message{
					Role:  ir.RoleUser,
					Parts: parts,
				})
			}

		case "reasoning":
			var txt strings.Builder
			for _, s := range it.Summary {
				txt.WriteString(s.Text)
			}
			for _, p := range parseRespContent(it.Content) {
				if p.Text != "" {
					txt.WriteString(p.Text)
				}
			}
			if txt.Len() > 0 {
				appendAssistantPart(ir.Part{Kind: ir.KindThought, Text: txt.String()})
			}

		case "function_call", "custom_tool_call", "local_shell_call", "tool_search_call":
			var name, args string
			var client ir.ClientTool
			switch itemType {
			case "function_call":
				name, client = ir.NamespacedTool("", it.Namespace, it.Name)
				args = respArguments(it.Arguments)
			case "custom_tool_call":
				name, client = ir.NamespacedTool(ir.ToolCustom, it.Namespace, it.Name)
				args = ir.CustomArgs(it.Input)
			case "local_shell_call":
				name, client.Type = ir.ToolLocalShell, ir.ToolLocalShell
				args = ir.LocalShellArgs(it.Action)
			case "tool_search_call":
				if it.Execution != "client" {
					continue // the backend's own search, over tools it listed itself
				}
				name, client.Type = ir.ToolSearch, ir.ToolSearch
				args = respArguments(it.Arguments)
			}
			callID := firstNonEmpty(it.CallID, it.ID)
			if callID == "" {
				callID = ir.StableCallID(len(req.Messages), 0, name, args)
			}
			appendAssistantPart(ir.Part{
				Kind:   ir.KindToolCall,
				CallID: callID,
				Name:   name,
				Args:   args,
				Client: client,
			})

		case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
			parts := parseRespContent(it.Output)
			req.Messages = append(req.Messages, ir.Message{
				Role: ir.RoleTool,
				Parts: []ir.Part{{
					Kind:        ir.KindToolResult,
					CallID:      firstNonEmpty(it.CallID, it.ID),
					Result:      ir.TextOf(parts),
					ResultParts: nonTextRespParts(parts),
				}},
			})

		case "tool_search_output":
			if it.Execution != "client" && it.CallID == "" {
				continue
			}
			known := len(req.Tools)
			if ge := addRespTools(req, it.Tools, ""); ge != nil {
				return ge
			}
			result := "No tools matched the search."
			if names := respToolNames(it.Tools, ""); len(names) > 0 {
				result = "These tools are now available to call: " + strings.Join(names, ", ")
			}
			if len(req.Tools) > known {
				req.Rewrote("input.tool_search_output", "the tools it found are listed with the others")
			}
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleTool,
				Parts: []ir.Part{{Kind: ir.KindToolResult, CallID: it.CallID, Name: ir.ToolSearch, Result: result}},
			})

		case "additional_tools":
			if ge := addRespTools(req, it.Tools, ""); ge != nil {
				return ge
			}

		case "web_search_call":
			// The search is part of the answer that follows it.

		default:
			req.Dropped("input."+itemType, "this item has no form in other protocols")
		}
	}

	return nil
}

// respToolNames are the names the model calls tools by.
func respToolNames(tools []respInTool, namespace string) []string {
	var names []string
	for _, t := range tools {
		if t.Type == "namespace" {
			names = append(names, respToolNames(t.Tools, t.Name)...)
		} else if t.Name != "" {
			names = append(names, ir.FlatToolName(namespace, t.Name))
		}
	}
	return names
}

func parseRespContent(raw json.RawMessage) []ir.Part {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		if str == "" {
			return nil
		}
		return []ir.Part{{Kind: ir.KindText, Text: str}}
	}

	var items []struct {
		Type     string          `json:"type"`
		Text     string          `json:"text"`
		Refusal  string          `json:"refusal"`
		ImageURL json.RawMessage `json:"image_url"`
		Detail   string          `json:"detail"`
		FileData string          `json:"file_data"`
		FileURL  string          `json:"file_url"`
		Filename string          `json:"filename"`
		MimeType string          `json:"mime_type"`

		InputAudio codec.InputAudio `json:"input_audio"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}

	var parts []ir.Part
	for _, it := range items {
		switch it.Type {
		case "input_text", "output_text", "text", "reasoning_text", "":
			if it.Text != "" {
				parts = append(parts, ir.Part{Kind: ir.KindText, Text: it.Text})
			}
		case "refusal":
			if it.Refusal != "" {
				parts = append(parts, ir.Part{Kind: ir.KindRefusal, Text: it.Refusal})
			}
		case "input_image":
			urlStr, detail := extractRespImage(it.ImageURL, it.Detail)
			if urlStr != "" {
				p := ir.Part{Kind: ir.KindImage, URL: urlStr, Detail: detail}
				if mime, data, ok := codec.DecodeDataURL(urlStr); ok {
					p.Mime = mime
					p.Data = data
				}
				parts = append(parts, p)
			}
		case "input_audio":
			parts = append(parts, it.InputAudio.Parts()...)
		case "input_file":
			if it.FileURL != "" && it.FileData == "" {
				parts = append(parts, ir.Part{Kind: ir.KindFile, URL: it.FileURL, Filename: it.Filename, Mime: it.MimeType})
			}
			if it.FileData != "" {
				p := ir.Part{
					Kind:     ir.KindFile,
					URL:      it.FileData,
					Filename: it.Filename,
					Mime:     it.MimeType,
				}
				if mime, data, ok := codec.DecodeDataURL(it.FileData); ok {
					p.Mime = mime
					p.Data = data
				}
				parts = append(parts, p)
			}
		}
	}
	return parts
}

func extractRespImage(raw json.RawMessage, fallbackDetail string) (string, string) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", fallbackDetail
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str, fallbackDetail
	}
	var obj struct {
		URL    string `json:"url"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		detail := obj.Detail
		if detail == "" {
			detail = fallbackDetail
		}
		return obj.URL, detail
	}
	return "", fallbackDetail
}

func nonTextRespParts(parts []ir.Part) []ir.Part {
	var out []ir.Part
	for _, p := range parts {
		if p.Kind != ir.KindText && p.Kind != "" {
			out = append(out, p)
		}
	}
	return out
}
