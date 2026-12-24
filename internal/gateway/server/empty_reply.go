package server

import (
	"encoding/json"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

const reasoningOnly = "reasoning_only"

func errReasoningOnly() *ir.GatewayError {
	return ir.NewError(502, reasoningOnly, "the model only reasoned: the reply has no text and no tool call")
}

// noAnswer reports a reply without text or a tool call, which another try may improve on.
func noAnswer(ge *ir.GatewayError) bool {
	return ge != nil && (ge.Code == reasoningOnly || ge.Code == "empty_reply")
}

// heldReply is a complete reply without an answer. The client gets it when nothing better comes.
type heldReply struct {
	outcome attemptOutcome
	call    callInfo
}

func holdReply(ci *callInfo, out attemptOutcome) *heldReply {
	held := &heldReply{outcome: out}
	if ci != nil {
		held.call = *ci
	}
	return held
}

// deliver sends the reply and puts back what the call's records said about its attempt.
func (h *heldReply) deliver(ci *callInfo) attemptOutcome {
	if ci != nil {
		ci.UpstreamModel, ci.KeyFP, ci.Route = h.call.UpstreamModel, h.call.KeyFP, h.call.Route
		ci.TTFT, ci.CacheWrite = h.call.TTFT, h.call.CacheWrite
		ci.conversion, ci.upstreamBody, ci.unredacted = h.call.conversion, h.call.upstreamBody, h.call.unredacted
	}
	h.outcome.send()
	return h.outcome
}

// moreRoom is the reply limit for one more try after a reply spent all of its own, sent or used
// tokens long, on reasoning. A client that set the reasoning itself gets what it asked for.
func (s *Server) moreRoom(cand routing.Candidate, req *ir.Request, sent, used int) (int, bool) {
	base := max(sent, used)
	if base <= 0 || setsReasoning(req) {
		return 0, false
	}
	return s.roomAbove(cand.Provider, cand.UpstreamModel, base)
}

// roomAbove adds a high effort's thinking budget to a reply limit, within the model's own when known.
func (s *Server) roomAbove(p *provider.Provider, model string, base int) (int, bool) {
	limit := base + ir.EffortToBudget("high")
	if meta, ok := s.lookupMeta(p.ID, model); ok && meta.MaxOutput > 0 {
		limit = min(limit, meta.MaxOutput)
	}
	return limit, limit > base
}

func setsReasoning(req *ir.Request) bool {
	return req.Reasoning.Raw || req.Reasoning.Effort != "" || req.Reasoning.Budget != 0
}

// readAnswer reports whether a complete JSON reply holds more than reasoning, and whether its token
// limit cut it off. What it does not recognize counts as an answer, as does a refusal.
func readAnswer(proto ir.Protocol, body []byte) (answered, cut bool) {
	type fields map[string]json.RawMessage
	var obj struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message fields `json:"message"`
		} `json:"choices"`
		Status     string `json:"status"`
		Incomplete struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Output     []fields `json:"output"`
		Content    []fields `json:"content"`
		StopReason string   `json:"stop_reason"`
		Candidates []struct {
			Finish  string `json:"finishReason"`
			Content struct {
				Parts []fields `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if json.Unmarshal(body, &obj) != nil {
		return true, false
	}
	filled := func(raw json.RawMessage) bool {
		switch string(raw) {
		case "", "null", `""`, "[]", "{}":
			return false
		}
		return true
	}
	text := func(raw json.RawMessage) (s string) {
		_ = json.Unmarshal(raw, &s)
		return s
	}
	// hasBlock looks for a content block that is neither reasoning nor empty text.
	hasBlock := func(blocks []fields) bool {
		for _, b := range blocks {
			switch text(b["type"]) {
			case "thinking", "redacted_thinking", "reasoning":
			case "text", "output_text":
				if filled(b["text"]) {
					return true
				}
			default:
				return true
			}
		}
		return false
	}
	switch proto {
	case ir.ProtoOpenAIChat:
		if len(obj.Choices) == 0 {
			return true, false
		}
		for _, c := range obj.Choices {
			if c.Finish != "stop" && c.Finish != "length" {
				return true, false
			}
			cut = cut || c.Finish == "length"
			for name, raw := range c.Message {
				switch name {
				case "role", "reasoning", "reasoning_content", "reasoning_details", "annotations":
				case "content":
					var blocks []fields
					if json.Unmarshal(raw, &blocks) == nil && hasBlock(blocks) || blocks == nil && filled(raw) {
						return true, false
					}
				default:
					if filled(raw) {
						return true, false
					}
				}
			}
		}
		return false, cut
	case ir.ProtoOpenAIResp:
		cut = obj.Status == "incomplete" && obj.Incomplete.Reason == "max_output_tokens"
		if obj.Status != "completed" && !cut {
			return true, false
		}
		for _, item := range obj.Output {
			switch text(item["type"]) {
			case "reasoning":
			case "message":
				var blocks []fields
				if json.Unmarshal(item["content"], &blocks) != nil || hasBlock(blocks) {
					return true, false
				}
			default:
				return true, false
			}
		}
		return false, cut
	case ir.ProtoAnthropic:
		if obj.StopReason != "end_turn" && obj.StopReason != "max_tokens" || hasBlock(obj.Content) {
			return true, false
		}
		return false, obj.StopReason == "max_tokens"
	case ir.ProtoGemini:
		if len(obj.Candidates) == 0 {
			return true, false
		}
		for _, c := range obj.Candidates {
			if c.Finish != "STOP" && c.Finish != "MAX_TOKENS" {
				return true, false
			}
			cut = cut || c.Finish == "MAX_TOKENS"
			for _, part := range c.Content.Parts {
				if string(part["thought"]) == "true" {
					continue
				}
				for name, raw := range part {
					if name != "thoughtSignature" && name != "thought" && filled(raw) {
						return true, false
					}
				}
			}
		}
		return false, cut
	}
	return true, false
}
