package server

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/websearch"
)

// executePlan tries the plan's candidates in turn. A reply that holds only reasoning is kept back
// while another candidate may do better, and sent when none does.
func (s *Server) executePlan(
	w http.ResponseWriter,
	r *http.Request,
	clientProto ir.Protocol,
	clientCodec codec.Codec,
	maskedReq *ir.Request,
	maskedBody []byte,
	plain *plainRequest,
	plan *routing.Plan,
	_ time.Time,
) (attemptOutcome, *ir.GatewayError) {
	var held *heldReply
	out, ge := s.tryCandidates(w, r, clientProto, clientCodec, maskedReq, maskedBody, plain, plan, &held)
	if ge != nil && ge.HTTPStatus != 499 && held != nil {
		return held.deliver(callFrom(r)), nil
	}
	return out, ge
}

func (s *Server) tryCandidates(
	w http.ResponseWriter,
	r *http.Request,
	clientProto ir.Protocol,
	clientCodec codec.Codec,
	maskedReq *ir.Request,
	maskedBody []byte,
	plain *plainRequest,
	plan *routing.Plan,
	held **heldReply,
) (attemptOutcome, *ir.GatewayError) {
	var lastErr *ir.GatewayError
	var lastProvider string
	// skip passes over a candidate without calling it.
	skip := func(cand routing.Candidate, ge *ir.GatewayError) {
		lastErr, lastProvider = ge, cand.Provider.ID
		if ci := callFrom(r); ci != nil {
			ci.UpstreamModel, ci.KeyFP, ci.Route = "", "", ""
		}
		noteSkipped(r, cand, ge)
	}

candidates:
	for _, cand := range plan.Candidates {
		if ge := s.checkWorkersModel(r, cand, provider.Chat); ge != nil {
			skip(cand, ge)
			continue
		}

		// A provider that skips masking (a local model) gets the client's request as written.
		irReq, rawBody := maskedReq, maskedBody
		if plain != nil && cand.Provider.IsUnredacted() {
			req, ge := plain.get()
			if ge != nil {
				skip(cand, ge)
				continue
			}
			irReq, rawBody = req, plain.body
		}

		targetProto, passthrough, ok := cand.Provider.TargetFor(clientProto)
		if !ok {
			skip(cand, ir.NewError(502, "no_supported_protocol",
				"provider "+cand.Provider.ID+" has no compatible upstream endpoint"))
			continue
		}

		var searchDropped []ir.Conversion
		if irReq.WebSearch != nil && plan.SearchDropped {
			irReq = irReq.ForAttempt()
			irReq.WebSearch = nil
			note := ir.Conversion{Field: "tools.web_search", Action: ir.ConversionDropped, Reason: "no backend of this model can search the web"}
			irReq.Dropped(note.Field, note.Reason)
			rawBody, searchDropped = codec.DropSearchTools(rawBody), []ir.Conversion{note}
		}

		var searchAdapter, searchMode string
		if irReq.WebSearch != nil {
			a, ok := websearch.For(cand.Provider.Quirks.WebSearchMode)
			if !ok {
				skip(cand, ir.NewError(400, "web_search_not_supported",
					"provider "+cand.Provider.ID+" does not support web search"))
				continue
			}
			dec := a.Plan(websearch.RouteContext{
				ClientProto: clientProto,
				TargetProto: targetProto,
				Passthrough: passthrough,
				Model:       cand.UpstreamModel,
				FirstParty:  firstPartyChat(r),
				FreeOnly:    cand.Provider.IsFreeOnly(),
				HasTools:    len(irReq.Tools) > 0,
				HasEndpoint: func(p ir.Protocol) bool { return cand.Provider.EndpointFor(p) != "" },
			}, irReq.WebSearch)
			if !dec.Supported {
				skip(cand, ir.NewError(400, "web_search_not_supported",
					"provider "+cand.Provider.ID+" does not support web search for "+cand.UpstreamModel))
				continue
			}
			targetProto = dec.TargetProto
			passthrough = dec.Passthrough
			if dec.Stateless && irReq.Store == nil {
				stateless := *irReq
				stateless.Store = new(bool)
				irReq = &stateless
			}
			searchAdapter = a.Name()
			searchMode = dec.Mode
		}

		// Responses continuations: a raw previous_response_id only goes to a stateful provider that
		// issued it; any other backend gets the conversation expanded from the ResponseStore.
		if passthrough && targetProto == ir.ProtoOpenAIResp && irReq.PreviousResponseID != "" &&
			!s.forwardsPreviousID(cand.Provider, irReq.PreviousResponseID) {
			passthrough = false
		}
		// A model whose native Responses API refused a request shape before goes through Chat.
		if irReq.WebSearch == nil && passthrough && targetProto == ir.ProtoOpenAIResp && clientProto == ir.ProtoOpenAIResp &&
			!cand.Provider.ResponsesStateful && s.responsesShapeRefused(cand) && cand.Provider.EndpointFor(ir.ProtoOpenAIChat) != "" {
			targetProto, passthrough = ir.ProtoOpenAIChat, false
		}

		// A Chat endpoint can serve the model but require Responses for tools with reasoning. Stay on
		// this candidate and preserve the effort. Never reverse a Responses-to-Chat retry.
		toolsMayMove := targetProto == ir.ProtoOpenAIChat && clientProto != ir.ProtoOpenAIResp && len(irReq.Tools) > 0 &&
			!firstPartyChat(r) && cand.Provider.IsNative(ir.ProtoOpenAIResp)
		moveToResponses := func() {
			if irReq.Store == nil {
				// The client did not ask for a stored Responses turn.
				stateless := *irReq
				stateless.Store = new(bool)
				irReq = &stateless
			}
			targetProto, passthrough = ir.ProtoOpenAIResp, false
		}
		if toolsMayMove && s.chatRefusesTools(cand, irReq) {
			moveToResponses()
		}

		// raised is the reply limit of a second try, after unanswered: a reply all spent on reasoning.
		raised := 0
		var unanswered *ir.GatewayError
		for {
			effectiveReq := irReq
			if !passthrough && irReq.PreviousResponseID != "" {
				prevMsgs, found := s.RespStore.Lookup(irReq.PreviousResponseID)
				if !found {
					skip(cand, ir.NewError(400, "unsupported_previous_response_id",
						"previous_response_id requires direct passthrough to an OpenAI Responses backend or a cached gateway session"))
					if plan.Forced {
						return attemptOutcome{ProviderID: cand.Provider.ID}, lastErr
					}
					continue candidates
				}
				combined := make([]ir.Message, 0, len(prevMsgs)+len(irReq.Messages))
				combined = append(combined, prevMsgs...)
				combined = append(combined, irReq.Messages...)
				effectiveReq = irReq.CloneWithMessages(combined)
			}

			if !passthrough {
				if len(effectiveReq.NativeTools) > 0 && targetProto != clientProto {
					if ge := errToolNotConvertible(effectiveReq, cand, targetProto); lastErr == nil {
						skip(cand, ge)
					} else { // an earlier backend's own failure says more
						noteSkipped(r, cand, ge)
					}
					if plan.Forced {
						return attemptOutcome{ProviderID: cand.Provider.ID}, lastErr
					}
					continue candidates
				}
				effectiveReq = effectiveReq.ForAttempt()
				codec.NoteUnparsed(effectiveReq, rawBody)
				codec.NoteUnsupported(effectiveReq, targetProto, cand.UpstreamModel, cand.Provider.Quirks)
			}

			// Translated mode always calls upstream in streaming mode to avoid duplicate non-stream decoders.
			// Passthrough providers with Quirks.StreamFirst also stream upstream when the client asks for
			// stream=false, preventing header timeouts while still honoring passthrough semantics.
			streamCollect := false
			upstreamStream := effectiveReq.Stream
			if !passthrough {
				upstreamStream = true
			} else if !effectiveReq.Stream && cand.Provider.Quirks.StreamFirst && targetProto != ir.ProtoOpenAIResp {
				upstreamStream = true
				streamCollect = true
			}

			// A small reply limit to a model that thinks by default gets room to think above it.
			room, addRoom := s.thinkingRoom(cand, effectiveReq)
			roomReason := "raised above the client's small limit, which thinking alone would use up"
			if raised > 0 {
				room, addRoom, roomReason = raised, true, "the first reply spent its whole limit on reasoning, so the request was sent again with more room"
			}
			limit := effectiveReq.MaxTokens
			if addRoom {
				limit = room
			}
			if addRoom && !passthrough {
				roomy := *effectiveReq
				roomy.MaxTokens = room
				effectiveReq = &roomy
			}
			payload, buildErr := buildUpstreamPayload(clientProto, targetProto, passthrough, streamCollect, effectiveReq, rawBody, cand)
			if buildErr == nil && addRoom && passthrough {
				if patched, err := codec.SetReplyLimitJSON(targetProto, payload, room); err == nil {
					payload = patched
				}
			}
			effort := ""
			if buildErr == nil {
				payload, effort, buildErr = s.applyRequestTransforms(targetProto, payload, cand)
			}
			if buildErr != nil {
				skip(cand, buildErr)
				if buildErr.HTTPStatus < 500 && buildErr.HTTPStatus != 404 && buildErr.HTTPStatus != 429 {
					return attemptOutcome{ProviderID: cand.Provider.ID}, buildErr
				}
				continue candidates
			}

			endpointURL, urlErr := cand.Provider.EndpointURL(targetProto, cand.UpstreamModel, upstreamStream)
			if urlErr != nil {
				skip(cand, ir.NewError(502, "invalid_endpoint", urlErr.Error()))
				continue candidates
			}

			route, conversion := "passthrough", searchDropped
			if !passthrough {
				route, conversion = "translated:"+string(targetProto), effectiveReq.Conversion
			}
			var added []ir.Conversion
			if effort != "" {
				added = append(added, ir.Conversion{Field: "reasoning.effort", Action: ir.ConversionAdded, Value: effort, Reason: "the client named no reasoning effort, so the default set for this model applies"})
			}
			if addRoom {
				added = append(added, ir.Conversion{Field: "max_tokens", Action: ir.ConversionAdded, Value: strconv.Itoa(room), Reason: roomReason})
			}
			s.noteUpstream(r, cand.Provider, route, slices.Concat(conversion, added), payload)

			outcome, committed, attemptErr := s.attemptWithKeys(
				w, r, clientProto, clientCodec, targetProto, passthrough, streamCollect, effectiveReq, cand, endpointURL, payload, plan.Forced, searchAdapter, searchMode,
			)
			if attemptErr == nil {
				return outcome, nil
			}
			lastErr, lastProvider = attemptErr, cand.Provider.ID
			if committed || attemptErr.HTTPStatus == 499 {
				// Bytes have already been flushed to the client, or client closed the connection.
				return outcome, lastErrOrNil(committed, lastErr)
			}
			if toolsMayMove && targetProto == ir.ProtoOpenAIChat && toolsRequireResponses(attemptErr) {
				s.toolsRefused.Store(cand.Provider.ID+"|"+cand.UpstreamModel, true)
				moveToResponses()
				continue
			}
			if irReq.WebSearch == nil && passthrough && clientProto == ir.ProtoOpenAIResp && targetProto == ir.ProtoOpenAIResp &&
				!cand.Provider.ResponsesStateful && isShapeRefusal(attemptErr) && cand.Provider.EndpointFor(ir.ProtoOpenAIChat) != "" {
				// The backend's Responses API does not take this request's shape (an item type or
				// field it lacks): ask the same backend through Chat, and remember it for the model.
				s.markResponsesShapeRefused(cand)
				targetProto, passthrough = ir.ProtoOpenAIChat, false
				continue
			}
			if outcome.send != nil && *held == nil {
				*held = holdReply(callFrom(r), outcome)
			}
			if raised > 0 {
				lastErr = unanswered // the larger limit did not help, whatever came of it
			} else if noAnswer(attemptErr) && outcome.CutOff {
				if more, ok := s.moreRoom(cand, irReq, limit, outcome.OutputTokens); ok {
					raised, unanswered = more, attemptErr
					continue
				}
			}
			action, _ := router.ClassifyGatewayError(lastErr)
			if !action.Failover || plan.Forced {
				return outcome, lastErr
			}
			continue candidates
		}
	}

	if lastErr == nil {
		lastErr = ir.NewError(502, "all_attempts_failed", "all backend candidates failed")
	}
	return attemptOutcome{ProviderID: lastProvider}, lastErr
}

