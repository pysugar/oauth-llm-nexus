package openairesp

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

type activeOutputKind int

const (
	outNone activeOutputKind = iota
	outThought
	outMessage
	outTool
)

type respEncoder struct {
	id          string
	model       string
	created     int64
	seq         int
	started     bool
	finished    bool
	outIdx      int
	activeKind  activeOutputKind
	activeID    string
	activeCall  string
	activeName  string
	activeTool  ir.ClientTool
	inputBuf    ir.CustomInputReader
	textBuf     strings.Builder
	thoughtBuf  strings.Builder
	argsBuf     strings.Builder
	usage       ir.Usage
	annotations []ir.URLCitation
	seenAnnot   map[string]bool
	outputItems []map[string]any
}

// NewEncoder creates an OpenAI Responses SSE StreamEncoder.
func (c *Codec) NewEncoder(model string) codec.StreamEncoder {
	return &respEncoder{
		id:        ir.NewID("resp_"),
		model:     model,
		created:   time.Now().Unix(),
		seenAnnot: make(map[string]bool),
	}
}

// ResponseID returns the response ID emitted in response.created and response.completed events.
func (e *respEncoder) ResponseID() string {
	return e.id
}

func (e *respEncoder) nextSeq() int {
	s := e.seq
	e.seq++
	return s
}

func (e *respEncoder) emit(w *sse.Writer, evType string, payload map[string]any) error {
	payload["type"] = evType
	payload["sequence_number"] = e.nextSeq()
	return w.WriteJSON(evType, payload)
}

func (e *respEncoder) ensureStarted(w *sse.Writer) error {
	if e.started {
		return nil
	}
	e.started = true
	base := map[string]any{
		"id":         e.id,
		"object":     "response",
		"created_at": e.created,
		"model":      e.model,
		"status":     "in_progress",
		"output":     []any{},
	}
	if err := e.emit(w, "response.created", map[string]any{"response": base}); err != nil {
		return err
	}
	return e.emit(w, "response.in_progress", map[string]any{"response": base})
}

func (e *respEncoder) closeActive(w *sse.Writer) error {
	switch e.activeKind {
	case outThought:
		full := e.thoughtBuf.String()
		e.thoughtBuf.Reset()
		if err := e.emit(w, "response.reasoning_summary_text.done", map[string]any{
			"item_id":       e.activeID,
			"output_index":  e.outIdx,
			"summary_index": 0,
			"text":          full,
		}); err != nil {
			return err
		}
		part := map[string]any{"type": "summary_text", "text": full}
		if err := e.emit(w, "response.reasoning_summary_part.done", map[string]any{
			"item_id":       e.activeID,
			"output_index":  e.outIdx,
			"summary_index": 0,
			"part":          part,
		}); err != nil {
			return err
		}
		item := map[string]any{
			"id":      e.activeID,
			"type":    "reasoning",
			"status":  "completed",
			"summary": []map[string]any{part},
		}
		e.outputItems = append(e.outputItems, item)
		e.outIdx++
		e.activeKind = outNone
		return e.emit(w, "response.output_item.done", map[string]any{
			"output_index": e.outIdx - 1,
			"item":         item,
		})

	case outMessage:
		full := e.textBuf.String()
		e.textBuf.Reset()
		if err := e.emit(w, "response.output_text.done", map[string]any{
			"item_id":       e.activeID,
			"output_index":  e.outIdx,
			"content_index": 0,
			"text":          full,
		}); err != nil {
			return err
		}
		part := map[string]any{"type": "output_text", "text": full, "annotations": formatRespAnnotations(e.annotations)}
		if err := e.emit(w, "response.content_part.done", map[string]any{
			"item_id":       e.activeID,
			"output_index":  e.outIdx,
			"content_index": 0,
			"part":          part,
		}); err != nil {
			return err
		}
		item := map[string]any{
			"id":      e.activeID,
			"type":    "message",
			"role":    "assistant",
			"status":  "completed",
			"content": []map[string]any{part},
		}
		e.outputItems = append(e.outputItems, item)
		e.outIdx++
		e.activeKind = outNone
		return e.emit(w, "response.output_item.done", map[string]any{
			"output_index": e.outIdx - 1,
			"item":         item,
		})

	case outTool:
		args := ir.ArgsOrEmpty(e.argsBuf.String())
		e.argsBuf.Reset()
		item := callItem(e.activeID, e.activeCall, e.activeName, args, e.activeTool, "completed")
		switch e.activeTool.Type {
		case "":
			if err := e.emit(w, "response.function_call_arguments.done", map[string]any{
				"item_id":      e.activeID,
				"output_index": e.outIdx,
				"arguments":    args,
			}); err != nil {
				return err
			}
		case ir.ToolCustom:
			input := item["input"].(string)
			if err := e.customDelta(w, e.inputBuf.Close()); err != nil {
				return err
			}
			if err := e.emit(w, "response.custom_tool_call_input.done", map[string]any{
				"item_id":      e.activeID,
				"output_index": e.outIdx,
				"input":        input,
			}); err != nil {
				return err
			}
		}
		e.outputItems = append(e.outputItems, item)
		e.outIdx++
		e.activeKind = outNone
		return e.emit(w, "response.output_item.done", map[string]any{
			"output_index": e.outIdx - 1,
			"item":         item,
		})
	}
	return nil
}

