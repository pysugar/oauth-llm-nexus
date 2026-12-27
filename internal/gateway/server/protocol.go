package server

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

// Both the admin preview and the first actual attempt use this decision.
// Selecting a protocol must never take a key, spend a probe or send a request.
type protocolChoice struct {
	target                            ir.Protocol
	passthrough, stateless            bool
	reason, searchAdapter, searchMode string
	mayTryChat, mayTryResponses       bool
}

func (s *Server) chooseProtocol(c routing.Candidate, client ir.Protocol, input *ir.Request, firstParty bool) (protocolChoice, *ir.GatewayError) {
	p := c.Provider
	target, direct, ok := p.TargetFor(client)
	if !ok {
		return protocolChoice{}, ir.NewError(502, "no_supported_protocol", "provider "+p.ID+" has no compatible upstream endpoint")
	}
	d := protocolChoice{target: target, passthrough: direct}
	if input.WebSearch != nil {
		a, ok := websearch.For(p.Quirks.WebSearchMode)
		if !ok {
			return d, ir.NewError(400, "web_search_not_supported", "provider "+p.ID+" does not support web search")
		}
		search := a.Plan(websearch.RouteContext{
			ClientProto: client, TargetProto: target, Passthrough: direct, Model: c.UpstreamModel,
			FirstParty: firstParty, FreeOnly: p.IsFreeOnly(), HasTools: len(input.Tools) > 0,
			HasEndpoint: func(proto ir.Protocol) bool { return p.EndpointFor(proto) != "" },
		}, input.WebSearch)
		if !search.Supported {
			return d, ir.NewError(400, "web_search_not_supported", "provider "+p.ID+" does not support web search for "+c.UpstreamModel)
		}
		d.target, d.passthrough, d.stateless = search.TargetProto, search.Passthrough, search.Stateless
		d.reason, d.searchAdapter, d.searchMode = "web_search", a.Name(), search.Mode
	}
	// Only a stateful backend that issued the previous id may receive it verbatim.
	if d.passthrough && d.target == ir.ProtoOpenAIResp && input.PreviousResponseID != "" && !s.forwardsPreviousID(p, input.PreviousResponseID) {
		d.passthrough, d.reason = false, "expand_history"
	}
	// Never move a hosted tool, a search adapter or a stateful continuation onto Chat.
	convertible := !firstParty && input.WebSearch == nil && len(input.NativeTools) == 0
	d.mayTryChat = convertible && d.passthrough &&
		(client == ir.ProtoAnthropic || client == ir.ProtoOpenAIResp && !p.ResponsesStateful) &&
		p.EndpointFor(ir.ProtoOpenAIChat) != ""
	if d.mayTryChat && s.hasProtocolHint(c, client) {
		d.target, d.passthrough, d.reason = ir.ProtoOpenAIChat, false, "chat_fallback"
		return d, nil
	}
	d.mayTryResponses = convertible && d.target == ir.ProtoOpenAIChat && client != ir.ProtoOpenAIResp &&
		len(input.Tools) > 0 && p.IsNative(ir.ProtoOpenAIResp)
	if d.mayTryResponses && s.chatRefusesTools(c, input) {
		d.target, d.passthrough, d.stateless, d.reason = ir.ProtoOpenAIResp, false, true, "tools_require_responses"
	}
	return d, nil
}

var chatAdvice = regexp.MustCompile(`(?i)(?:^|[.,;:!?。！？，；：])\s*(?:(?:please\s+)?use\s+|(?:请)?改用\s*)/v1/chat/completions(?:$|[\s.,;!。！；，])`)

// A relay can mention the rejected API as well as the suggested one. Match
// an instruction, never "cannot use", a bare path or a URL in the error.
func suggestsChat(ge *ir.GatewayError) bool {
	return router.EndpointUnsupported(ge) && chatAdvice.MatchString(ge.Message)
}

type protocolHint struct {
	provider, model string
	refused         ir.Protocol
}

func (s *Server) hasProtocolHint(c routing.Candidate, refused ir.Protocol) bool {
	until, ok := s.protocolHints.Load(protocolHint{c.Provider.ID, c.UpstreamModel, refused})
	return ok && time.Now().Before(until.(time.Time))
}

func (s *Server) rememberProtocol(c routing.Candidate, refused ir.Protocol) {
	s.protocolHints.Store(protocolHint{c.Provider.ID, c.UpstreamModel, refused}, time.Now().Add(24*time.Hour))
}

func (s *Server) clearProtocolHints(provider string) {
	s.protocolHints.Range(func(key, value any) bool {
		if provider == "" || key.(protocolHint).provider == provider {
			s.protocolHints.CompareAndDelete(key, value)
		}
		return true
	})
}

// toolsRequireResponses recognizes OpenAI's refusal of tools with reasoning on Chat.
func toolsRequireResponses(ge *ir.GatewayError) bool {
	message := strings.ToLower(ge.Message)
	return ge.HTTPStatus == http.StatusBadRequest && strings.Contains(message, "function tools") &&
		strings.Contains(message, "reasoning_effort") && strings.Contains(message, "/v1/responses")
}

// With reasoning off the same Chat API takes tools.
func (s *Server) chatRefusesTools(cand routing.Candidate, req *ir.Request) bool {
	if !s.hasProtocolHint(cand, ir.ProtoOpenAIChat) {
		return false
	}
	effort := ir.EffectiveEffort(req.Reasoning)
	if effort == "" {
		if family := openAIReasoningFamily(cand.Provider, cand.UpstreamModel); family != "" {
			effort = s.defaultEffort(cand, family)
		}
	}
	return effort != "none"
}