// errToolNotConvertible refuses a request whose tool only the client's own protocol can carry: the
// model would answer without a tool the client counts on, and nothing would say so.
func errToolNotConvertible(req *ir.Request, cand routing.Candidate, target ir.Protocol) *ir.GatewayError {
	names := make([]string, 0, len(req.NativeTools))
	for _, t := range req.NativeTools {
		if !slices.Contains(names, t.Name) {
			names = append(names, t.Name)
		}
	}
	return ir.NewError(400, "tool_not_convertible", fmt.Sprintf(
		"%s serves %s through %s, which has no form for the %s tool(s) %s; remove them or use a backend that serves %s itself",
		cand.Provider.ID, cand.UpstreamModel, target, req.Source, strings.Join(names, ", "), req.Source))
}

// plainRequest is the client's request before masking, parsed on first use: for providers that
// skip privacy masking.
type plainRequest struct {
	body  []byte
	parse func([]byte) (*ir.Request, *ir.GatewayError)
	once  sync.Once
	req   *ir.Request
	ge    *ir.GatewayError
}

func (p *plainRequest) get() (*ir.Request, *ir.GatewayError) {
	p.once.Do(func() {
		p.req, p.ge = p.parse(p.body)
		if p.req != nil {
			p.req.SkipRespStore = true
		}
	})
	return p.req, p.ge
}

