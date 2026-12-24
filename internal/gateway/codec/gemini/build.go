package gemini

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

const skipThoughtSignatureValidator = "skip_thought_signature_validator"

// BuildRequest encodes an IR Request into a Google Gemini v1beta generateContent JSON payload.
func (c *Codec) BuildRequest(req *ir.Request, upstreamModel string, _ bool, q codec.Quirks) ([]byte, *ir.GatewayError) {
	if req == nil {
		return nil, ir.NewError(400, "empty_request", "request is required")
	}

	model := upstreamModel
	if model == "" {
		model = req.Model
	}

	payload := make(map[string]any)

	sysText := req.SystemText()
	if sysText != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": sysText}},
		}
	}

	genCfg := make(map[string]any)
	if req.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		genCfg["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		genCfg["topP"] = *req.TopP
	}
	if req.TopK != nil {
		genCfg["topK"] = *req.TopK
	}
	if req.Seed != nil {
		genCfg["seed"] = *req.Seed
	}
	if len(req.Stop) > 0 {
		genCfg["stopSequences"] = req.Stop
	}
	if req.PresencePenalty != nil {
		genCfg["presencePenalty"] = *req.PresencePenalty
	}
	if req.FrequencyPenalty != nil {
		genCfg["frequencyPenalty"] = *req.FrequencyPenalty
	}
	if req.Format != nil && (req.Format.Type == "json_object" || req.Format.Type == "json_schema") {
		genCfg["responseMimeType"] = "application/json"
		if req.Format.Type == "json_schema" && len(req.Format.Schema) > 0 {
			genCfg["responseSchema"] = CleanSchemaForGemini(req.Format.Schema)
		}
	}
	if tc := buildThinkingConfig(model, req.Reasoning); tc != nil {
		genCfg["thinkingConfig"] = tc
	}
	if len(genCfg) > 0 {
		payload["generationConfig"] = genCfg
	}

	var objectFields map[string][]objectPath
	var toolsPayload []any
	tools := req.OfferedTools()
	if req.ToolChoice.Mode == "required" {
		tools = req.Tools // allowedFunctionNames narrows them
	}
	if len(tools) > 0 {
		objectFields = make(map[string][]objectPath)
		decls := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			d := map[string]any{"name": t.Name}
			if q.GeminiToolJSONSchema {
				if schema, paths := toolObjectSchema(t.Schema); schema != nil {
					d["parametersJsonSchema"] = schema
					objectFields[t.Name] = paths
				}
			}
			if d["parametersJsonSchema"] == nil {
				d["parameters"] = CleanSchemaForGemini(t.Schema)
			}
			if t.Description != "" {
				d["description"] = t.Description
			}
			decls = append(decls, d)
		}
		toolsPayload = append(toolsPayload, map[string]any{"functionDeclarations": decls})

		switch req.ToolChoice.Mode {
		case "auto":
			payload["toolConfig"] = map[string]any{
				"functionCallingConfig": map[string]any{"mode": "AUTO"},
			}
		case "none":
			payload["toolConfig"] = map[string]any{
				"functionCallingConfig": map[string]any{"mode": "NONE"},
			}
		case "required":
			config := map[string]any{"mode": "ANY"}
			if len(req.ToolChoice.Allowed) > 0 {
				config["allowedFunctionNames"] = req.ToolChoice.Allowed
			}
			payload["toolConfig"] = map[string]any{"functionCallingConfig": config}
		case "tool":
			if req.ToolChoice.Name != "" {
				payload["toolConfig"] = map[string]any{
					"functionCallingConfig": map[string]any{
						"mode":                 "ANY",
						"allowedFunctionNames": []string{req.ToolChoice.Name},
					},
				}
			}
		}
	}
	if len(toolsPayload) > 0 {
		payload["tools"] = toolsPayload
	}

	contents := buildGeminiContents(req.Messages, objectFields)
	if len(contents) == 0 {
		contents = []map[string]any{{
			"role":  "user",
			"parts": []map[string]any{{"text": " "}},
		}}
	}
	payload["contents"] = contents

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, ir.NewError(500, "marshal_error", err.Error())
	}
	if req.WebSearch != nil && q.WebSearchMode != "" {
		return websearch.Apply(q.WebSearchMode, c.Protocol(), model, raw, req.WebSearch)
	}
	return raw, nil
}

