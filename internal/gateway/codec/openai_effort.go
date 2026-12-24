package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// ApplyOpenAIFamilyEffort fills the missing effort in the final OpenAI wire format.
// In particular, Responses clients can send reasoning.summary or reasoning.mode on its own.
// filled says that fallback was used.
func ApplyOpenAIFamilyEffort(proto ir.Protocol, body []byte, fallback string) (out []byte, filled bool, err error) {
	root, err := scanTopLevel(body)
	if err != nil || root == nil {
		return body, false, err
	}
	original := body
	parent, fields, key := body, root, "reasoning_effort"
	if proto == ir.ProtoOpenAIResp {
		parent, key = []byte("{}"), "effort"
		if r, ok := root.ranges["reasoning"]; ok && !bytes.Equal(body[r[0]:r[1]], []byte("null")) {
			parent = body[r[0]:r[1]]
		}
		fields, err = scanTopLevel(parent)
		if err != nil || fields == nil {
			return nil, false, fmt.Errorf("reasoning must be an object")
		}
	}
	var effort string
	if r, ok := fields.ranges[key]; ok {
		if err := json.Unmarshal(parent[r[0]:r[1]], &effort); err != nil {
			return nil, false, err
		}
	}
	if effort == "" && fallback != "" {
		effort, filled = fallback, true
		value, _ := json.Marshal(effort)
		updated := fields.set(parent, key, value)
		if proto == ir.ProtoOpenAIResp {
			body = root.set(body, "reasoning", updated)
		} else {
			body = updated
		}
	}
	if effort == "" || effort == "none" {
		return body, filled, nil
	}

	// These options are incompatible with active reasoning on the named OpenAI families.
	// Re-encode the root only when removing an option, preserving cached prefixes otherwise.
	drop := []string{"temperature", "top_p", "top_logprobs", "logprobs"}
	changed := slices.ContainsFunc(drop, func(k string) bool { _, ok := root.ranges[k]; return ok })
	var include []string
	trimInclude := false
	if r, ok := root.ranges["include"]; ok && proto == ir.ProtoOpenAIResp {
		if err := json.Unmarshal(original[r[0]:r[1]], &include); err != nil {
			return nil, false, err
		}
		trimInclude = slices.Contains(include, "message.output_text.logprobs")
	}
	if !changed && !trimInclude {
		return body, filled, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, false, err
	}
	for _, k := range drop {
		delete(obj, k)
	}
	if trimInclude {
		include = slices.DeleteFunc(include, func(v string) bool { return v == "message.output_text.logprobs" })
		obj["include"], _ = json.Marshal(include)
	}
	out, err = json.Marshal(obj)
	return out, filled, err
}