func lastErrOrNil(committed bool, err *ir.GatewayError) *ir.GatewayError {
	if committed {
		return nil
	}
	return err
}

func (s *Server) attemptWithKeys(
	w http.ResponseWriter,
	r *http.Request,
	clientProto ir.Protocol,
	clientCodec codec.Codec,
	targetProto ir.Protocol,
	passthrough bool,
	streamCollect bool,
	irReq *ir.Request,
	cand routing.Candidate,
	endpointURL string,
	payload []byte,
	forced bool,
	searchAdapter string,
	searchMode string,
) (attemptOutcome, bool, *ir.GatewayError) {
	client := s.Registry.HTTPClient()
	if firstPartyChat(r) {
		var ge *ir.GatewayError
		client, payload, ge = firstPartyChatAttempt(client, cand.Provider.ID, endpointURL, payload)
		if ge != nil {
			noteSkipped(r, cand, ge)
			return attemptOutcome{ProviderID: cand.Provider.ID}, false, ge
		}
	}
	maxKeys := 1
	if cand.Provider.Keys != nil && cand.Provider.Keys.Count() > 1 {
		maxKeys = cand.Provider.Keys.Count()
	}

	triedKeys := make(map[string]bool, maxKeys)
	apiKey := ""
	if cand.Provider.Keys != nil {
		apiKey = cand.Provider.Keys.Acquire()
	}

	var reasoning *responsesReasoningInput
	if passthrough && clientProto == ir.ProtoOpenAIResp && targetProto == ir.ProtoOpenAIResp {
		reasoning = parseResponsesReasoningInput(payload)
	}
	var scope rejectedReasoningScope
	var omitted map[int]bool
	var rejectedSeal string
	requestPayload := payload
	recoverReasoning := func(ge *ir.GatewayError) bool {
		if reasoning == nil || rejectedSeal != "" || r.Context().Err() != nil {
			return false
		}
		index, ok := reasoning.rejectedIndex(ge, omitted)
		if !ok {
			return false
		}
		omitted[index] = true
		rejectedSeal = reasoning.sealed[index].Encrypted
		requestPayload = reasoning.without(omitted)
		return true
	}

	var lastErr *ir.GatewayError
	retrySameKey := false
	for keyTry := 0; keyTry < maxKeys || retrySameKey; {
		if !retrySameKey {
			keyTry++
			var uncapped bool
			if apiKey, uncapped = s.uncappedKey(cand.Provider, apiKey, triedKeys); !uncapped {
				ge := errKeysCapped(cand.Provider.ID)
				noteSkipped(r, cand, ge)
				return attemptOutcome{ProviderID: cand.Provider.ID}, false, ge
			}
			if apiKey != "" {
				triedKeys[apiKey] = true
			}
			if reasoning != nil {
				scope = reasoningScope(r, endpointURL, cand.UpstreamModel, apiKey)
				omitted = s.rejectedReasoning.known(reasoning, scope)
				rejectedSeal = ""
				requestPayload = payload
				if len(omitted) != 0 {
					requestPayload = reasoning.without(omitted)
				}
			}
		}
		retrySameKey = false

		// Provider.Timeout bounds the wait for response headers (and a non-stream body); a stream is
		// bounded by its idle gap instead, so long replies are never cut at a fixed wall time.
		reqCtx, cancel := context.WithCancel(r.Context())
		var headerTimer *time.Timer
		if cand.Provider.Timeout > 0 {
			headerTimer = time.AfterFunc(cand.Provider.Timeout, cancel)
		}

		httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpointURL, bytes.NewReader(requestPayload))
		if err != nil {
			if cancel != nil {
				cancel()
			}
			return attemptOutcome{ProviderID: cand.Provider.ID}, false, ir.NewError(500, "request_build_failed", err.Error())
		}
		cand.Provider.ApplyHeaders(httpReq, targetProto, apiKey)

		resp, err := s.doInferenceUpstream(r, client, httpReq, cand.Provider.ID, cand.UpstreamModel, targetProto, apiKey)
		streamsBody := upstreamStreams(passthrough, streamCollect, irReq)
		if headerTimer != nil && (err != nil || streamsBody) {
			headerTimer.Stop()
		}
		if err != nil {
			if cancel != nil {
				cancel()
			}
			if errors.Is(r.Context().Err(), context.Canceled) {
				// Never punish upstream backends when the downstream client disconnects.
				return attemptOutcome{ProviderID: cand.Provider.ID}, false, ir.NewError(499, "request_canceled", "client canceled request")
			}
			ge := ir.NewError(502, "upstream_transport_error", cand.Provider.SafeError(err).Error())
			noteAttemptError(r, ge, apiKey)
			s.Cooldown.MarkFailure(cand.Provider.ID, ge.HTTPStatus, ge.Message)
			return attemptOutcome{ProviderID: cand.Provider.ID}, false, ge
		}

		// Inspect non-2xx HTTP status before streaming/committing.
		hints := router.ParseRateLimitHeaders(resp.Header, time.Now())
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			errBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
			resp.Body.Close()
			if cancel != nil {
				cancel()
			}
			if readErr != nil && errors.Is(r.Context().Err(), context.Canceled) {
				return attemptOutcome{ProviderID: cand.Provider.ID}, false, ir.NewError(499, "request_canceled", "client canceled request")
			}
			ge := codec.ParseUpstreamError(resp.StatusCode, errBody)
			noteAttemptError(r, ge, apiKey)
			if hints.RetryAfter > 0 {
				ge.RetryAfter = hints.RetryAfter
			}
			if recoverReasoning(ge) {
				retrySameKey = true
				continue
			}
			action, classDur := router.ClassifyGatewayError(ge)
			keyDur := ge.RetryAfter
			if keyDur <= 0 {
				keyDur = classDur
			}
			if cand.Provider.Keys != nil && apiKey != "" && (irReq.WebSearch == nil || resp.StatusCode != http.StatusPaymentRequired) {
				cand.Provider.Keys.MarkFailureDetailed(apiKey, resp.StatusCode, ge.Message, keyDur)
			}
			skipSearch402Cooldown := irReq.WebSearch != nil && resp.StatusCode == http.StatusPaymentRequired
			if !skipSearch402Cooldown {
				s.modelHealth.note(cand.Provider.ID, cand.UpstreamModel, resp.StatusCode)
			}
			if !skipSearch402Cooldown && action.RotateKey && cand.Provider.Keys != nil && keyTry < maxKeys {
				if nextKey, rotated := cand.Provider.Keys.NextHealthyExcluding(triedKeys); rotated {
					apiKey = nextKey
					lastErr = ge
					continue
				}
			}
			if !skipSearch402Cooldown && action.Cooldown && (!forced || resp.StatusCode >= 500) && (cand.Provider.Keys == nil || cand.Provider.Keys.HealthyCount() == 0) {
				s.Cooldown.MarkFailureWithRetry(cand.Provider.ID, resp.StatusCode, ge.Message, ge.RetryAfter)
			}
			return attemptOutcome{ProviderID: cand.Provider.ID}, false, ge
		}

		// 2xx status: run either passthrough or stream-collected/translated pipeline with pre-commit checks.
		var (
			outcome   attemptOutcome
			committed bool
			pipeErr   *ir.GatewayError
		)
		if passthrough && !streamCollect {
			outcome, committed, pipeErr = s.servePassthrough(w, resp, irReq, clientCodec, targetProto, cand, apiKey, searchAdapter, searchMode)
		} else {
			routeLabel := "translated:" + string(targetProto)
			if passthrough {
				routeLabel = "passthrough"
			}
			outcome, committed, pipeErr = s.serveTranslated(w, resp, irReq, clientCodec, targetProto, cand, apiKey, routeLabel, searchAdapter, searchMode)
		}
		resp.Body.Close()
		if cancel != nil {
			cancel()
		}

		if ge := cmp.Or(pipeErr, outcome.StreamErr); ge != nil {
			noteAttemptError(r, ge, apiKey)
		}
		if pipeErr == nil {
			if rejectedSeal != "" && outcome.StreamErr == nil {
				s.rejectedReasoning.remember(scope, rejectedSeal)
			}
			noteAttempt(r, cand.UpstreamModel, apiKey, attemptRoute(passthrough, targetProto), &outcome)
			if outcome.ReasoningOnly {
				noteAttemptError(r, errReasoningOnly(), apiKey)
			}
			if cand.Provider.Keys != nil {
				if hints.ProactivelyExhausted && cand.Provider.Keys.Count() > 1 {
					cand.Provider.Keys.MarkExhaustedAndRotate(apiKey, hints.RetryAfter)
				} else {
					cand.Provider.Keys.MarkSuccess(apiKey)
				}
			}
			s.Cooldown.RecordSuccess(cand.Provider.ID)
			s.modelHealth.ok(cand.Provider.ID, cand.UpstreamModel)
			return outcome, committed, nil
		}
		if committed {
			return outcome, true, pipeErr
		}
		if errors.Is(r.Context().Err(), context.Canceled) {
			return outcome, false, ir.NewError(499, "request_canceled", "client canceled request")
		}
		if recoverReasoning(pipeErr) {
			retrySameKey = true
			continue
		}

		// Pre-commit stream/payload error (e.g. HTTP 200 wrapping {"error": ...}).
		action, classDur := router.ClassifyGatewayError(pipeErr)
		if pipeErr.RetryAfter > 0 {
			classDur = pipeErr.RetryAfter
		}
		if router.IsStreamQualityError(pipeErr) || pipeErr.HTTPStatus == 499 {
			if outcome.send != nil {
				noteAttempt(r, cand.UpstreamModel, apiKey, attemptRoute(passthrough, targetProto), &outcome)
			}
			return outcome, false, pipeErr
		}
		skipSearch402Cooldown := irReq.WebSearch != nil && pipeErr.HTTPStatus == http.StatusPaymentRequired
		if !skipSearch402Cooldown {
			s.modelHealth.note(cand.Provider.ID, cand.UpstreamModel, pipeErr.HTTPStatus)
		}
		if !skipSearch402Cooldown && cand.Provider.Keys != nil && apiKey != "" {
			cand.Provider.Keys.MarkFailureDetailed(apiKey, pipeErr.HTTPStatus, pipeErr.Message, classDur)
		}
		if !skipSearch402Cooldown && action.RotateKey && cand.Provider.Keys != nil && keyTry < maxKeys {
			if nextKey, rotated := cand.Provider.Keys.NextHealthyExcluding(triedKeys); rotated {
				apiKey = nextKey
				lastErr = pipeErr
				continue
			}
		}
		if !skipSearch402Cooldown && action.Cooldown && (!forced || pipeErr.HTTPStatus >= 500) && (cand.Provider.Keys == nil || cand.Provider.Keys.HealthyCount() == 0) {
			s.Cooldown.MarkFailureWithRetry(cand.Provider.ID, pipeErr.HTTPStatus, pipeErr.Message, pipeErr.RetryAfter)
		}
		return outcome, false, pipeErr
	}

	return attemptOutcome{ProviderID: cand.Provider.ID}, false, lastErr
}

