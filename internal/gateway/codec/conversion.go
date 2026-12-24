package codec

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// SystemNote is a system message sent inside the conversation to a protocol that allows none there.
func SystemNote(text string) string {
	return "<system-reminder>\n" + text + "\n</system-reminder>"
}

// parsedFields are the top-level request fields each parser reads, and after the bar those that only
// matter to the client's own provider and lose nothing when left out.
var parsedFields = map[ir.Protocol]string{
	ir.ProtoOpenAIChat: "model messages tools tool_choice parallel_tool_calls stream store stream_options max_tokens " +
		"max_completion_tokens temperature top_p seed stop presence_penalty frequency_penalty reasoning_effort reasoning " +
		"thinking response_format plugins web_search_options search_domain_filter search_recency_filter enable_search " +
		"search_parameters user verbosity prompt_cache_key service_tier | metadata prompt_cache_retention safety_identifier",
	ir.ProtoOpenAIResp: "model instructions input tools tool_choice parallel_tool_calls stream max_output_tokens temperature " +
		"top_p reasoning text user store previous_response_id prompt_cache_key service_tier | metadata client_metadata " +
		"include stream_options prompt_cache_retention safety_identifier",
	ir.ProtoAnthropic: "model system messages max_tokens stream temperature top_p top_k stop_sequences tools tool_choice " +
		"thinking output_config metadata | cache_control",
	ir.ProtoGemini: "systemInstruction contents tools toolConfig generationConfig " +
		"generationConfig.maxOutputTokens generationConfig.temperature generationConfig.topP generationConfig.topK " +
		"generationConfig.seed generationConfig.stopSequences generationConfig.presencePenalty " +
		"generationConfig.frequencyPenalty generationConfig.responseMimeType generationConfig.responseSchema " +
		"generationConfig.responseJsonSchema generationConfig.thinkingConfig | model store labels",
}

// neutralValues ask for nothing, or for what every API does by default (n: 1, truncation: disabled).
var neutralValues = []string{"null", "false", "0", "1", `""`, "[]", "{}", `"auto"`, `"default"`, `"disabled"`}

// NoteUnparsed records the fields of the client's body that its parser does not read.
func NoteUnparsed(req *ir.Request, body []byte) {
	known := strings.Fields(parsedFields[req.Source])
	var note func(raw []byte, prefix string)
	note = func(raw []byte, prefix string) {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			return
		}
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			field := prefix + name
			if req.Source == ir.ProtoGemini {
				field = prefix + camelCase(name) // Gemini takes both spellings
			}
			switch {
			case field == "generationConfig" && req.Source == ir.ProtoGemini:
				note(fields[name], "generationConfig.")
			case !slices.Contains(known, field) && !slices.Contains(neutralValues, string(fields[name])):
				req.Dropped(field, "Nexus does not translate this field")
			}
		}
	}
	note(body, "")
}

// NoteUploads records content that only names a file kept at the client's own provider.
func NoteUploads(req *ir.Request, content json.RawMessage) {
	if bytes.Contains(content, []byte(`"file_id":`)) || bytes.Contains(content, []byte(`"video_url":`)) {
		req.Dropped("messages.file", "a file uploaded to the client's provider, or a video link, cannot be read here")
	}
}

func camelCase(s string) string {
	words := strings.Split(s, "_")
	for i, w := range words[1:] {
		if w != "" {
			words[i+1] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, "")
}

// NoteUnsupported records what req asks for that a request to target cannot say. What depends on more
// than the protocol is recorded by the builders.
func NoteUnsupported(req *ir.Request, target ir.Protocol, model string, q Quirks) {
	const chat, resp, claude, gemini = ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic, ir.ProtoGemini
	lacks := func(field string, asked bool, protos ...ir.Protocol) {
		if asked && slices.Contains(protos, target) {
			req.Dropped(field, "the upstream protocol has no such field")
		}
	}
	lacks("stop", len(req.Stop) > 0, resp)
	lacks("seed", req.Seed != nil, resp, claude)
	lacks("top_k", req.TopK != nil, chat, resp)
	lacks("presence_penalty", req.PresencePenalty != nil && *req.PresencePenalty != 0, resp, claude)
	lacks("frequency_penalty", req.FrequencyPenalty != nil && *req.FrequencyPenalty != 0, resp, claude)
	lacks("parallel_tool_calls", req.ParallelToolCalls != nil && !*req.ParallelToolCalls, gemini)

	tier := req.ServiceTier != "" && req.ServiceTier != "auto" && req.ServiceTier != "default"
	lacks("verbosity", req.Verbosity != "", claude, gemini)
	lacks("prompt_cache_key", req.PromptCacheKey != "", claude, gemini)
	lacks("service_tier", tier, claude, gemini)

	if target == chat || target == resp {
		refuses := func(field string, asked bool) {
			if asked {
				req.Dropped(field, "this model or backend does not take it")
			}
		}
		if target == chat && !IsStrictReasoningModel(model) {
			refuses("verbosity", req.Verbosity != "")
			refuses("prompt_cache_key", req.PromptCacheKey != "")
			refuses("service_tier", tier)
		}
		if q.MaxCompletionTokens && IsStrictReasoningModel(model) {
			refuses("temperature", req.Temperature != nil)
			refuses("top_p", req.TopP != nil)
		}
		refuses("reasoning_effort", q.OmitReasoningEffort && ir.EffectiveEffort(req.Reasoning) != "")
		refuses("parallel_tool_calls", q.OmitParallelToolCalls && req.ParallelToolCalls != nil && !*req.ParallelToolCalls)
	}

	if target == resp {
		return // it takes the rest as it is
	}
	for _, t := range req.Tools {
		if t.Client.Type == ir.ToolCustom {
			req.Rewrote("tools.custom", "sent as a function with one input string; a grammar is only described, not enforced")
			break
		}
	}
	for _, m := range req.Messages {
		if m.Role == ir.RoleSystem {
			req.Rewrote("messages.system", "kept in its place as a user turn marked as a system reminder")
			break
		}
	}
	if len(req.ToolChoice.Allowed) > 0 && !(target == gemini && req.ToolChoice.Mode == "required") {
		req.Rewrote("tool_choice.allowed_tools", "only the allowed tools are sent")
	}
}
