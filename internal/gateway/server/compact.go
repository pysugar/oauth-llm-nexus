package server

import (
	"net/http"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// HandleCompactResponses handles POST /v1/responses/compact. The compacted history is sealed by the
// backend that made it, so the request only goes to the one the conversation is on, and only as is.
func (s *Server) HandleCompactResponses(w http.ResponseWriter, r *http.Request) {
	const proto = ir.ProtoOpenAIResp
	start := time.Now()
	c := codecs.MustFor(proto)
	r, ci := withCall(w, r, "compact", proto)
	body, err := readBodyLimited(r.Body, maxRequestBodyBytes)
	if err != nil {
		s.writeError(w, c, ir.NewError(400, "read_body_failed", err.Error()))
		return
	}
	body, hits, ge := s.maskBody(body)
	if ge != nil {
		s.refuse(w, r, c, "", "", nil, start, ge)
		return
	}
	w, finishRestore := s.restoringWriter(w, hits)
	defer finishRestore()
	req, ge := c.ParseRequest("", body)
	if ge != nil {
		s.refuse(w, r, c, "", "", body, start, ge)
		return
	}
	ci.Session = sessionID(r, req)
	req.Stream, req.SkipRespStore = false, true
	plan, ge := s.planExecution(w, r, provider.Chat, req.Model, req)
	if ge != nil {
		s.refuse(w, r, c, "", req.Model, body, start, ge)
		return
	}
	cand := plan.Candidates[0]
	if !cand.Provider.ResponsesStateful || !cand.Provider.IsNative(proto) {
		s.refuse(w, r, c, cand.Provider.ID, req.Model, body, start, ir.NewError(400, "compact_not_supported",
			"model "+req.Model+" is served by "+cand.Provider.ID+", which cannot compact a conversation; only OpenAI can. Summarize it with a normal request instead"))
		return
	}
	if req.PreviousResponseID != "" && !s.forwardsPreviousID(cand.Provider, req.PreviousResponseID) {
		s.refuse(w, r, c, cand.Provider.ID, req.Model, body, start, ir.NewError(400, "unsupported_previous_response_id",
			"previous_response_id was not issued by "+cand.Provider.ID+"; send the conversation as input"))
		return
	}
	payload, err := codec.RewriteModelJSON(body, cand.UpstreamModel)
	url, urlErr := cand.Provider.EndpointURL(proto, cand.UpstreamModel, false)
	if err != nil || urlErr != nil {
		s.refuse(w, r, c, cand.Provider.ID, req.Model, body, start, ir.NewError(400, "invalid_request", "the request cannot be sent to "+cand.Provider.ID))
		return
	}
	s.noteUpstream(r, cand.Provider, "passthrough", nil, payload)
	out, _, ge := s.attemptWithKeys(w, r, proto, c, proto, true, false, req, cand, url+"/compact", payload, true, "", "")
	if ge != nil {
		s.refuse(w, r, c, cand.Provider.ID, req.Model, body, start, ge)
		return
	}
	s.recordSuccess(r, out.ProviderID, req.Model, out.Status, time.Since(start), ir.Usage{
		InputTokens: out.InputTokens, OutputTokens: out.OutputTokens, CacheReadTokens: out.CachedTokens, ReasoningTokens: out.ReasoningTokens,
	})
	s.logMonitorSuccess(r, req.Model, out, body, start)
}