// callItem is a tool call the way the client declared the tool. args "" is a call still being given.
func callItem(id, callID, name, args string, client ir.ClientTool, status string) map[string]any {
	item := map[string]any{"id": id, "call_id": callID, "status": status}
	switch client.Type {
	case ir.ToolCustom:
		item["type"], item["name"], item["input"] = "custom_tool_call", client.NameOr(name), ir.CustomInput(args)
	case ir.ToolLocalShell:
		item["type"], item["action"] = "local_shell_call", ir.LocalShellAction(args)
	case ir.ToolSearch:
		item["type"], item["execution"], item["arguments"] = "tool_search_call", "client", ir.ParseArgs(args)
	default:
		item["type"], item["name"], item["arguments"] = "function_call", client.NameOr(name), args
		if client.Namespace != "" {
			item["encrypted_function_args"] = []any{} // Codex takes a namespaced call without it as sealed
		}
	}
	if client.Namespace != "" {
		item["namespace"] = client.Namespace
	}
	return item
}

func callItemID(client ir.ClientTool) string {
	switch client.Type {
	case ir.ToolCustom:
		return ir.NewID("ctc_")
	case ir.ToolLocalShell:
		return ir.NewID("lsh_")
	case ir.ToolSearch:
		return ir.NewID("tsc_")
	}
	return ir.NewID("fc_")
}

func (e *respEncoder) customDelta(w *sse.Writer, text string) error {
	if text == "" {
		return nil
	}
	return e.emit(w, "response.custom_tool_call_input.delta", map[string]any{
		"item_id":      e.activeID,
		"output_index": e.outIdx,
		"delta":        text,
	})
}

// toolArgs gives the next piece of the open call's arguments. A shell or search call has no delta
// form; it is complete in output_item.done.
func (e *respEncoder) toolArgs(w *sse.Writer, piece string) error {
	if piece == "" {
		return nil
	}
	e.argsBuf.WriteString(piece)
	switch e.activeTool.Type {
	case ir.ToolCustom:
		return e.customDelta(w, e.inputBuf.Write(piece))
	case "":
		return e.emit(w, "response.function_call_arguments.delta", map[string]any{
			"item_id":      e.activeID,
			"output_index": e.outIdx,
			"delta":        piece,
		})
	}
	return nil
}

func (e *respEncoder) openThought(w *sse.Writer) error {
	if e.activeKind == outThought {
		return nil
	}
	if err := e.closeActive(w); err != nil {
		return err
	}
	e.activeKind = outThought
	e.activeID = ir.NewID("rs_")
	item := map[string]any{
		"id":      e.activeID,
		"type":    "reasoning",
		"status":  "in_progress",
		"summary": []any{},
	}
	if err := e.emit(w, "response.output_item.added", map[string]any{
		"output_index": e.outIdx,
		"item":         item,
	}); err != nil {
		return err
	}
	return e.emit(w, "response.reasoning_summary_part.added", map[string]any{
		"item_id":       e.activeID,
		"output_index":  e.outIdx,
		"summary_index": 0,
		"part":          map[string]any{"type": "summary_text", "text": ""},
	})
}

func (e *respEncoder) openMessage(w *sse.Writer) error {
	if e.activeKind == outMessage {
		return nil
	}
	if err := e.closeActive(w); err != nil {
		return err
	}
	e.activeKind = outMessage
	e.activeID = ir.NewID("msg_")
	item := map[string]any{
		"id":      e.activeID,
		"type":    "message",
		"role":    "assistant",
		"status":  "in_progress",
		"content": []any{},
	}
	if err := e.emit(w, "response.output_item.added", map[string]any{
		"output_index": e.outIdx,
		"item":         item,
	}); err != nil {
		return err
	}
	return e.emit(w, "response.content_part.added", map[string]any{
		"item_id":       e.activeID,
		"output_index":  e.outIdx,
		"content_index": 0,
		"part":          map[string]any{"type": "output_text", "text": "", "annotations": []any{}},
	})
}

