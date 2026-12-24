package openairesp

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

type respAnnotationIn struct {
	Type       string `json:"type"`
	URL        string `json:"url"`
	Title      string `json:"title"`
	StartIndex int    `json:"start_index"`
	EndIndex   int    `json:"end_index"`
}

type respStreamEnvelope struct {
	Type        string            `json:"type"`
	ItemID      string            `json:"item_id"`
	OutputIndex *int              `json:"output_index"`
	CallID      string            `json:"call_id"`
	Delta       string            `json:"delta"`
	Arguments   string            `json:"arguments"`
	Input       string            `json:"input"`
	Annotation  *respAnnotationIn `json:"annotation"`
	Part        *struct {
		Type        string             `json:"type"`
		Annotations []respAnnotationIn `json:"annotations"`
	} `json:"part"`
	Item     *respOutItem `json:"item"`
	Response *struct {
		ID     string `json:"id"`
		Model  string `json:"model"`
		Status string `json:"status"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		IncompleteDetails *struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Usage  *respUsage    `json:"usage"`
		Output []respOutItem `json:"output"`
	} `json:"response"`
	Error json.RawMessage `json:"error"`
}

// respOutItem is one item of a Responses reply, in the stream or in the finished response.
type respOutItem struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	CallID    string          `json:"call_id"`
	Namespace string          `json:"namespace"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"` // a JSON string; an object on tool_search_call
	Input     string          `json:"input"`
	Execution string          `json:"execution"`
	Action    json.RawMessage `json:"action"`
	Content   []struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Refusal string `json:"refusal"`
	} `json:"content"`
	Summary []respTextItem `json:"summary"`
}

type respUsage struct {
	InputTokens        int `json:"input_tokens"`
	OutputTokens       int `json:"output_tokens"`
	InputTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	OutputTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
}

type respToolItem struct {
	callID  string
	name    string
	client  ir.ClientTool
	argsBuf strings.Builder
	gotArgs bool // the item's own arguments (or input) have started to arrive
	started bool
	done    bool
}

type respDecoder struct {
	sawTerminal bool
	sentStart   bool
	sentFinish  bool
	respID      string
	model       string
	usage       ir.Usage
	tools       map[string]*respToolItem // under every key an event may name the item by
	active      *respToolItem            // the call being given
	waiting     []*respToolItem          // calls that overlap it, in order
	hasToolCall bool

	// Text and reasoning already given, in the whole reply and since the last finished item.
	sawText, sawThought   bool
	textOpen, thoughtOpen bool
}

// NewDecoder returns an OpenAI Responses SSE StreamDecoder.
func (c *Codec) NewDecoder(_ codec.Quirks) codec.StreamDecoder {
	return &respDecoder{
		tools: make(map[string]*respToolItem),
	}
}

// Complete implements codec.StreamDecoder.
func (d *respDecoder) Complete() bool { return d.sawTerminal }

