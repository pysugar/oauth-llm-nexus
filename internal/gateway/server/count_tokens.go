package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

const countTokensTimeout = 10 * time.Second

// HandleCountTokens handles POST /v1/messages/count_tokens. Claude and Gemini count for themselves;
// for any other backend, or when they cannot be asked, the answer is an estimate and the
// X-Nexus-Token-Count header says so. Counting is free and stays out of the usage ledger.
func (s *Server) HandleCountTokens(w http.ResponseWriter, r *http.Request) {
	c := codecs.MustFor(ir.ProtoAnthropic)
	r, _ = withCall(w, r, "count_tokens", ir.ProtoAnthropic)
	body, err := readBodyLimited(r.Body, maxRequestBodyBytes)
	if err != nil {
		s.writeError(w, c, ir.NewError(400, "read_body_failed", err.Error()))
		return
	}
	masked, _, ge := s.maskBody(body)
	if ge != nil {
		s.writeError(w, c, ge)
		return
	}
	req, ge := c.ParseRequest("", masked)
	if ge != nil {
		s.writeError(w, c, ge)
		return
	}
	caller := clientkey.FromContext(r.Context())
	if ge := s.checkCallerModel(caller, req.Model); ge != nil {
		s.writeError(w, c, ge)
		return
	}
	// A dry run finds the backend the message itself would go to without using up a turn or a probe.
	plan, ge := s.planner().Plan(r.Context(), routing.Request{
		Name: req.Model, Kind: provider.Chat, ProviderOverride: r.Header.Get("X-Nexus-Provider"), Input: req,
		Protocol: ir.ProtoAnthropic, Session: sessionID(r, req), Wait: s.catalogWait, DryRun: true,
		AllowsModel: caller.AllowsModel, AllowsProvider: caller.AllowsProvider,
	})
	if ge != nil {
		s.writeError(w, c, ge)
		return
	}
	cand := plan.Candidates[0]
	source := "upstream"
	tokens, ok := s.countUpstream(r.Context(), cand, req, masked)
	if !ok {
		source, tokens = "estimated", max(1, routing.EstimateTokens(req))
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Nexus-Provider", cand.Provider.ID)
	w.Header().Set("X-Nexus-Upstream-Model", cand.UpstreamModel)
	w.Header().Set("X-Nexus-Token-Count", source)
	_ = json.NewEncoder(w).Encode(map[string]int{"input_tokens": tokens})
}

// countUpstream asks the backend's own token counter. ok is false when it has none or did not answer.
func (s *Server) countUpstream(ctx context.Context, cand routing.Candidate, req *ir.Request, body []byte) (int, bool) {
	p := cand.Provider
	var url, field string
	var proto ir.Protocol
	switch {
	case p.Preset == "anthropic" || p.ID == "anthropic":
		proto, field = ir.ProtoAnthropic, "input_tokens"
		messages, err := p.EndpointURL(proto, cand.UpstreamModel, false)
		if err != nil {
			return 0, false
		}
		url = messages + "/count_tokens"
		if body, err = codec.RewriteModelJSON(body, cand.UpstreamModel); err != nil {
			return 0, false
		}
	case p.Preset == "gemini" || p.ID == "gemini":
		proto, field = ir.ProtoGemini, "totalTokens"
		generate, err := p.EndpointURL(proto, cand.UpstreamModel, false)
		if err != nil {
			return 0, false
		}
		url = strings.TrimSuffix(generate, ":generateContent") + ":countTokens"
		quirks := p.Quirks
		quirks.GeminiToolJSONSchema = p.SupportsGeminiToolJSONSchema()
		built, ge := codecs.MustFor(proto).BuildRequest(req.ForAttempt(), cand.UpstreamModel, false, quirks)
		var fields map[string]json.RawMessage
		if ge != nil || json.Unmarshal(built, &fields) != nil {
			return 0, false
		}
		fields["model"], _ = json.Marshal("models/" + cand.UpstreamModel)
		body, _ = json.Marshal(map[string]any{"generateContentRequest": fields})
	default:
		return 0, false
	}
	key := ""
	if p.Keys != nil {
		key = p.Keys.Acquire()
	}
	ctx, cancel := context.WithTimeout(ctx, countTokensTimeout)
	defer cancel()
	up, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, false
	}
	p.ApplyHeaders(up, proto, key)
	resp, err := s.Registry.HTTPClient().Do(up)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	var counts map[string]json.RawMessage
	n := 0
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&counts) != nil ||
		json.Unmarshal(counts[field], &n) != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