func (e *respEncoder) Encode(ev ir.Event, w *sse.Writer) error {
	switch ev.Kind {
	case ir.EventStart:
		if ev.ResponseID != "" {
			e.id = ev.ResponseID
		}
		if ev.Model != "" {
			e.model = ev.Model
		}
		ir.MergeUsage(&e.usage, ev.Usage)
		return e.ensureStarted(w)

	case ir.EventUsage:
		ir.MergeUsage(&e.usage, ev.Usage)
		return nil

	case ir.EventAnnotation:
		if ev.Annotation == nil || ev.Annotation.URL == "" || e.seenAnnot[ev.Annotation.URL] {
			return nil
		}
		e.seenAnnot[ev.Annotation.URL] = true
		idx := len(e.annotations)
		e.annotations = append(e.annotations, *ev.Annotation)
		if e.activeKind == outMessage {
			return e.emit(w, "response.output_text.annotation.added", map[string]any{
				"item_id":          e.activeID,
				"output_index":     e.outIdx,
				"content_index":    0,
				"annotation_index": idx,
				"annotation":       formatRespAnnotation(*ev.Annotation),
			})
		}
		return nil

	case ir.EventThought:
		if ev.Text == "" {
			return nil
		}
		if err := e.ensureStarted(w); err != nil {
			return err
		}
		if err := e.openThought(w); err != nil {
			return err
		}
		e.thoughtBuf.WriteString(ev.Text)
		return e.emit(w, "response.reasoning_summary_text.delta", map[string]any{
			"item_id":       e.activeID,
			"output_index":  e.outIdx,
			"summary_index": 0,
			"delta":         ev.Text,
		})

	case ir.EventText:
		if ev.Text == "" {
			return nil
		}
		if err := e.ensureStarted(w); err != nil {
			return err
		}
		if err := e.openMessage(w); err != nil {
			return err
		}
		e.textBuf.WriteString(ev.Text)
		return e.emit(w, "response.output_text.delta", map[string]any{
			"item_id":       e.activeID,
			"output_index":  e.outIdx,
			"content_index": 0,
			"delta":         ev.Text,
		})

	case ir.EventToolCallStart:
		if err := e.ensureStarted(w); err != nil {
			return err
		}
		if err := e.closeActive(w); err != nil {
			return err
		}
		e.activeKind = outTool
		e.activeID = callItemID(ev.Client)
		e.activeCall = ev.CallID
		if e.activeCall == "" {
			e.activeCall = ir.NewID("call_")
		}
		e.activeName, e.activeTool = ev.Name, ev.Client
		e.inputBuf = ir.CustomInputReader{}
		if err := e.emit(w, "response.output_item.added", map[string]any{
			"output_index": e.outIdx,
			"item":         callItem(e.activeID, e.activeCall, e.activeName, "", ev.Client, "in_progress"),
		}); err != nil {
			return err
		}
		return e.toolArgs(w, ev.Args)

	case ir.EventToolCallDelta:
		if ev.Args == "" {
			return nil
		}
		if e.activeKind != outTool {
			ev.Kind = ir.EventToolCallStart
			return e.Encode(ev, w)
		}
		return e.toolArgs(w, ev.Args)

	case ir.EventToolCallDone:
		if e.activeKind == outTool {
			return e.closeActive(w)
		}
		return nil

	case ir.EventFinish:
		ir.MergeUsage(&e.usage, ev.Usage)
		return e.finishWith(w, ev.FinishReason, e.usage)

	case ir.EventError:
		if ev.Err == nil {
			return nil
		}
		return e.emit(w, "error", map[string]any{
			"error": map[string]any{
				"type":    ev.Err.Type,
				"code":    ev.Err.Code,
				"message": ev.Err.Message,
			},
		})
	}
	return nil
}

func (e *respEncoder) Finish(w *sse.Writer) error {
	if e.finished {
		return nil
	}
	return e.finishWith(w, ir.FinishStop, e.usage)
}

func (e *respEncoder) finishWith(w *sse.Writer, reason string, u ir.Usage) error {
	if e.finished {
		return nil
	}
	e.finished = true
	if err := e.ensureStarted(w); err != nil {
		return err
	}
	if err := e.closeActive(w); err != nil {
		return err
	}

	status := "completed"
	evName := "response.completed"
	var incompleteDetails map[string]any
	if reason == ir.FinishLength {
		status = "incomplete"
		evName = "response.incomplete"
		incompleteDetails = map[string]any{"reason": "max_output_tokens"}
	} else if reason == ir.FinishContentFilter {
		status = "incomplete"
		evName = "response.incomplete"
		incompleteDetails = map[string]any{"reason": "content_filter"}
	}

	respObj := map[string]any{
		"id":         e.id,
		"object":     "response",
		"created_at": e.created,
		"model":      e.model,
		"status":     status,
		"output":     e.outputItems,
		"usage":      encodeRespUsage(u),
	}
	if incompleteDetails != nil {
		respObj["incomplete_details"] = incompleteDetails
	}
	return e.emit(w, evName, map[string]any{"response": respObj})
}

