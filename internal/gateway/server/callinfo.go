package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/usage"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
)

// callInfo collects what attempts learn about a call (served model, key, route, timing) so the
// single recording point can write a complete usage record.
type callInfo struct {
	ID                     string
	nativeEmbedding        bool
	Kind                   string
	Proto                  ir.Protocol
	UpstreamModel          string
	KeyFP                  string
	Route                  string
	StreamErr              string
	Session                string
	TTFT                   time.Duration // from the request's arrival to its first content
	CacheWrite             int
	startedAt              time.Time
	dispatched             bool
	routeDuration          *time.Duration
	routePath, routeResult string
	catalogWait            time.Duration
	catalogWaitReason      string

	routing      *models.RouteTrace
	conversion   []ir.Conversion // of the last attempt, like upstreamBody
	upstreamBody []byte
	unredacted   bool                // the last attempt's backend got the request as written
	record       *models.UsageRecord // what the ledger was given
}

type callInfoKey struct{}

// withCall gives the call its ID, which the ledger, the request log and the client all get.
func withCall(w http.ResponseWriter, r *http.Request, kind string, proto ir.Protocol) (*http.Request, *callInfo) {
	r = monitor.TraceRequest(r)
	ci := &callInfo{ID: ir.NewID("req_"), Kind: kind, Proto: proto, startedAt: time.Now()}
	w.Header().Set("X-Nexus-Request-Id", ci.ID)
	return r.WithContext(context.WithValue(r.Context(), callInfoKey{}, ci)), ci
}

func callFrom(r *http.Request) *callInfo {
	if r == nil {
		return nil
	}
	ci, _ := r.Context().Value(callInfoKey{}).(*callInfo)
	return ci
}

// noteAttempt records the serving attempt's details on the request's callInfo.
func noteAttempt(r *http.Request, upstreamModel, apiKey, route string, out *attemptOutcome) {
	ci := callFrom(r)
	if ci == nil {
		return
	}
	ci.UpstreamModel = upstreamModel
	ci.Route = route
	if apiKey != "" {
		ci.KeyFP = keyFingerprint(apiKey)[:12]
	}
	if out != nil {
		if !out.FirstContent.IsZero() {
			ci.TTFT = out.FirstContent.Sub(ci.startedAt)
		}
		if ge := out.StreamErr; ge != nil {
			if ci.StreamErr = ge.Message; ci.StreamErr == "" {
				ci.StreamErr = ge.Code
			}
		}
		ci.CacheWrite = out.CacheWriteTokens
	}
}

// noteUpstream keeps what the next attempt sends for the request's log entry.
func (s *Server) noteUpstream(r *http.Request, p *provider.Provider, route string, conversion []ir.Conversion, payload []byte) {
	ci := callFrom(r)
	if ci == nil {
		return
	}
	ci.Route, ci.conversion, ci.upstreamBody, ci.unredacted = route, conversion, nil, p.IsUnredacted()
	if firstPartyChat(r) || s.Monitor == nil || !s.Monitor.IsEnabled() {
		return
	}
	if ci.unredacted {
		payload = s.maskForLog(payload)
	}
	ci.upstreamBody = payload
}

// maskForLog masks what was exchanged with a backend that is sent requests as written.
func (s *Server) maskForLog(body []byte) []byte {
	masked, _, ge := s.maskBody(body)
	if ge != nil {
		return []byte("[not saved: it could not be masked]")
	}
	return masked
}

// noteSkipped records a candidate the request passed over without calling it.
func noteSkipped(r *http.Request, cand routing.Candidate, ge *ir.GatewayError) {
	monitor.NoteSkipped(r, models.UpstreamTiming{Provider: cand.Provider.ID, Model: cand.UpstreamModel, Code: ge.Code, Error: ge.Message})
}

// noteAttemptError adds ge to the latest attempt, after taking out the key an upstream may echo.
func noteAttemptError(r *http.Request, ge *ir.GatewayError, apiKey string) {
	hideKey(ge, apiKey)
	monitor.NoteAttemptError(r, ge.Code, ge.Message)
}

func hideKey(ge *ir.GatewayError, apiKey string) {
	if ge != nil && len(apiKey) >= 8 {
		ge.Message = strings.ReplaceAll(ge.Message, apiKey, maskKeyLabel(apiKey))
	}
}

// routeTrace is the log's copy of plan.
func routeTrace(plan *routing.Plan) *models.RouteTrace {
	out := &models.RouteTrace{Strategy: plan.Strategy}
	if plan.Forced {
		out.Strategy = "forced"
	}
	demoted := map[[2]string]string{}
	for _, d := range plan.Trace {
		switch d.Outcome {
		case "skipped":
			out.Skipped = append(out.Skipped, models.RouteTarget{Provider: d.Target.Provider, Model: d.Target.Upstream, Reason: d.Reason})
		case "demoted":
			demoted[[2]string{d.Target.Provider, d.Target.Upstream}] = d.Reason
		}
	}
	for _, c := range plan.Candidates {
		out.Candidates = append(out.Candidates, models.RouteTarget{
			Provider: c.Provider.ID, Model: c.UpstreamModel, Reason: demoted[[2]string{c.Provider.ID, c.UpstreamModel}]})
	}
	return out
}

