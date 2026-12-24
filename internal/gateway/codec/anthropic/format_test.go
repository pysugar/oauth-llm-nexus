package anthropic

import (
	"encoding/json"
	"testing"
)

func TestClaudeSchema(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{ // want "" = no form Claude accepts
		"order and closed objects": {
			`{"$schema":"x","type":"object","properties":{"zeta":{"type":"string"},"alpha":{"type":"integer"}},"required":["zeta"]}`,
			`{"type":"object","properties":{"zeta":{"type":"string"},"alpha":{"type":"integer"}},"required":["zeta"],"additionalProperties":false}`},
		"constraints become text": {
			`{"type":"integer","description":"Age","minimum":0,"maximum":150}`,
			`{"type":"integer","description":"Age (minimum: 0, maximum: 150)"}`},
		"array bounds": {
			`{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":3}`,
			`{"type":"array","items":{"type":"string"},"minItems":1,"description":"(maxItems: 3)"}`},
		"oneOf beside a type": {
			`{"type":"object","oneOf":[{"type":"string"},{"type":"null"}]}`, ``},
		"oneOf": {
			`{"oneOf":[{"type":"string"},{"type":"null"}]}`, `{"anyOf":[{"type":"string"},{"type":"null"}]}`},
		"Gemini spelling": {
			`{"type":"STRING","nullable":true}`, `{"anyOf":[{"type":"string"},{"type":"null"}]}`},
		"references": {
			`{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}},"$defs":{"A":{"type":"string"}}}`,
			`{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}},"$defs":{"A":{"type":"string"}},"additionalProperties":false}`},
		"recursion":     {`{"$ref":"#/$defs/A","$defs":{"A":{"type":"object","properties":{"next":{"$ref":"#/$defs/A"}}}}}`, ``},
		"free keys":     {`{"type":"object","additionalProperties":{"type":"string"}}`, ``},
		"no properties": {`{"type":"object"}`, ``},
		"any value":     {`{"type":"object","properties":{"a":{}}}`, ``},
		"not an object": {`true`, ``},
		"empty":         {``, ``},
	} {
		got, ok := claudeSchema(json.RawMessage(c.in))
		if ok != (c.want != "") || ok && string(got) != c.want {
			t.Errorf("%s: got %v %s", name, ok, got)
		}
	}
}