func isGeminiThinkingLevelModel(lowerModel string) bool {
	return strings.Contains(lowerModel, "gemini-3") ||
		strings.Contains(lowerModel, "gemini-4") ||
		strings.Contains(lowerModel, "carbon") ||
		strings.Contains(lowerModel, "hydrogen") ||
		strings.Contains(lowerModel, "argon")
}

func buildThinkingConfig(model string, r ir.Reasoning) map[string]any {
	eff := ir.EffectiveEffort(r)
	if eff == "" && r.Budget == 0 && !r.Raw {
		return nil
	}
	lowerModel := strings.ToLower(model)
	usesLevel := isGeminiThinkingLevelModel(lowerModel)

	if eff == "none" {
		if usesLevel && !strings.Contains(lowerModel, "flash") {
			return map[string]any{"thinkingLevel": "LOW"}
		}
		if usesLevel {
			return map[string]any{"thinkingLevel": "MINIMAL"}
		}
		return map[string]any{"thinkingBudget": 0}
	}

	if usesLevel {
		lvl := "MEDIUM"
		switch eff {
		case "minimal":
			lvl = "MINIMAL"
		case "low":
			lvl = "LOW"
		case "high", "xhigh", "max":
			lvl = "HIGH"
		}
		return map[string]any{
			"thinkingLevel":   lvl,
			"includeThoughts": true,
		}
	}

	budget := r.Budget
	if budget == 0 {
		budget = ir.EffortToBudget(eff)
	}
	if budget == 0 {
		budget = -1
	}
	return map[string]any{
		"thinkingBudget":  budget,
		"includeThoughts": true,
	}
}

