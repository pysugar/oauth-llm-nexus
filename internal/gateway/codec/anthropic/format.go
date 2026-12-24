package anthropic

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// applyFormat asks for JSON output. Claude 4.5 and later enforce a schema (output_config.format);
// other models, and schemas outside what Claude accepts, get the request in the system prompt.
func applyFormat(out *anthOutRequest, req *ir.Request) {
	f := req.Format
	if f == nil || f.Type != "json_schema" && f.Type != "json_object" {
		return
	}
	if f.Type == "json_schema" && isClaudeModel(out.Model) {
		major, minor, ok := claudeVersion(out.Model)
		if ok && (major > 4 || major == 4 && minor >= 5) {
			if schema, ok := claudeSchema(f.Schema); ok {
				if out.OutputConfig == nil {
					out.OutputConfig = make(map[string]any)
				}
				out.OutputConfig["format"] = map[string]any{"type": "json_schema", "schema": schema}
				return
			}
		}
	}
	ask := "Reply with one valid JSON object only: no other text and no Markdown code fence."
	if len(f.Schema) > 0 {
		ask = "Reply with JSON only, following this JSON Schema: no other text and no Markdown code fence.\n" + string(f.Schema)
	}
	if sys, _ := out.System.(string); sys != "" {
		ask = sys + "\n\n" + ask
	}
	out.System = ask
	req.Rewrote("response_format", "asked for in the system prompt; the upstream does not enforce it")
}

var claudeStringFormats = map[string]bool{"date-time": true, "time": true, "date": true, "duration": true, "email": true,
	"hostname": true, "uri": true, "ipv4": true, "ipv6": true, "uuid": true}

// schemaFields is a JSON object with its keys in the order they were written: Claude writes its answer
// in the order of the schema's properties, so "reasoning" must stay ahead of "answer".
type schemaFields []schemaField

type schemaField struct {
	name  string
	value json.RawMessage
}

func (f *schemaFields) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return errors.New("not an object")
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return err
		}
		field := schemaField{name: name.(string)}
		if err := dec.Decode(&field.value); err != nil {
			return err
		}
		*f = append(*f, field)
	}
	return nil
}

