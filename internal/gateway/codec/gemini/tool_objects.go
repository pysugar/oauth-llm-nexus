package gemini

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

type objectPathStep struct {
	property string
	items    bool
}

type objectPath []objectPathStep

const objectTextHint = "A JSON object encoded as a JSON string. Do not use Markdown."

// Gemini can flatten values inside unconstrained tool objects even with parametersJsonSchema.
// Ask for the whole object as text at those positions so it survives as one value.
// The root of a Gemini function declaration must itself be an object.
func toolObjectSchema(raw json.RawMessage) (map[string]any, []objectPath) {
	root := ir.ParseArgs(string(raw))
	if root["type"] != "object" {
		return nil, nil
	}
	if freeToolObject(root) {
		return root, nil
	}
	var paths []objectPath
	markToolObjects(root, nil, &paths)
	if len(paths) == 0 {
		return nil, nil
	}
	return root, paths
}

func freeToolObject(node map[string]any) bool {
	if node["type"] != "object" {
		return false
	}
	if value, hasProps := node["properties"]; hasProps {
		if props, ok := value.(map[string]any); !ok || len(props) > 0 {
			return false
		}
	}
	if more, ok := node["additionalProperties"]; ok && more != true {
		return false
	}
	for _, key := range []string{"$ref", "allOf", "anyOf", "oneOf", "enum", "const", "not", "if",
		"patternProperties", "propertyNames", "required", "minProperties", "maxProperties", "unevaluatedProperties"} {
		if _, constrained := node[key]; constrained {
			return false
		}
	}
	return true
}

func markToolObjects(node map[string]any, path objectPath, paths *[]objectPath) {
	if len(path) > 0 && freeToolObject(node) {
		description, _ := node["description"].(string)
		clear(node)
		node["type"] = "string"
		node["description"] = strings.TrimSpace(description + " " + objectTextHint)
		*paths = append(*paths, slices.Clone(path))
		return
	}
	properties, _ := node["properties"].(map[string]any)
	for name, property := range properties {
		if child, ok := property.(map[string]any); ok {
			markToolObjects(child, append(path, objectPathStep{property: name}), paths)
		}
	}
	if child, ok := node["items"].(map[string]any); ok {
		markToolObjects(child, append(path, objectPathStep{items: true}), paths)
	}
}

func mapToolObjectFields(args map[string]any, paths []objectPath, transform func(any) (any, bool)) bool {
	changed := false
	for _, path := range paths {
		_, updated := mapToolObject(args, path, transform)
		changed = changed || updated
	}
	return changed
}

func mapToolObject(value any, path objectPath, transform func(any) (any, bool)) (any, bool) {
	if len(path) == 0 {
		return transform(value)
	}
	step := path[0]
	if step.items {
		items, _ := value.([]any)
		changed := false
		for index, item := range items {
			converted, updated := mapToolObject(item, path[1:], transform)
			items[index] = converted
			changed = changed || updated
		}
		return value, changed
	}
	obj, _ := value.(map[string]any)
	if child, ok := obj[step.property]; ok {
		converted, changed := mapToolObject(child, path[1:], transform)
		obj[step.property] = converted
		return value, changed
	}
	return value, false
}

func encodeToolObject(value any) (any, bool) {
	if object, ok := value.(map[string]any); ok {
		if raw, err := json.Marshal(object); err == nil {
			return string(raw), true
		}
	}
	return value, false
}

func decodeToolObject(value any) (any, bool) {
	if raw, ok := value.(string); ok {
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "{") && json.Valid([]byte(raw)) {
			return ir.ParseArgs(raw), true
		}
	}
	return value, false
}