func buildGeminiContents(msgs []ir.Message, objectFields map[string][]objectPath) []map[string]any {
	msgs = ir.NormalizeToolTurns(msgs)
	callNames := make(map[string]string)
	for _, msg := range msgs {
		if msg.Role == ir.RoleAssistant {
			for _, p := range msg.Parts {
				if p.Kind == ir.KindToolCall && p.CallID != "" && p.Name != "" {
					callNames[p.CallID] = p.Name
				}
			}
		}
	}

	type gemTurn struct {
		role   string
		parts  []map[string]any
		calls  []ir.Part
		sealed bool // never merge later parts into this turn
	}
	var turns []gemTurn

	appendTurn := func(role string, parts []map[string]any, calls []ir.Part) {
		if len(parts) == 0 {
			return
		}
		if len(turns) > 0 && turns[len(turns)-1].role == role && !turns[len(turns)-1].sealed {
			turns[len(turns)-1].parts = append(turns[len(turns)-1].parts, parts...)
			turns[len(turns)-1].calls = append(turns[len(turns)-1].calls, calls...)
			return
		}
		turns = append(turns, gemTurn{role: role, parts: parts, calls: calls})
	}

	for _, msg := range msgs {
		switch msg.Role {
		case ir.RoleSystem:
			appendTurn("user", []map[string]any{{"text": codec.SystemNote(ir.TextOf(msg.Parts))}}, nil)

		case ir.RoleUser:
			var parts []map[string]any
			for _, p := range msg.Parts {
				if gp, ok := partToGeminiUserPart(p); ok {
					parts = append(parts, gp)
				}
			}
			appendTurn("user", parts, nil)

		case ir.RoleTool:
			var parts, images []map[string]any
			for _, p := range msg.Parts {
				if p.Kind != ir.KindToolResult {
					continue
				}
				name := p.Name
				if name == "" {
					name = callNames[p.CallID]
				}
				if name == "" {
					name = "function"
				}
				respObj := buildFunctionResponseObj(p.Result)
				if p.IsError {
					respObj = map[string]any{"error": p.Result}
				}
				for _, rp := range p.ResultParts {
					if rp.Kind == ir.KindImage || rp.Kind == ir.KindFile {
						if gp, ok := partToGeminiUserPart(rp); ok {
							images = append(images, gp)
						}
					}
				}
				fr := map[string]any{
					"name":     name,
					"response": respObj,
				}
				if p.CallID != "" {
					fr["id"] = p.CallID
				}
				parts = append(parts, map[string]any{"functionResponse": fr})
			}
			appendTurn("user", parts, nil)
			if len(images) > 0 {
				// A functionResponse turn must hold exactly the responses; images a tool returned go
				// to the model in a user turn of their own right after it.
				turns[len(turns)-1].sealed = true
				turns = append(turns, gemTurn{role: "user", parts: append([]map[string]any{{"text": "Images returned by the tool call(s) above:"}}, images...), sealed: true})
			}

		case ir.RoleAssistant:
			var parts []map[string]any
			var calls []ir.Part
			// Track if first functionCall in turn already carries a thoughtSignature.
			firstCallSigned := false
			for _, p := range msg.Parts {
				switch p.Kind {
				case ir.KindThought:
					if p.Text != "" {
						gp := map[string]any{
							"thought": true,
							"text":    p.Text,
						}
						if p.Signature != "" {
							gp["thoughtSignature"] = p.Signature
						}
						parts = append(parts, gp)
					}
				case ir.KindText, ir.KindRefusal, "":
					if p.Text != "" {
						parts = append(parts, map[string]any{"text": p.Text})
					}
				case ir.KindToolCall:
					calls = append(calls, p)
					args := ir.ParseArgs(p.Args)
					mapToolObjectFields(args, objectFields[p.Name], encodeToolObject)
					fc := map[string]any{
						"name": p.Name,
						"args": args,
					}
					if p.CallID != "" {
						fc["id"] = p.CallID
					}
					gp := map[string]any{"functionCall": fc}
					sig := p.ThoughtSignature
					if sig == "" {
						sig = ir.DefaultSigStore.LookupCall(p.CallID)
					}
					if sig == "" && !firstCallSigned {
						sig = skipThoughtSignatureValidator
					}
					if sig != "" {
						gp["thoughtSignature"] = sig
						firstCallSigned = true
					}
					parts = append(parts, gp)
				}
			}
			appendTurn("model", parts, calls)
		}
	}

	// Ensure alternating roles starting with user and matching functionCall -> functionResponse pairs.
	out := make([]map[string]any, 0, len(turns))
	if len(turns) > 0 && turns[0].role != "user" {
		out = append(out, map[string]any{
			"role":  "user",
			"parts": []map[string]any{{"text": "Continue."}},
		})
	}
	for i := 0; i < len(turns); i++ {
		t := turns[i]
		out = append(out, map[string]any{
			"role":  t.role,
			"parts": t.parts,
		})
		if t.role == "model" && len(t.calls) > 0 {
			hasNextUser := i+1 < len(turns) && turns[i+1].role == "user"
			if !hasNextUser {
				var synthetic []map[string]any
				for _, c := range t.calls {
					fr := map[string]any{
						"name":     c.Name,
						"response": map[string]any{"error": ir.MissingToolResult},
					}
					if c.CallID != "" {
						fr["id"] = c.CallID
					}
					synthetic = append(synthetic, map[string]any{"functionResponse": fr})
				}
				out = append(out, map[string]any{
					"role":  "user",
					"parts": synthetic,
				})
			}
		}
	}
	return out
}

func partToGeminiUserPart(p ir.Part) (map[string]any, bool) {
	switch p.Kind {
	case ir.KindText, "":
		if p.Text == "" {
			return nil, false
		}
		return map[string]any{"text": p.Text}, true
	case ir.KindImage, ir.KindFile:
		data, mime := p.Data, p.Mime
		if len(data) == 0 && p.URL != "" {
			if m, d, ok := codec.DecodeDataURL(p.URL); ok {
				mime, data = m, d
			} else {
				if mime == "" {
					if p.Kind == ir.KindImage {
						mime = "image/jpeg"
					} else {
						mime = "application/octet-stream"
					}
				}
				return map[string]any{
					"fileData": map[string]any{
						"mimeType": mime,
						"fileUri":  p.URL,
					},
				}, true
			}
		}
		if len(data) > 0 {
			if mime == "" {
				mime = "image/png"
			}
			return map[string]any{
				"inlineData": map[string]any{
					"mimeType": mime,
					"data":     base64.StdEncoding.EncodeToString(data),
				},
			}, true
		}
	}
	return nil, false
}

func buildFunctionResponseObj(result string) map[string]any {
	trimmed := strings.TrimSpace(result)
	if trimmed == "" {
		return map[string]any{"result": ""}
	}
	if json.Valid([]byte(trimmed)) && trimmed[0] == '{' {
		return ir.ParseArgs(trimmed) // keeps large integers exact
	}
	return map[string]any{"result": result}
}
