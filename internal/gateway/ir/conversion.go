package ir

import (
	"fmt"
	"slices"
	"strings"
)

// Conversion actions.
const (
	ConversionDropped   = "dropped"
	ConversionRewritten = "rewritten"
	// ConversionAdded marks a setting the gateway filled in or raised. It is not a loss, so it stays
	// out of the X-Nexus-Conversion count.
	ConversionAdded = "added"
)

// Conversion is one thing in a request that did not reach the upstream as the client wrote it.
// Bookkeeping fields (user, metadata, store) and reasoning another vendor sealed are not recorded.
type Conversion struct {
	Field  string `json:"field"`
	Action string `json:"action"`
	Reason string `json:"reason"`
	Value  string `json:"value,omitempty"` // what an added setting was set to
}

// Dropped records a part of the request the upstream never gets.
func (r *Request) Dropped(field, reason string) { r.convert(field, ConversionDropped, reason) }

// Rewrote records a part of the request that reaches the upstream in another form.
func (r *Request) Rewrote(field, reason string) { r.convert(field, ConversionRewritten, reason) }

func (r *Request) convert(field, action, reason string) {
	for _, c := range r.Conversion {
		if c.Field == field && c.Action == action {
			return
		}
	}
	r.Conversion = append(r.Conversion, Conversion{Field: field, Action: action, Reason: reason})
}

// ForAttempt is a copy of r one translation attempt may record its conversions on.
func (r *Request) ForAttempt() *Request {
	cp := *r
	cp.Conversion = slices.Clone(r.Conversion)
	return &cp
}

// ConversionSummary is the X-Nexus-Conversion value: the number of records, then the first few.
func (r *Request) ConversionSummary() string {
	const shown = 8
	var b strings.Builder
	fmt.Fprintf(&b, "%d", len(r.Conversion))
	for i, c := range r.Conversion {
		if i == shown {
			b.WriteString(", ...")
			break
		}
		sep := ", "
		if i == 0 {
			sep = "; "
		}
		b.WriteString(sep + c.Field + "=" + c.Action)
	}
	return b.String()
}
