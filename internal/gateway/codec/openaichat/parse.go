package openaichat

import (
	"encoding/json"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

type chatRequest struct {
	Model               string            `json:"model"`
	Messages            []chatInMessage   `json:"messages"`
	Tools               []chatInTool      `json:"tools,omitempty"`
	ToolChoice          json.RawMessage   `json:"tool_choice,omitempty"`
	ParallelToolCalls   *bool             `json:"parallel_tool_calls,omitempty"`
	Stream              bool              `json:"stream,omitempty"`
	Store               *bool             `json:"store,omitempty"`
	StreamOptions       *chatStreamOpts   `json:"stream_options,omitempty"`
	MaxTokens           int               `json:"max_tokens,omitempty"`
	MaxCompletionTokens int               `json:"max_completion_tokens,omitempty"`
	Temperature         *float64          `json:"temperature,omitempty"`
	TopP                *float64          `json:"top_p,omitempty"`
	Seed                *int64            `json:"seed,omitempty"`
	Stop                json.RawMessage   `json:"stop,omitempty"`
	PresencePenalty     *float64          `json:"presence_penalty,omitempty"`
	FrequencyPenalty    *float64          `json:"frequency_penalty,omitempty"`
	ReasoningEffort     string            `json:"reasoning_effort,omitempty"`
	Reasoning           *chatReasoningObj `json:"reasoning,omitempty"`
	Thinking            *chatThinkingObj  `json:"thinking,omitempty"`
	ResponseFormat      *chatRespFormat   `json:"response_format,omitempty"`
	Plugins             []chatInPlugin    `json:"plugins,omitempty"`
	WebSearchOptions    json.RawMessage   `json:"web_search_options,omitempty"`
	SearchDomainFilter  []string          `json:"search_domain_filter,omitempty"`
	SearchRecencyFilter string            `json:"search_recency_filter,omitempty"`
	EnableSearch        *bool             `json:"enable_search,omitempty"`
	SearchParameters    json.RawMessage   `json:"search_parameters,omitempty"`
	User                string            `json:"user,omitempty"`
	Verbosity           string            `json:"verbosity,omitempty"`
	PromptCacheKey      string            `json:"prompt_cache_key,omitempty"`
	ServiceTier         string            `json:"service_tier,omitempty"`
}

type chatInPlugin struct {
	ID         string `json:"id"`
	Engine     string `json:"engine,omitempty"`
	MaxResults int    `json:"max_results,omitempty"`
}

type chatStreamOpts struct {
	IncludeUsage *bool `json:"include_usage,omitempty"`
}

type chatReasoningObj struct {
	Effort    string `json:"effort,omitempty"`
	MaxTokens int    `json:"max_tokens,omitempty"`
}

type chatThinkingObj struct {
	Type         string `json:"type,omitempty"`
	BudgetTokens int    `json:"budget_tokens,omitempty"`
}

type chatRespFormat struct {
	Type       string          `json:"type"`
	JSONSchema *chatJSONSchema `json:"json_schema,omitempty"`
}

type chatJSONSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"schema,omitempty"`
	Strict      *bool           `json:"strict,omitempty"`
}

type chatInTool struct {
	Type              string          `json:"type"`
	Function          *chatInFuncDef  `json:"function,omitempty"`
	Custom            *chatInCustom   `json:"custom,omitempty"`
	Parameters        json.RawMessage `json:"parameters,omitempty"`
	Engine            string          `json:"engine,omitempty"`
	MaxResults        int             `json:"max_results,omitempty"`
	MaxTotalResults   int             `json:"max_total_results,omitempty"`
	AllowedDomains    []string        `json:"allowed_domains,omitempty"`
	ExcludedDomains   []string        `json:"excluded_domains,omitempty"`
	SearchContextSize string          `json:"search_context_size,omitempty"`
	UserLocation      json.RawMessage `json:"user_location,omitempty"`
}

// chatInCustom declares a custom tool; a grammar is nested one level deeper than in Responses.
type chatInCustom struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Format      *struct {
		Type    string           `json:"type"`
		Grammar *ir.CustomFormat `json:"grammar,omitempty"`
	} `json:"format,omitempty"`
}

type chatInFuncDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
	Strict      *bool           `json:"strict,omitempty"`
}

type chatInMessage struct {
	Role             string          `json:"role"`
	Name             string          `json:"name,omitempty"`
	Content          json.RawMessage `json:"content,omitempty"`
	Refusal          string          `json:"refusal,omitempty"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	Reasoning        string          `json:"reasoning,omitempty"`
	ToolCalls        []chatInToolRef `json:"tool_calls,omitempty"`
	FunctionCall     *chatInFuncCall `json:"function_call,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
}

type chatInToolRef struct {
	Index    *int            `json:"index,omitempty"`
	ID       string          `json:"id,omitempty"`
	Type     string          `json:"type,omitempty"`
	Function *chatInFuncCall `json:"function,omitempty"`
	Custom   *chatCustomCall `json:"custom,omitempty"`
}

// chatCustomCall is a call of a custom tool: free-form input in place of JSON arguments.
type chatCustomCall struct {
	Name  string `json:"name,omitempty"`
	Input string `json:"input"`
}

type chatInFuncCall struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// ParseRequest parses an OpenAI Chat Completions JSON request into the gateway IR.
func (c *Codec) ParseRequest(modelHint string, body []byte) (*ir.Request, *ir.GatewayError) {
	var in chatRequest
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, ir.NewError(400, "invalid_json", "invalid OpenAI chat completions JSON: "+err.Error())
	}

	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = strings.TrimSpace(modelHint)
	}
	if model == "" {
		return nil, ir.NewError(400, "missing_model", "model is required")
	}

	maxTok := in.MaxCompletionTokens
	if maxTok <= 0 {
		maxTok = in.MaxTokens
	}

	req := &ir.Request{
		Source:            ir.ProtoOpenAIChat,
		Model:             model,
		Stream:            in.Stream,
		Store:             in.Store,
		MaxTokens:         maxTok,
		Temperature:       in.Temperature,
		TopP:              in.TopP,
		Seed:              in.Seed,
		PresencePenalty:   in.PresencePenalty,
		FrequencyPenalty:  in.FrequencyPenalty,
		ParallelToolCalls: in.ParallelToolCalls,
		User:              in.User,
		Verbosity:         in.Verbosity,
		PromptCacheKey:    in.PromptCacheKey,
		ServiceTier:       in.ServiceTier,
	}

	if in.StreamOptions != nil && in.StreamOptions.IncludeUsage != nil {
		req.IncludeUsage = in.StreamOptions.IncludeUsage
	}

	if len(in.Stop) > 0 && string(in.Stop) != "null" {
		req.Stop = parseStop(in.Stop)
	}

	// Parse reasoning / thinking controls.
	if eff := ir.NormalizeEffort(in.ReasoningEffort); eff != "" {
		req.Reasoning = ir.Reasoning{Effort: eff, Raw: true}
	} else if in.Reasoning != nil {
		req.Reasoning = ir.Reasoning{
			Effort: ir.NormalizeEffort(in.Reasoning.Effort),
			Budget: in.Reasoning.MaxTokens,
			Raw:    true,
		}
	} else if in.Thinking != nil {
		switch strings.ToLower(in.Thinking.Type) {
		case "enabled":
			req.Reasoning = ir.Reasoning{
				Budget: in.Thinking.BudgetTokens,
				Effort: ir.BudgetToEffort(in.Thinking.BudgetTokens),
				Raw:    true,
			}
			if req.Reasoning.Budget == 0 {
				req.Reasoning.Budget = 8192
				req.Reasoning.Effort = "medium"
			}
		case "disabled":
			req.Reasoning = ir.Reasoning{Effort: "none", Raw: true}
		}
	}

	if in.ResponseFormat != nil && in.ResponseFormat.Type != "" {
		f := &ir.Format{Type: in.ResponseFormat.Type}
		if in.ResponseFormat.JSONSchema != nil {
			f.Name = in.ResponseFormat.JSONSchema.Name
			f.Description = in.ResponseFormat.JSONSchema.Description
			f.Schema = in.ResponseFormat.JSONSchema.Schema
			f.Strict = in.ResponseFormat.JSONSchema.Strict
		}
		req.Format = f
	}

	for _, t := range in.Tools {
		switch t.Type {
		case "openrouter:web_search":
			ws, ge := websearch.ParseOpenRouterTool(
				t.Parameters, t.Engine, t.MaxResults, t.MaxTotalResults,
				t.AllowedDomains, t.ExcludedDomains, t.SearchContextSize, t.UserLocation,
			)
			if ge != nil {
				return nil, ge
			}
			req.WebSearch = ws
			continue
		case "web_search", "web_search_preview", "web_search_preview_2025_03_11":
			ws, ge := websearch.ParseOpenRouterTool(
				t.Parameters, t.Engine, t.MaxResults, t.MaxTotalResults,
				t.AllowedDomains, t.ExcludedDomains, t.SearchContextSize, t.UserLocation,
			)
			if ge != nil {
				return nil, ge
			}
			ws.SourceDialect = "openai"
			req.WebSearch = ws
			continue
		}
		if t.Custom != nil && t.Custom.Name != "" {
			format := &ir.CustomFormat{}
			if f := t.Custom.Format; f != nil {
				if f.Grammar != nil {
					*format = *f.Grammar
				}
				format.Type = f.Type
			}
			req.AddTool(ir.NewCustomTool("", t.Custom.Name, t.Custom.Description, format))
			continue
		}
		if t.Function == nil && t.Type != "" && t.Type != "function" {
			req.NativeTools = append(req.NativeTools, ir.NativeTool{Name: t.Type})
			continue
		}
		if t.Function == nil || t.Function.Name == "" {
			continue
		}
		strict := t.Function.Strict != nil && *t.Function.Strict
		req.Tools = append(req.Tools, ir.Tool{
			Name:        t.Function.Name,
			Description: t.Function.Description,
			Schema:      t.Function.Parameters,
			Strict:      strict,
		})
	}
	if req.WebSearch == nil {
		for _, pl := range in.Plugins {
			if strings.EqualFold(strings.TrimSpace(pl.ID), "web") {
				eng, ge := ir.ParseWebSearchEngine(pl.Engine)
				if ge != nil {
					return nil, ge
				}
				req.WebSearch = &ir.WebSearchConfig{
					Engine:        eng,
					MaxResults:    pl.MaxResults,
					SourceDialect: "openrouter",
				}
				break
			}
		}
	}
	if wsOpts, ge := websearch.ParseWebSearchOptions(in.WebSearchOptions); ge != nil {
		return nil, ge
	} else if wsOpts != nil {
		if req.WebSearch == nil {
			req.WebSearch = wsOpts
		} else {
			if req.WebSearch.SearchContextSize == "" {
				req.WebSearch.SearchContextSize = wsOpts.SearchContextSize
			}
			if req.WebSearch.UserLocation == nil {
				req.WebSearch.UserLocation = wsOpts.UserLocation
			}
		}
	}
	if len(in.SearchDomainFilter) > 0 || strings.TrimSpace(in.SearchRecencyFilter) != "" {
		if req.WebSearch == nil {
			req.WebSearch = &ir.WebSearchConfig{Engine: "auto", SourceDialect: "perplexity"}
		} else if req.WebSearch.SourceDialect == "litellm" {
			req.WebSearch.SourceDialect = "perplexity"
		}
		var allowRaw, blockRaw []string
		for _, item := range in.SearchDomainFilter {
			trimmed := strings.TrimSpace(item)
			if strings.HasPrefix(trimmed, "-") {
				blockRaw = append(blockRaw, strings.TrimPrefix(trimmed, "-"))
			} else if trimmed != "" {
				allowRaw = append(allowRaw, trimmed)
			}
		}
		if len(req.WebSearch.AllowedDomains) == 0 {
			req.WebSearch.AllowedDomains = websearch.CleanDomains(allowRaw, 0)
		}
		if len(req.WebSearch.ExcludedDomains) == 0 {
			req.WebSearch.ExcludedDomains = websearch.CleanDomains(blockRaw, 0)
		}
		if rec := websearch.NormalizeRecency(in.SearchRecencyFilter); rec != "" && req.WebSearch.Recency == "" {
			req.WebSearch.Recency = rec
		}
	}
	if in.EnableSearch != nil && *in.EnableSearch && req.WebSearch == nil {
		req.WebSearch = &ir.WebSearchConfig{Engine: "auto", SourceDialect: "alibaba"}
	}
	if req.WebSearch == nil && len(in.SearchParameters) > 0 && strings.TrimSpace(string(in.SearchParameters)) != "null" {
		var sp struct {
			Mode    string `json:"mode"`
			Sources []struct {
				Type             string   `json:"type"`
				AllowedWebsites  []string `json:"allowed_websites"`
				ExcludedWebsites []string `json:"excluded_websites"`
			} `json:"sources"`
		}
		if json.Unmarshal(in.SearchParameters, &sp) == nil && !strings.EqualFold(strings.TrimSpace(sp.Mode), "off") {
			ws := &ir.WebSearchConfig{Engine: "auto", SourceDialect: "xai"}
			for _, src := range sp.Sources {
				switch strings.ToLower(strings.TrimSpace(src.Type)) {
				case "x", "twitter":
					ws.IncludeSocial = true
				case "web":
					if len(ws.AllowedDomains) == 0 {
						ws.AllowedDomains = websearch.CleanDomains(src.AllowedWebsites, 5)
					}
					if len(ws.ExcludedDomains) == 0 {
						ws.ExcludedDomains = websearch.CleanDomains(src.ExcludedWebsites, 5)
					}
				}
			}
			req.WebSearch = ws
		}
	}

	if len(in.ToolChoice) > 0 && string(in.ToolChoice) != "null" {
		req.ToolChoice = parseToolChoice(in.ToolChoice)
	}

	for _, msg := range in.Messages {
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		switch role {
		case "system", "developer":
			req.AddSystem(parseContentParts(msg.Content))
		case "user":
			codec.NoteUploads(req, msg.Content)
			parts := parseContentParts(msg.Content)
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleUser,
				Name:  msg.Name,
				Parts: parts,
			})
		case "assistant":
			var parts []ir.Part
			thought := msg.ReasoningContent
			if thought == "" {
				thought = msg.Reasoning
			}
			if thought != "" {
				parts = append(parts, ir.Part{Kind: ir.KindThought, Text: thought})
			}
			parts = append(parts, parseContentParts(msg.Content)...)
			if msg.Refusal != "" {
				parts = append(parts, ir.Part{Kind: ir.KindRefusal, Text: msg.Refusal})
			}
			for _, tc := range msg.ToolCalls {
				var client ir.ClientTool
				if tc.Custom != nil {
					client.Type = ir.ToolCustom
					tc.Function = &chatInFuncCall{Name: tc.Custom.Name, Arguments: ir.CustomArgs(tc.Custom.Input)}
				}
				if tc.Function == nil {
					continue
				}
				callID := tc.ID
				if callID == "" {
					callID = ir.StableCallID(len(req.Messages), len(parts), tc.Function.Name, tc.Function.Arguments)
				}
				parts = append(parts, ir.Part{
					Kind:   ir.KindToolCall,
					CallID: callID,
					Name:   tc.Function.Name,
					Args:   tc.Function.Arguments,
					Client: client,
				})
			}
			if msg.FunctionCall != nil && msg.FunctionCall.Name != "" {
				parts = append(parts, ir.Part{
					Kind:   ir.KindToolCall,
					CallID: ir.StableCallID(len(req.Messages), len(parts), msg.FunctionCall.Name, msg.FunctionCall.Arguments),
					Name:   msg.FunctionCall.Name,
					Args:   msg.FunctionCall.Arguments,
				})
			}
			req.Messages = append(req.Messages, ir.Message{
				Role:  ir.RoleAssistant,
				Name:  msg.Name,
				Parts: parts,
			})
		case "tool", "function":
			parts := parseContentParts(msg.Content)
			text := ir.TextOf(parts)
			callID := msg.ToolCallID
			if callID == "" {
				callID = msg.Name
			}
			req.Messages = append(req.Messages, ir.Message{
				Role: ir.RoleTool,
				Name: msg.Name,
				Parts: []ir.Part{{
					Kind:        ir.KindToolResult,
					CallID:      callID,
					Name:        msg.Name,
					Result:      text,
					ResultParts: nonTextParts(parts),
				}},
			})
		}
	}

	return req, nil
}

func parseStop(raw json.RawMessage) []string {
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if single != "" {
			return []string{single}
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	return nil
}

func parseToolChoice(raw json.RawMessage) ir.ToolChoice {
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return ir.ToolChoice{Mode: strings.ToLower(str)}
	}
	type named struct {
		Name string `json:"name"`
	}
	type ref struct {
		Function named `json:"function"`
		Custom   named `json:"custom"`
	}
	var obj struct {
		ref
		Allowed *struct {
			Mode  string `json:"mode"`
			Tools []ref  `json:"tools"`
		} `json:"allowed_tools"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return ir.ToolChoice{}
	}
	if obj.Allowed != nil {
		choice := ir.ToolChoice{Mode: obj.Allowed.Mode}
		for _, t := range obj.Allowed.Tools {
			if name := t.Function.Name + t.Custom.Name; name != "" {
				choice.Allowed = append(choice.Allowed, name)
			}
		}
		return choice
	}
	if name := obj.Function.Name + obj.Custom.Name; name != "" {
		return ir.ToolChoice{Mode: "tool", Name: name}
	}
	return ir.ToolChoice{}
}

