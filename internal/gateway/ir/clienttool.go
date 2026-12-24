package ir

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Tool types a client can declare that upstreams know only as function tools.
const (
	ToolCustom     = "custom"      // free-form text input (Codex apply_patch)
	ToolLocalShell = "local_shell" // OpenAI's built-in shell, run by the client
	ToolSearch     = "tool_search" // Codex's search over its deferred tools, run by the client
)

// ClientTool is how the client itself types and names a tool whose upstream form differs. The zero
// value is a plain function that goes by the same name on both sides.
type ClientTool struct {
	Type      string // "", ToolCustom, ToolLocalShell or ToolSearch
	Namespace string
	Name      string // the client's own name when the upstream one had to change
}

// NameOr returns the client's name for the tool, or the upstream name when they are the same.
func (c ClientTool) NameOr(upstream string) string {
	if c.Name != "" {
		return c.Name
	}
	return upstream
}

// plainNamespace groups Codex's own functions; Codex reads it as no namespace at all.
const plainNamespace = "functions"

const maxToolName = 64

// FlatToolName is the single name a namespaced tool goes by upstream: namespace__name. A name
// the APIs would refuse is cut and made unique by a hash, so the same tool always gets the same name.
func FlatToolName(namespace, name string) string {
	if namespace == "" || namespace == plainNamespace {
		return name
	}
	flat := namespace + "__" + name
	clean := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, flat)
	if clean == flat && len(flat) <= maxToolName {
		return flat
	}
	sum := sha256.Sum256([]byte(namespace + "\x00" + name))
	return clean[:min(len(clean), maxToolName-9)] + "_" + hex.EncodeToString(sum[:4])
}

// NamespacedTool returns the upstream name and client identity of a tool in a namespace.
func NamespacedTool(typ, namespace, name string) (string, ClientTool) {
	flat := FlatToolName(namespace, name)
	ref := ClientTool{Type: typ}
	if namespace != "" && namespace != plainNamespace {
		ref.Namespace, ref.Name = namespace, name
	}
	return flat, ref
}

var customToolSchema = json.RawMessage(`{"type":"object","properties":{"input":{"type":"string","description":"The complete input of the tool, exactly as the tool should receive it."}},"required":["input"],"additionalProperties":false}`)

// CustomFormat is the input format of a custom tool: free text, or text bound by a grammar.
type CustomFormat struct {
	Type       string `json:"type"`
	Syntax     string `json:"syntax,omitempty"`
	Definition string `json:"definition,omitempty"`
}

// NewCustomTool declares a free-form tool as a function taking its whole input as one string. The
// grammar can only be described there; Native keeps the declaration for upstreams that enforce it.
func NewCustomTool(namespace, name, description string, format *CustomFormat) Tool {
	flat, ref := NamespacedTool(ToolCustom, namespace, name)
	native := map[string]any{"type": ToolCustom, "name": flat}
	if description != "" {
		native["description"] = description
	}
	if format != nil && format.Type != "" {
		native["format"] = format
	}
	if format != nil && format.Definition != "" {
		description = strings.TrimSpace(description + "\n\nThe input must follow this " +
			strings.TrimSpace(format.Syntax+" grammar") + ":\n" + format.Definition)
	}
	raw, _ := json.Marshal(native)
	return Tool{Name: flat, Description: description, Schema: customToolSchema, Client: ref, Native: raw}
}

// NewLocalShellTool declares OpenAI's built-in local shell as a function.
func NewLocalShellTool() Tool {
	return Tool{
		Name:        ToolLocalShell,
		Description: "Runs a command on the user's machine and returns its output.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"command":{"type":"array","items":{"type":"string"},"description":"The program and its arguments."},` +
			`"working_directory":{"type":"string"},"timeout_ms":{"type":"integer"}},"required":["command"]}`),
		Client: ClientTool{Type: ToolLocalShell},
	}
}

// LocalShellArgs is a local shell action as function arguments: the action without its type.
func LocalShellArgs(action json.RawMessage) string {
	args := ParseArgs(string(action))
	delete(args, "type")
	raw, _ := json.Marshal(args)
	return string(raw)
}

// LocalShellAction is the reverse. Models often give the command as one shell line.
func LocalShellAction(args string) map[string]any {
	action := ParseArgs(args)
	action["type"] = "exec"
	if line, ok := action["command"].(string); ok {
		action["command"] = []string{"bash", "-lc", line}
	}
	return action
}