// EncodeResult renders an aggregated IR Result into a non-streaming OpenAI Responses JSON payload.
func (c *Codec) EncodeResult(res *ir.Result) ([]byte, *ir.GatewayError) {
	if res == nil {
		return nil, ir.NewError(500, "empty_result", "nil result")
	}
	id := res.ID
	if id == "" {
		id = ir.NewID("resp_")
	}

	var output []map[string]any
	var textBuf strings.Builder
	var thoughtBuf strings.Builder

	flushText := func() {
		if textBuf.Len() == 0 {
			return
		}
		output = append(output, map[string]any{
			"id":     ir.NewID("msg_"),
			"type":   "message",
			"role":   "assistant",
			"status": "completed",
			"content": []map[string]any{{
				"type":        "output_text",
				"text":        textBuf.String(),
				"annotations": formatRespAnnotations(res.Annotations),
			}},
		})
		textBuf.Reset()
	}

	flushThought := func() {
		if thoughtBuf.Len() == 0 {
			return
		}
		output = append(output, map[string]any{
			"id":     ir.NewID("rs_"),
			"type":   "reasoning",
			"status": "completed",
			"summary": []map[string]any{{
				"type": "summary_text",
				"text": thoughtBuf.String(),
			}},
		})
		thoughtBuf.Reset()
	}

	for _, p := range res.Content {
		switch p.Kind {
		case ir.KindThought:
			flushText()
			thoughtBuf.WriteString(p.Text)
		case ir.KindText, ir.KindRefusal, "":
			flushThought()
			textBuf.WriteString(p.Text)
		case ir.KindToolCall:
			flushThought()
			flushText()
			cid := p.CallID
			if cid == "" {
				cid = ir.NewID("call_")
			}
			output = append(output, callItem(callItemID(p.Client), cid, p.Name, ir.ArgsOrEmpty(p.Args), p.Client, "completed"))
		}
	}
	flushThought()
	flushText()

	status := "completed"
	var incompleteDetails map[string]any
	if res.FinishReason == ir.FinishLength {
		status = "incomplete"
		incompleteDetails = map[string]any{"reason": "max_output_tokens"}
	} else if res.FinishReason == ir.FinishContentFilter {
		status = "incomplete"
		incompleteDetails = map[string]any{"reason": "content_filter"}
	}

	resp := map[string]any{
		"id":         id,
		"object":     "response",
		"created_at": time.Now().Unix(),
		"model":      res.Model,
		"status":     status,
		"output":     output,
		"usage":      encodeRespUsage(res.Usage),
	}
	if incompleteDetails != nil {
		resp["incomplete_details"] = incompleteDetails
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		return nil, ir.NewError(500, "marshal_error", err.Error())
	}
	return raw, nil
}

// EncodeError renders a GatewayError in OpenAI's JSON error envelope.
func (c *Codec) EncodeError(err *ir.GatewayError) []byte {
	if err == nil {
		err = ir.NewError(500, "internal_error", "unknown error")
	}
	body, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"message": err.Message,
			"type":    err.Type,
			"code":    err.Code,
		},
	})
	return body
}

func formatRespAnnotation(a ir.URLCitation) map[string]any {
	out := map[string]any{
		"type": "url_citation",
		"url":  a.URL,
	}
	if a.Title != "" {
		out["title"] = a.Title
	}
	if a.StartIndex != 0 {
		out["start_index"] = a.StartIndex
	}
	if a.EndIndex != 0 {
		out["end_index"] = a.EndIndex
	}
	return out
}

func formatRespAnnotations(list []ir.URLCitation) []any {
	if len(list) == 0 {
		return []any{}
	}
	out := make([]any, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, a := range list {
		if a.URL == "" || seen[a.URL] {
			continue
		}
		seen[a.URL] = true
		out = append(out, formatRespAnnotation(a))
	}
	return out
}

func encodeRespUsage(u ir.Usage) map[string]any {
	out := map[string]any{
		"input_tokens":  u.InputTokens,
		"output_tokens": u.OutputTokens,
		"total_tokens":  u.TotalTokens(),
	}
	if u.CacheReadTokens > 0 {
		out["input_tokens_details"] = map[string]any{
			"cached_tokens": u.CacheReadTokens,
		}
	}
	if u.ReasoningTokens > 0 {
		out["output_tokens_details"] = map[string]any{
			"reasoning_tokens": u.ReasoningTokens,
		}
	}
	return out
}