func (f schemaFields) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, field := range f {
		if i > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(field.name)
		b.Write(name)
		b.WriteByte(':')
		b.Write(field.value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (f schemaFields) get(name string) json.RawMessage {
	for _, field := range f {
		if field.name == name {
			return field.value
		}
	}
	return nil
}

func (f *schemaFields) set(name string, v any) {
	raw, ok := v.(json.RawMessage)
	if !ok {
		raw, _ = json.Marshal(v)
	}
	for i := range *f {
		if (*f)[i].name == name {
			(*f)[i].value = raw
			return
		}
	}
	*f = append(*f, schemaField{name, raw})
}

func (f schemaFields) without(name string) schemaFields {
	return slices.DeleteFunc(f, func(field schemaField) bool { return field.name == name })
}

// claudeSchema rewrites a JSON Schema into the subset Claude compiles. Constraints outside it move
// into the description. ok is false when the schema has no such form: maps with free keys, values of
// any type, recursion.
func claudeSchema(raw json.RawMessage) (json.RawMessage, bool) {
	var root any
	if json.Unmarshal(raw, &root) != nil {
		return nil, false
	}
	defs := make(map[string]any)
	if top, ok := root.(map[string]any); ok {
		for _, key := range []string{"$defs", "definitions"} {
			group, _ := top[key].(map[string]any)
			for name, d := range group {
				defs["#/"+key+"/"+name] = d
			}
		}
	}
	for ref, d := range defs {
		if refersTo(d, ref, defs, map[string]bool{}) {
			return nil, false
		}
	}
	return claudeSchemaNode(raw)
}

// refersTo reports whether node leads to target through references.
func refersTo(node any, target string, defs map[string]any, seen map[string]bool) bool {
	switch x := node.(type) {
	case map[string]any:
		if ref, ok := x["$ref"].(string); ok && !seen[ref] {
			seen[ref] = true
			if ref == target || refersTo(defs[ref], target, defs, seen) {
				return true
			}
		}
		for _, v := range x {
			if refersTo(v, target, defs, seen) {
				return true
			}
		}
	case []any:
		for _, v := range x {
			if refersTo(v, target, defs, seen) {
				return true
			}
		}
	}
	return false
}

func claudeSchemaNode(raw json.RawMessage) (json.RawMessage, bool) {
	var node, out schemaFields
	if json.Unmarshal(raw, &node) != nil {
		return nil, false
	}
	var moved []string
	nullable := false
	for _, field := range node {
		keep := true
		switch name, value := field.name, field.value; name {
		case "title", "description", "const", "default", "required", "minLength", "maxLength":
			out.set(name, value)
		case "$schema", "$id", "$comment", "additionalProperties":
			// The first three say nothing about the value; the last is read below.
		case "nullable":
			nullable = string(value) == "true"
		case "$ref":
			if !strings.HasPrefix(string(value), `"#/`) {
				return nil, false
			}
			out.set(name, value)
		case "type":
			out.set(name, json.RawMessage(bytes.ToLower(value))) // Gemini's responseSchema has capitals
		case "enum":
			if bytes.ContainsAny(value[1:], "{[") {
				var list []any
				_ = json.Unmarshal(value, &list)
				for _, e := range list {
					switch e.(type) {
					case map[string]any, []any:
						return nil, false
					}
				}
			}
			out.set(name, value)
		case "format":
			var format string
			_ = json.Unmarshal(value, &format)
			if keep = claudeStringFormats[format]; keep {
				out.set(name, value)
			}
		case "pattern":
			var p string
			_ = json.Unmarshal(value, &p)
			if keep = !strings.Contains(p, "(?") && !strings.Contains(p, `\b`) && !strings.Contains(p, `\B`); keep {
				out.set(name, value)
			}
		case "minItems":
			if keep = string(value) == "0" || string(value) == "1"; keep {
				out.set(name, value)
			}
		case "items":
			item, ok := claudeSchemaNode(value)
			if !ok {
				return nil, false
			}
			out.set(name, item)
		case "anyOf", "oneOf", "allOf":
			var branches []json.RawMessage
			_ = json.Unmarshal(value, &branches)
			for i, b := range branches {
				clean, ok := claudeSchemaNode(b)
				if !ok || name == "allOf" && len(branches) > 1 && bytes.Contains(clean, []byte(`"$ref"`)) {
					return nil, false
				}
				branches[i] = clean
			}
			if name == "oneOf" {
				name = "anyOf"
			}
			out.set(name, branches)
		case "properties", "$defs", "definitions":
			var group schemaFields
			if json.Unmarshal(value, &group) != nil {
				return nil, false
			}
			for i := range group {
				clean, ok := claudeSchemaNode(group[i].value)
				if !ok {
					return nil, false
				}
				group[i].value = clean
			}
			out.set(name, group)
		default:
			keep = false
		}
		if !keep {
			moved = append(moved, field.name+": "+string(field.value))
		}
	}

	typ := string(out.get("type"))
	if out.get("properties") != nil || strings.Contains(typ, `"object"`) {
		// Claude returns only listed keys, so an object whose keys are free cannot be described.
		extra := string(node.get("additionalProperties"))
		listed := len(out.get("properties")) > len("{}")
		if strings.HasPrefix(extra, "{") || !listed && extra != "false" {
			return nil, false
		}
		out.set("additionalProperties", false)
	}
	if out.get("anyOf") != nil {
		out = out.without("type") // each branch has its own; Claude refuses it next to anyOf
		if out.get("properties") != nil || out.get("allOf") != nil || out.get("enum") != nil || out.get("$ref") != nil {
			return nil, false
		}
	}
	described := false
	for _, name := range []string{"type", "enum", "const", "anyOf", "allOf", "$ref"} {
		described = described || out.get(name) != nil
	}
	if !described || strings.Contains(typ, `"array"`) && out.get("items") == nil {
		return nil, false // a value of any type
	}
	if len(moved) > 0 {
		var desc string
		_ = json.Unmarshal(out.get("description"), &desc)
		out.set("description", strings.TrimSpace(desc+" ("+strings.Join(moved, ", ")+")"))
	}
	clean, err := json.Marshal(out)
	if nullable { // OpenAPI's spelling, as in Gemini's responseSchema
		clean = slices.Concat([]byte(`{"anyOf":[`), clean, []byte(`,{"type":"null"}]}`))
	}
	return clean, err == nil
}