// sessionHeaders are conversation ids agents send (Claude Code, Codex, OpenCode, ...).
var sessionHeaders = []string{"X-Nexus-Session", "x-session-affinity", "x-session-id", "session_id", "x-claude-code-session-id", "x-conversation-id", "x-opencode-session"}

// sessionID identifies a conversation: an agent's session header, else a hash of the caller,
// model and first user message (stable across the conversation's turns).
func sessionID(r *http.Request, req *ir.Request) string {
	for _, h := range sessionHeaders {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			return v
		}
	}
	if req == nil {
		return ""
	}
	first := ""
	for _, m := range req.Messages {
		if m.Role == ir.RoleUser {
			if first = ir.TextOf(m.Parts); first != "" {
				break
			}
		}
	}
	if first == "" {
		return ""
	}
	caller := ""
	if c := clientkey.FromContext(r.Context()); c != nil {
		caller = c.Name
	}
	sum := sha256.Sum256([]byte(caller + "\x00" + req.Model + "\x00" + first))
	return "h-" + hex.EncodeToString(sum[:12])
}

// EnableUsageLedger persists every call to usage_records, pruning after retention (0 = keep).
func (s *Server) EnableUsageLedger(retention time.Duration) {
	if s.DB == nil {
		return
	}
	s.Ledger = usage.NewLedger(s.DB, retention)
}

// recordUsage writes the call to the ledger, when there is one, and leaves the row on the call.
func (s *Server) recordUsage(r *http.Request, providerID, clientModel string, status int, latency time.Duration, u ir.Usage, errMsg string) {
	rec := models.UsageRecord{
		Provider:     providerID,
		ClientModel:  clientModel,
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
		CacheRead:    u.CacheReadTokens,
		CacheWrite:   u.CacheWriteTokens,
		Reasoning:    u.ReasoningTokens,
		LatencyMS:    latency.Milliseconds(),
		Status:       status,
		Error:        truncate(errMsg, 300),
	}
	if c := clientkey.FromContext(r.Context()); c != nil {
		rec.CallerID, rec.CallerName = c.ID, c.Name
	}
	for _, attempt := range monitor.UpstreamTimings(r, status) {
		if !attempt.Skipped {
			rec.Attempts++
		}
	}
	if ci := callFrom(r); ci != nil {
		rec.RequestID = ci.ID
		rec.Converted = changesIn(ci.conversion)
		rec.Kind, rec.Proto = ci.Kind, string(ci.Proto)
		rec.UpstreamModel, rec.KeyFP, rec.Route, rec.SessionID = ci.UpstreamModel, ci.KeyFP, ci.Route, ci.Session
		rec.TTFTMS = ci.TTFT.Milliseconds()
		if (ci.Kind == "embeddings" || ci.nativeEmbedding) && status >= 200 && status < 300 {
			if cost, ok := s.priceUsage(providerID, rec.UpstreamModel, ir.Usage{InputTokens: u.InputTokens}); ok {
				rec.CostUSD = &cost
			}
		}
		if rec.CacheWrite == 0 {
			rec.CacheWrite = ci.CacheWrite
		}
		if ci.StreamErr != "" && rec.Error == "" {
			rec.Error = ci.StreamErr
		}
	}
	rec.Test = r.Header.Get("X-Nexus-Test") != "" || r.Context().Value(probeTargetKey{}) != nil
	if ci := callFrom(r); ci != nil {
		ci.record = &rec
	}
	s.Ledger.Record(rec)
}

// changesIn counts what translation took away or rewrote, leaving out what the gateway added.
func changesIn(conversion []ir.Conversion) (n int) {
	for _, c := range conversion {
		if c.Action != ir.ConversionAdded {
			n++
		}
	}
	return n
}

// priceUsage prices u with the model metadata registry.
func (s *Server) priceUsage(providerID, model string, u ir.Usage) (float64, bool) {
	meta, ok := s.lookupMeta(providerID, model)
	if !ok || !meta.HasPrice {
		return 0, false
	}
	return meta.Cost(u), true
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// assembleSSE reads a logged event stream back into one reply; nil when raw is not one.
func assembleSSE(proto ir.Protocol, raw string) json.RawMessage {
	c, ok := codecs.For(proto)
	if start := strings.TrimSpace(raw[:min(len(raw), 64)]); !ok || !strings.HasPrefix(start, "data:") && !strings.HasPrefix(start, "event:") {
		return nil
	}
	body, ge := c.EncodeResult(collectSSE(c, []byte(raw), codec.Quirks{}))
	if ge != nil {
		return nil
	}
	return body
}