func attemptRoute(passthrough bool, target ir.Protocol) string {
	if passthrough {
		return "passthrough"
	}
	return "translated:" + string(target)
}

func buildUpstreamPayload(
	clientProto ir.Protocol,
	targetProto ir.Protocol,
	passthrough bool,
	streamCollect bool,
	irReq *ir.Request,
	rawBody []byte,
	cand routing.Candidate,
) ([]byte, *ir.GatewayError) {
	if passthrough {
		if clientProto == ir.ProtoGemini {
			return rawBody, nil
		}
		outBody := rawBody
		var err error
		if cand.UpstreamModel != "" && cand.UpstreamModel != irReq.Model {
			outBody, err = codec.RewriteModelJSON(outBody, cand.UpstreamModel)
			if err != nil {
				return nil, ir.NewError(400, "invalid_json", err.Error())
			}
		}
		if streamCollect {
			includeUsage := targetProto == ir.ProtoOpenAIChat &&
				cand.Provider.Quirks.IncludeUsageInStream &&
				!cand.Provider.Quirks.OmitStreamOptions
			outBody, err = codec.RewriteStreamOptionsJSON(outBody, true, includeUsage)
			if err != nil {
				return nil, ir.NewError(400, "invalid_json", err.Error())
			}
		}
		irReq.UsageInjected = false
		if clientProto == ir.ProtoOpenAIChat && targetProto == ir.ProtoOpenAIChat && irReq.Stream && !streamCollect &&
			cand.Provider.Quirks.IncludeUsageInStream && !cand.Provider.Quirks.OmitStreamOptions &&
			!bytes.Contains(outBody, []byte(`"stream_options"`)) {
			// Ask for the final usage chunk so the ledger has tokens; it is hidden from the client.
			if injected, ierr := codec.RewriteStreamOptionsJSON(outBody, true, true); ierr == nil {
				outBody, irReq.UsageInjected = injected, true
			}
		}
		if clientProto == ir.ProtoOpenAIChat && targetProto == ir.ProtoOpenAIChat {
			outBody, err = codec.ApplyOpenAIChatQuirksJSON(outBody, cand.Provider.Quirks)
			if err != nil {
				return nil, ir.NewError(400, "invalid_json", err.Error())
			}
			outBody, err = codec.StripReasoningSamplingJSON(outBody, cand.UpstreamModel, cand.Provider.Quirks)
			if err != nil {
				return nil, ir.NewError(400, "invalid_json", err.Error())
			}
			if codec.IsDeepSeekTarget(cand.Provider.Preset, cand.Provider.ID, cand.UpstreamModel) {
				outBody, err = codec.ApplyDeepSeekChatJSON(outBody, cand.Provider.Quirks.EchoReasoningContent)
				if err != nil {
					return nil, ir.NewError(400, "invalid_json", err.Error())
				}
			}
		} else if clientProto == ir.ProtoAnthropic && targetProto == ir.ProtoAnthropic {
			if cand.Provider.Preset == "deepseek" || cand.Provider.ID == "deepseek" {
				outBody, err = codec.ApplyDeepSeekAnthropicJSON(outBody)
			} else if strings.Contains(strings.ToLower(cand.UpstreamModel), "claude") {
				outBody, err = codec.SanitizeClaudeThinkingJSON(outBody)
			}
			if err != nil {
				return nil, ir.NewError(400, "invalid_json", err.Error())
			}
		} else if clientProto == ir.ProtoOpenAIResp && targetProto == ir.ProtoOpenAIResp {
			outBody, err = codec.StripReasoningSamplingJSON(outBody, cand.UpstreamModel, cand.Provider.Quirks)
			if err != nil {
				return nil, ir.NewError(400, "invalid_json", err.Error())
			}
			// Only OpenAI's and DeepSeek's own Responses APIs take image detail "original" (Codex
			// sends it); other backends refuse it, so it goes as "high".
			if !cand.Provider.ResponsesStateful && cand.Provider.Preset != "deepseek" && cand.Provider.ID != "deepseek" {
				outBody, err = codec.DowngradeImageDetailJSON(outBody)
				if err != nil {
					return nil, ir.NewError(400, "invalid_json", err.Error())
				}
			}
		}
		return outBody, nil
	}

	targetCodec, ok := codecs.For(targetProto)
	if !ok {
		return nil, ir.NewError(500, "missing_codec", "no codec registered for "+string(targetProto))
	}
	quirks := cand.Provider.Quirks
	if targetProto == ir.ProtoGemini {
		quirks.GeminiToolJSONSchema = cand.Provider.SupportsGeminiToolJSONSchema()
	}
	return targetCodec.BuildRequest(irReq, cand.UpstreamModel, true, quirks)
}