func (d *respDecoder) DecodeFrame(frame sse.Event) ([]ir.Event, bool, *ir.GatewayError) {
	if len(frame.Data) == 0 {
		return nil, false, nil
	}
	if sse.IsDone(frame.Data) {
		d.sawTerminal = true
		return d.Flush(), true, nil
	}

	var env respStreamEnvelope
	if err := json.Unmarshal(frame.Data, &env); err != nil {
		return nil, false, nil
	}
	evType := env.Type
	if evType == "" {
		evType = frame.Type
	}

	var out []ir.Event
	switch evType {
	case "response.created", "response.in_progress":
		if env.Response != nil {
			if env.Response.ID != "" {
				d.respID = env.Response.ID
			}
			if env.Response.Model != "" {
				d.model = env.Response.Model
			}
		}
		if !d.sentStart {
			d.sentStart = true
			out = append(out, ir.Event{
				Kind:       ir.EventStart,
				ResponseID: d.respID,
				Model:      d.model,
			})
		}

	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if env.Delta != "" {
			d.sawThought, d.thoughtOpen = true, true
			out = append(out, ir.Event{Kind: ir.EventThought, Text: env.Delta})
		}

	case "response.output_text.delta", "response.refusal.delta":
		if !d.sentStart {
			d.sentStart = true
			out = append(out, ir.Event{Kind: ir.EventStart, ResponseID: d.respID, Model: d.model})
		}
		if env.Delta != "" {
			d.sawText, d.textOpen = true, true
			out = append(out, ir.Event{Kind: ir.EventText, Text: env.Delta})
		}

	case "response.web_search_call.in_progress", "response.web_search_call.searching", "response.web_search_call.completed":
		if !d.sentStart {
			d.sentStart = true
			out = append(out, ir.Event{Kind: ir.EventStart, ResponseID: d.respID, Model: d.model})
		}
		out = append(out, ir.Event{Kind: ir.EventServerActivity})

	case "response.output_text.annotation.added":
		if env.Annotation != nil && env.Annotation.URL != "" && (env.Annotation.Type == "" || env.Annotation.Type == "url_citation") {
			c := ir.URLCitation{
				URL:        env.Annotation.URL,
				Title:      env.Annotation.Title,
				StartIndex: env.Annotation.StartIndex,
				EndIndex:   env.Annotation.EndIndex,
			}
			out = append(out, ir.Event{Kind: ir.EventAnnotation, Annotation: &c})
		}

	case "response.content_part.done":
		if env.Part != nil {
			for _, a := range env.Part.Annotations {
				if a.URL != "" && (a.Type == "" || a.Type == "url_citation") {
					c := ir.URLCitation{
						URL:        a.URL,
						Title:      a.Title,
						StartIndex: a.StartIndex,
						EndIndex:   a.EndIndex,
					}
					out = append(out, ir.Event{Kind: ir.EventAnnotation, Annotation: &c})
				}
			}
		}

	case "response.output_item.added":
		if env.Item == nil {
			break
		}
		switch env.Item.Type {
		case "message", "reasoning":
		case "function_call", "custom_tool_call":
			st, started := d.openTool(env.Item, env.OutputIndex)
			out = append(out, started...)
			out = append(out, d.toolArgs(st, firstNonEmpty(respArguments(env.Item.Arguments), env.Item.Input))...)
		default:
			// A hosted tool at work, or an item that is only complete once done.
			out = append(out, ir.Event{Kind: ir.EventServerActivity})
		}

	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		if st := d.toolFor(env.ItemID, env.OutputIndex, env.CallID); st != nil {
			out = append(out, d.toolArgs(st, env.Delta)...)
		}

	case "response.function_call_arguments.done", "response.custom_tool_call_input.done":
		if st := d.toolFor(env.ItemID, env.OutputIndex, env.CallID); st != nil {
			out = append(out, d.closeTool(st, firstNonEmpty(env.Arguments, env.Input))...)
		}

	case "response.output_item.done":
		if env.Item != nil {
			out = append(out, d.wholeItem(env.Item, env.OutputIndex)...)
			switch env.Item.Type {
			case "message":
				d.textOpen = false
			case "reasoning":
				d.thoughtOpen = false
			}
		}

	case "response.completed", "response.incomplete":
		d.sawTerminal = true
		var reason string
		if env.Response != nil {
			if env.Response.Usage != nil {
				d.usage = parseRespUsage(env.Response.Usage)
			}
			if env.Response.IncompleteDetails != nil && env.Response.IncompleteDetails.Reason != "" {
				switch env.Response.IncompleteDetails.Reason {
				case "max_output_tokens":
					reason = ir.FinishLength
				case "content_filter":
					reason = ir.FinishContentFilter
				}
			}
		}
		if env.Response != nil {
			d.textOpen, d.thoughtOpen = d.sawText, d.sawText || d.sawThought
			for i := range env.Response.Output {
				out = append(out, d.wholeItem(&env.Response.Output[i], &i)...)
			}
		}
		out = append(out, d.flushPendingTools()...)
		if reason == "" {
			if d.hasToolCall {
				reason = ir.FinishToolCalls
			} else {
				reason = ir.FinishStop
			}
		}
		d.sentFinish = true
		out = append(out, ir.Event{
			Kind:         ir.EventFinish,
			FinishReason: reason,
			Usage:        d.usage,
		})
		return out, true, nil

	case "response.failed":
		msg := "response failed"
		code := "response_failed"
		if env.Response != nil && env.Response.Error != nil {
			if env.Response.Error.Message != "" {
				msg = env.Response.Error.Message
			}
			if env.Response.Error.Code != "" {
				code = env.Response.Error.Code
			}
		}
		return nil, true, codec.StreamError(code, code, msg)

	case "error":
		// OpenAI puts code and message at the top level; relays nest them under "error".
		return nil, true, codec.ParseStreamError(frame.Data)
	}

	return out, false, nil
}

