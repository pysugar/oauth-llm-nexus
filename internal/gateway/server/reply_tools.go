package server

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

// toolCallDecoder makes the tool calls of a translated reply ones the client can run:
//   - a call without a name is dropped, and a reply left with no call no longer ends as one;
//   - the second of two calls sharing an id gets an id of its own (clients key results by id). The
//     suffix stays in the history: without it the two results would be one again;
//   - a call to a tool that had to be sent as a plain function gets the client's type and name back.
type toolCallDecoder struct {
	codec.StreamDecoder
	clients  map[string]ir.ClientTool // by upstream name
	seen     map[string]int           // calls per upstream id
	id       string                   // the open call's id for the client
	upID     string                   // and the upstream's
	dropping bool                     // the open call has no name
	calls    int
}

func newToolCallDecoder(dec codec.StreamDecoder, tools []ir.Tool) *toolCallDecoder {
	d := &toolCallDecoder{StreamDecoder: dec, clients: make(map[string]ir.ClientTool), seen: make(map[string]int)}
	for _, t := range tools {
		if t.Client != (ir.ClientTool{}) {
			d.clients[t.Name] = t.Client
		}
	}
	return d
}

func (d *toolCallDecoder) DecodeFrame(f sse.Event) ([]ir.Event, bool, *ir.GatewayError) {
	evs, done, ge := d.StreamDecoder.DecodeFrame(f)
	return d.normalize(evs), done, ge
}

func (d *toolCallDecoder) Flush() []ir.Event { return d.normalize(d.StreamDecoder.Flush()) }

func (d *toolCallDecoder) normalize(evs []ir.Event) []ir.Event {
	out := evs[:0]
	for _, ev := range evs {
		switch ev.Kind {
		case ir.EventToolCallStart:
			if d.dropping = ev.Name == ""; d.dropping {
				continue
			}
			d.calls++
			d.upID, d.id = ev.CallID, ev.CallID
			if n := d.seen[ev.CallID]; n > 0 {
				sum := sha256.Sum256([]byte(ev.CallID + "\x00" + strconv.Itoa(n)))
				d.id = ev.CallID + "_dup" + hex.EncodeToString(sum[:4])
			}
			d.seen[ev.CallID]++
			ev.CallID = d.id
			if ev.Client == (ir.ClientTool{}) {
				ev.Client = d.clients[ev.Name]
			}
		case ir.EventToolCallDelta, ir.EventToolCallDone:
			if d.dropping {
				continue
			}
			if ev.CallID == d.upID {
				ev.CallID = d.id
			}
		case ir.EventFinish:
			// The reason must agree with the calls: clients drop calls that end with "stop", and wait
			// for ones that never came after "tool_calls".
			switch {
			case d.calls == 0 && ev.FinishReason == ir.FinishToolCalls:
				ev.FinishReason = ir.FinishStop
			case d.calls > 0 && ev.FinishReason == ir.FinishStop:
				ev.FinishReason = ir.FinishToolCalls
			}
		}
		out = append(out, ev)
	}
	return out
}