// applyRequestTransforms applies the provider's declarative transforms to the outgoing body, in
// the target protocol: the system prompt configured for the upstream model is appended, then
// extra_body fields fill in (or, written "!name", replace) top-level fields. Both run after
// masking, so operator-configured text is never masked. It also returns the default effort it filled in.
func (s *Server) applyRequestTransforms(targetProto ir.Protocol, payload []byte, cand routing.Candidate) ([]byte, string, *ir.GatewayError) {
	out := payload
	if text := cand.Provider.SystemPromptFor(cand.UpstreamModel); text != "" {
		next, err := codec.AppendSystemPromptJSON(targetProto, out, text)
		if err != nil {
			return nil, "", ir.NewError(400, "invalid_json", "append system prompt: "+err.Error())
		}
		out = next
	}
	if extra := cand.Provider.GetExtraBody(); len(extra) > 0 {
		next, err := codec.MergeExtraBodyJSON(out, extra)
		if err != nil {
			return nil, "", ir.NewError(400, "invalid_json", "merge extra_body: "+err.Error())
		}
		out = next
	}
	// The account catalog authorizes this exact upstream model, including after configured transforms.
	if cand.Provider.IsWorkersAI() {
		selected, err := codec.RewriteModelJSON(out, cand.UpstreamModel)
		if err != nil {
			return nil, "", ir.NewError(400, "invalid_json", err.Error())
		}
		out = selected
	}
	return s.applyFamilyEffort(targetProto, out, cand)
}