func (d *respDecoder) Flush() []ir.Event {
	var out []ir.Event
	out = append(out, d.flushPendingTools()...)
	if !d.sentFinish {
		d.sentFinish = true
		reason := ir.FinishStop
		if d.hasToolCall {
			reason = ir.FinishToolCalls
		}
		out = append(out, ir.Event{
			Kind:         ir.EventFinish,
			FinishReason: reason,
			Usage:        d.usage,
		})
	}
	return out
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// toolFor finds the call an event is about. Relays differ in which names they send, and some give
// one item another id in every event; the position is used only when no call id is there to tell.
func (d *respDecoder) toolFor(id string, index *int, callID string) *respToolItem {
	if st := d.tools["id:"+id]; st != nil && id != "" {
		return st
	}
	if callID != "" {
		return d.tools["call:"+callID]
	}
	if index != nil {
		return d.tools["index:"+strconv.Itoa(*index)]
	}
	return nil
}

// wholeItem emits what a finished item holds that never came as deltas. Some backends list a
// message or a call only in output_item.done, or only in response.completed.
func (d *respDecoder) wholeItem(it *respOutItem, index *int) []ir.Event {
	var out []ir.Event
	switch it.Type {
	case "message":
		if d.textOpen {
			return nil
		}
		for _, c := range it.Content {
			if text := firstNonEmpty(c.Text, c.Refusal); text != "" {
				d.sawText = true
				out = append(out, ir.Event{Kind: ir.EventText, Text: text})
			}
		}
	case "reasoning":
		if d.thoughtOpen {
			return nil
		}
		var text strings.Builder
		for _, s := range it.Summary {
			text.WriteString(s.Text)
		}
		for i := 0; text.Len() == 0 && i < len(it.Content); i++ {
			text.WriteString(it.Content[i].Text)
		}
		if text.Len() > 0 {
			d.sawThought = true
			out = append(out, ir.Event{Kind: ir.EventThought, Text: text.String()})
		}
	case "function_call", "custom_tool_call":
		out = d.wholeTool(it, index, firstNonEmpty(respArguments(it.Arguments), it.Input))
	case "local_shell_call":
		out = d.wholeTool(it, index, shellArgs(it.Action))
	case "tool_search_call":
		if it.Execution == "client" { // else the upstream searched its own tools
			out = d.wholeTool(it, index, respArguments(it.Arguments))
		}
	case "web_search_call", "openrouter:web_search", "tool_search_output":
		// The upstream's own search is progress, not an answer.
	default:
		out = append(out, ir.Event{Kind: ir.EventOpaque})
	}
	return out
}

// wholeTool gives a finished call: all of it, or the end of one that was streamed.
func (d *respDecoder) wholeTool(it *respOutItem, index *int, args string) []ir.Event {
	st := d.toolFor(it.ID, index, it.CallID)
	var out []ir.Event
	if st == nil {
		st, out = d.openTool(it, index)
	}
	return append(out, d.closeTool(st, args)...)
}

// respArguments reads arguments sent as a JSON string or, on tool_search_call, as an object.
func respArguments(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// shellArgs is a local shell action as function arguments: the action without its constant type.
func shellArgs(action json.RawMessage) string {
	args := ir.ParseArgs(string(action))
	delete(args, "type")
	raw, _ := json.Marshal(args)
	return string(raw)
}

// openTool starts a call. Calls are given one at a time: one that overlaps an open call waits.
func (d *respDecoder) openTool(it *respOutItem, index *int) (*respToolItem, []ir.Event) {
	st := &respToolItem{callID: firstNonEmpty(it.CallID, it.ID)}
	if st.callID == "" {
		st.callID = ir.NewID("call_")
	}
	switch it.Type {
	case "custom_tool_call":
		st.name, st.client = ir.NamespacedTool(ir.ToolCustom, it.Namespace, it.Name)
		st.argsBuf.WriteString(ir.CustomArgsOpen)
	case "local_shell_call":
		st.name, st.client.Type = ir.ToolLocalShell, ir.ToolLocalShell
	case "tool_search_call":
		st.name, st.client.Type = ir.ToolSearch, ir.ToolSearch
	default:
		st.name, st.client = ir.NamespacedTool("", it.Namespace, it.Name)
	}
	if it.ID != "" {
		d.tools["id:"+it.ID] = st
	}
	if key := "call:" + it.CallID; it.CallID != "" && d.tools[key] == nil {
		d.tools[key] = st
	}
	if index != nil {
		d.tools["index:"+strconv.Itoa(*index)] = st
	}
	d.hasToolCall = true
	d.waiting = append(d.waiting, st)
	if d.active == nil {
		return st, d.promoteWaiting()
	}
	return st, nil
}

// toolArgs adds a piece of a call's arguments, or of a custom call's plain input.
func (d *respDecoder) toolArgs(st *respToolItem, piece string) []ir.Event {
	if piece == "" || st.done {
		return nil
	}
	st.gotArgs = true
	if st.client.Type == ir.ToolCustom {
		piece = ir.EscapeJSON(piece)
	}
	st.argsBuf.WriteString(piece)
	if st.started {
		return st.drainArgs()
	}
	return nil
}

// closeTool ends a call; whole is its complete arguments or input, used when none were streamed.
func (d *respDecoder) closeTool(st *respToolItem, whole string) []ir.Event {
	if st.done {
		return nil
	}
	var out []ir.Event
	if !st.gotArgs {
		out = d.toolArgs(st, whole)
	}
	st.done = true
	if st.client.Type == ir.ToolCustom {
		st.argsBuf.WriteString(ir.CustomArgsClose)
	}
	if !st.started {
		return out // emitted when its turn comes
	}
	out = append(append(out, st.drainArgs()...), st.doneEvent())
	d.active = nil
	return append(out, d.promoteWaiting()...)
}

func (st *respToolItem) drainArgs() []ir.Event {
	if st.argsBuf.Len() == 0 {
		return nil
	}
	args := st.argsBuf.String()
	st.argsBuf.Reset()
	return []ir.Event{{Kind: ir.EventToolCallDelta, CallID: st.callID, Args: args}}
}

func (st *respToolItem) doneEvent() ir.Event {
	return ir.Event{Kind: ir.EventToolCallDone, CallID: st.callID, Name: st.name, Client: st.client}
}

// promoteWaiting starts the next waiting calls until one of them is still open.
func (d *respDecoder) promoteWaiting() []ir.Event {
	var out []ir.Event
	for len(d.waiting) > 0 && d.active == nil {
		st := d.waiting[0]
		d.waiting = d.waiting[1:]
		st.started = true
		out = append(out, ir.Event{Kind: ir.EventToolCallStart, CallID: st.callID, Name: st.name, Client: st.client})
		out = append(out, st.drainArgs()...)
		if st.done {
			out = append(out, st.doneEvent())
		} else {
			d.active = st
		}
	}
	return out
}

// flushPendingTools ends every call still open when the stream is over.
func (d *respDecoder) flushPendingTools() []ir.Event {
	var out []ir.Event
	for d.active != nil {
		out = append(out, d.closeTool(d.active, "")...)
	}
	return out
}

func parseRespUsage(u *respUsage) ir.Usage {
	if u == nil {
		return ir.Usage{}
	}
	out := ir.Usage{
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
	}
	if u.InputTokensDetails != nil {
		out.CacheReadTokens = u.InputTokensDetails.CachedTokens
	}
	if u.OutputTokensDetails != nil {
		out.ReasoningTokens = u.OutputTokensDetails.ReasoningTokens
	}
	return out
}