// AddTool adds t, or replaces the tool already declared under its name.
func (r *Request) AddTool(t Tool) {
	for i := range r.Tools {
		if r.Tools[i].Name == t.Name {
			r.Tools[i] = t
			return
		}
	}
	r.Tools = append(r.Tools, t)
}

// CustomArgsOpen and CustomArgsClose wrap a custom tool's input into function arguments.
const (
	CustomArgsOpen  = `{"input":"`
	CustomArgsClose = `"}`
)

// EscapeJSON returns s as the inside of a JSON string, leaving <, > and & readable.
func EscapeJSON(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	out := strings.TrimSuffix(b.String(), "\n")
	return out[1 : len(out)-1]
}

// CustomArgs is a custom tool's input as function arguments.
func CustomArgs(input string) string { return CustomArgsOpen + EscapeJSON(input) + CustomArgsClose }

// CustomInput reads a custom tool's input back out of function arguments. Models do not always keep
// to the declared shape: a bare string, another key or plain text is taken as the input itself.
func CustomInput(args string) string {
	var one map[string]json.RawMessage
	if json.Unmarshal([]byte(args), &one) == nil {
		val, ok := one["input"]
		if !ok && len(one) == 1 {
			for _, v := range one {
				val = v
			}
		}
		var s string
		if len(val) > 0 && json.Unmarshal(val, &s) == nil {
			return s
		}
		if ok {
			return string(val)
		}
		if len(one) == 0 {
			return ""
		}
		return args
	}
	var s string
	if json.Unmarshal([]byte(args), &s) == nil {
		return s
	}
	var cut CustomInputReader // arguments cut short by the output limit
	if s = cut.Write(args); cut.reading {
		return s
	}
	return args
}

// CustomInputReader gives a custom tool's input piece by piece while its arguments stream in.
type CustomInputReader struct {
	args    strings.Builder
	given   int // bytes of the input returned so far
	pending string
	reading bool // inside the input string
	closed  bool
}

// rawControls escapes line breaks and tabs that models write bare inside a JSON string.
var rawControls = strings.NewReplacer("\n", `\n`, "\r", `\r`, "\t", `\t`)

// Write takes the next piece of the arguments and returns the input text it completes.
func (c *CustomInputReader) Write(delta string) string {
	c.args.WriteString(delta)
	out := c.read(delta)
	c.given += len(out)
	return out
}

// Close returns the input Write did not give: all of it when the arguments had an unexpected shape.
func (c *CustomInputReader) Close() string {
	if input := CustomInput(c.args.String()); len(input) > c.given {
		return input[c.given:]
	}
	return ""
}

func (c *CustomInputReader) read(delta string) string {
	if c.closed {
		return ""
	}
	c.pending += delta
	if !c.reading {
		rest := c.pending
		for _, tok := range []string{"{", `"input"`, ":", `"`} {
			var ok bool
			if rest, ok = strings.CutPrefix(strings.TrimLeft(rest, " \t\r\n"), tok); !ok {
				return ""
			}
		}
		c.reading, c.pending = true, rest
	}
	end := 0
scan:
	for end < len(c.pending) {
		switch c.pending[end] {
		case '"':
			c.closed = true
			break scan
		case '\\':
			n := escapeLen(c.pending[end:])
			if n == 0 {
				break scan
			}
			end += n
		default:
			end++
		}
	}
	var out string
	_ = json.Unmarshal([]byte(`"`+rawControls.Replace(c.pending[:end])+`"`), &out)
	c.pending = c.pending[end:]
	return out
}

// escapeLen is the length of the JSON escape s starts with, or 0 when it is still incomplete. A high
// surrogate counts only together with the low one after it.
func escapeLen(s string) int {
	if len(s) < 2 {
		return 0
	}
	if s[1] != 'u' {
		return 2
	}
	if len(s) < 6 {
		return 0
	}
	if h := strings.ToLower(s[2:4]); h < "d8" || h > "db" {
		return 6
	}
	switch low := s[6:]; {
	case len(low) >= 6 && strings.HasPrefix(low, `\u`):
		return 12
	case strings.HasPrefix(low, `\u`), strings.HasPrefix(`\u`, low):
		return 0
	default:
		return 6
	}
}