func setProvenanceHeaders(w http.ResponseWriter, cand routing.Candidate, routeLabel string) {
	h := w.Header()
	h.Set("X-Nexus-Provider", cand.Provider.ID)
	h.Set("X-Nexus-Upstream-Model", cand.UpstreamModel)
	h.Set("X-Nexus-Route", routeLabel)
	if cand.Source != "" {
		h.Set("X-Nexus-Route-Source", cand.Source)
	}
}

func setSearchHeaders(w http.ResponseWriter, adapter, mode string) {
	if adapter == "" {
		return
	}
	h := w.Header()
	h.Set("X-Nexus-Search-Adapter", adapter)
	if mode != "" {
		h.Set("X-Nexus-Search-Mode", mode)
	}
}

func maskKeyLabel(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return "local"
	}
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "..." + key[len(key)-4:]
}

// upstreamStreams reports whether the upstream reply is an SSE stream (translated attempts and
// stream-collected passthrough always stream; plain passthrough mirrors the client).
func upstreamStreams(passthrough, streamCollect bool, irReq *ir.Request) bool {
	return !passthrough || streamCollect || irReq.Stream
}

// forwardsPreviousID reports whether previous_response_id may be sent to p as is: only to a
// provider that keeps Responses turns, and only for a response it issued (or one the gateway has
// no record of, which only that provider could know).
func (s *Server) forwardsPreviousID(p *provider.Provider, prevID string) bool {
	if !p.ResponsesStateful {
		return false
	}
	if _, known := s.RespStore.Lookup(prevID); !known {
		return true
	}
	maker := s.RespStore.Maker(prevID)
	return maker == "" || maker == p.ID
}