func parseContentParts(raw json.RawMessage) []ir.Part {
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
		Type     string `json:"type"`
		Text     string `json:"text"`
		Thinking string `json:"thinking"`
		ImageURL *struct {
			URL    string `json:"url"`
			Detail string `json:"detail"`
		} `json:"image_url"`
		File *struct {
			FileData string `json:"file_data"`
			Filename string `json:"filename"`
			MimeType string `json:"mime_type"`
		} `json:"file"`
		InputAudio *struct {
			Data   string `json:"data"`
			Format string `json:"format"`
		} `json:"input_audio"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}

	var parts []ir.Part
	for _, it := range items {
		switch it.Type {
		case "text", "input_text", "output_text", "":
			if it.Text != "" {
				parts = append(parts, ir.Part{Kind: ir.KindText, Text: it.Text})
			}
		case "thinking":
			if it.Thinking != "" || it.Text != "" {
				txt := it.Thinking
				if txt == "" {
					txt = it.Text
				}
				parts = append(parts, ir.Part{Kind: ir.KindThought, Text: txt})
			}
		case "image_url":
			if it.ImageURL != nil && it.ImageURL.URL != "" {
				p := ir.Part{
					Kind:   ir.KindImage,
					URL:    it.ImageURL.URL,
					Detail: it.ImageURL.Detail,
				}
				if mime, data, ok := codec.DecodeDataURL(it.ImageURL.URL); ok {
					p.Mime = mime
					p.Data = data
				}
				parts = append(parts, p)
			}
		case "input_audio":
			if it.InputAudio == nil {
				continue
			}
			if data, err := codec.DecodeBase64Lenient(it.InputAudio.Data); err == nil && len(data) > 0 {
				mime := "audio/" + it.InputAudio.Format
				parts = append(parts, ir.Part{Kind: ir.KindFile, Mime: mime, Data: data, URL: codec.EncodeDataURL(mime, data)})
			}
		case "file":
			if it.File != nil && it.File.FileData != "" {
				p := ir.Part{
					Kind:     ir.KindFile,
					Filename: it.File.Filename,
					Mime:     it.File.MimeType,
					URL:      it.File.FileData,
				}
				if mime, data, ok := codec.DecodeDataURL(it.File.FileData); ok {
					p.Mime = mime
					p.Data = data
				}
				parts = append(parts, p)
			}
		}
	}
	return parts
}

// chatAudioFormat is the input_audio format of an audio type, or "" when Chat has none for it.
func chatAudioFormat(mime string) string {
	switch strings.ToLower(mime) {
	case "audio/wav", "audio/x-wav", "audio/wave":
		return "wav"
	case "audio/mp3", "audio/mpeg":
		return "mp3"
	}
	return ""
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