var shapeRefusalWords = []string{
	"unsupported input item", "unsupported_input_item", "unknown item type", "unsupported item",
	"unknown parameter", "unrecognized request argument", "not supported", "unsupported parameter",
	"does not match any of the expected tags", "invalid input item", "unknown variant",
}

// isShapeRefusal reports a client-error refusal of the request's shape (not of its content).
func isShapeRefusal(ge *ir.GatewayError) bool {
	if ge == nil || (ge.HTTPStatus != 400 && ge.HTTPStatus != 404 && ge.HTTPStatus != 422) {
		return false
	}
	hay := strings.ToLower(ge.Code + " " + ge.Message)
	if strings.Contains(hay, "model") && (strings.Contains(hay, "not found") || strings.Contains(hay, "not available")) {
		return false // a missing model is not a shape problem
	}
	for _, w := range shapeRefusalWords {
		if strings.Contains(hay, w) {
			return true
		}
	}
	return false
}

// toolsRequireResponses recognizes OpenAI's refusal of tools with reasoning on Chat. It has no code of
// its own and its wording changes, so only the terms every version names are matched.
func toolsRequireResponses(ge *ir.GatewayError) bool {
	message := strings.ToLower(ge.Message)
	return ge.HTTPStatus == http.StatusBadRequest && strings.Contains(message, "function tools") &&
		strings.Contains(message, "reasoning_effort") && strings.Contains(message, "/v1/responses")
}

// chatRefusesTools reports that cand's Chat API refused tools with reasoning before, and that req has
// reasoning on. With reasoning off the same API takes tools.
func (s *Server) chatRefusesTools(cand routing.Candidate, req *ir.Request) bool {
	if _, refused := s.toolsRefused.Load(cand.Provider.ID + "|" + cand.UpstreamModel); !refused {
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

func (s *Server) responsesShapeRefused(cand routing.Candidate) bool {
	_, ok := s.respRefused.Load(cand.Provider.ID + "|" + cand.UpstreamModel)
	return ok
}

func (s *Server) markResponsesShapeRefused(cand routing.Candidate) {
	s.respRefused.Store(cand.Provider.ID+"|"+cand.UpstreamModel, true)
}
