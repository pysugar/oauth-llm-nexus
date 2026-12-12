package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestGeminiFreeFormToolLoop(t *testing.T) {
	const model = "gemini-3-flash-preview"
	const object = `{"boundary":{"strategy":"strict"},"ids":[9007199254740993,false,null],"workspace":{"root":"notes"}}`
	const arguments = `{"calls":[{"arguments":` + object + `}],"note":"{\"keep\":true}"}`
	encoded, _ := json.Marshal(object)
	wireArguments := `{"calls":[{"arguments":` + string(encoded) + `}],"note":"{\"keep\":true}"}`
	const openSchema = `{"type":"object","properties":{"calls":{"type":"array","items":{"type":"object","properties":{"arguments":{"type":"object","additionalProperties":true}}}},"note":{"type":"string"}}}`
	const wireSchema = `{"type":"object","properties":{"calls":{"type":"array","items":{"type":"object","properties":{"arguments":{"type":"string","description":"A JSON object encoded as a JSON string. Do not use Markdown."}}}},"note":{"type":"string"}}}`
	const closedSchema = `{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}`
	const toolData = `[{"type":"function","function":{"name":"relay","parameters":` + openSchema + `}},{"type":"function","function":{"name":"weather","parameters":` + closedSchema + `}}]`
	type functionCall struct {
		ID       string
		Function struct{ Arguments string }
	}

	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%v", stream), func(t *testing.T) {
			srv, _ := setupTestServer(t, &mockUpstreamBehavior{})
			gem, _ := srv.Registry.Get("gemini")
			gem.Endpoints.Gemini = "https://generativelanguage.googleapis.com/v1beta"
			var requests int
			srv.Registry.HTTPClient().Transport = rtFunc(func(req *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				if req.Method == http.MethodGet {
					w.WriteString(`{"models":[{"name":"models/` + model + `"}]}`)
					return w.Result(), nil
				}
				requests++
				if req.URL.Host != "generativelanguage.googleapis.com" || !strings.HasSuffix(req.URL.Path, ":streamGenerateContent") {
					t.Fatalf("unexpected upstream %s", req.URL)
				}
				var raw struct {
					Tools []struct {
						Declarations []map[string]json.RawMessage `json:"functionDeclarations"`
					}
					Contents []struct {
						Parts []struct {
							Call     *struct{ Args json.RawMessage } `json:"functionCall"`
							Response json.RawMessage                 `json:"functionResponse"`
						}
					}
				}
				if err := json.NewDecoder(req.Body).Decode(&raw); err != nil {
					t.Fatal(err)
				}
				decl := raw.Tools[0].Declarations
				assertSameGeminiJSON(t, string(decl[0]["parametersJsonSchema"]), wireSchema)
				if decl[0]["parameters"] != nil || decl[1]["parametersJsonSchema"] != nil {
					t.Fatalf("wrong schema format: %+v", decl)
				}
				assertSameGeminiJSON(t, string(decl[1]["parameters"]), closedSchema)
				w.Header().Set("Content-Type", "text/event-stream")
				if requests == 1 {
					w.WriteString("data: " + `{"responseId":"gem_1","candidates":[{"index":0,"finishReason":"STOP","content":{"role":"model","parts":[{"functionCall":{"id":"call_relay","name":"relay","args":` + wireArguments + `}}]}}]}` + "\n\n")
				} else {
					assertSameGeminiJSON(t, string(raw.Contents[1].Parts[0].Call.Args), wireArguments)
					if !bytes.Contains(raw.Contents[2].Parts[0].Response, []byte(`"relay"`)) {
						t.Fatal("tool result lost its function name")
					}
					w.WriteString("data: " + `{"responseId":"gem_2","candidates":[{"index":0,"finishReason":"STOP","content":{"role":"model","parts":[{"text":"received result"}]}}]}` + "\n\n")
				}
				return w.Result(), nil
			})
			send := func(messages any) string {
				t.Helper()
				body, _ := json.Marshal(map[string]any{"model": model, "messages": messages, "stream": stream,
					"tools": json.RawMessage(toolData)})
				req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
				req.Header.Set("X-Nexus-Provider", "gemini")
				rec := httptest.NewRecorder()
				srv.HandleOpenAIChat(rec, req)
				if rec.Code != 200 || rec.Header().Get("X-Nexus-Route") != "translated:gemini" {
					t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
				}
				return rec.Body.String()
			}
			messages := []map[string]any{{"role": "user", "content": "Call relay."}}
			reply := send(messages)
			var call functionCall
			for _, raw := range strings.Split(reply, "\n") {
				body := strings.TrimPrefix(raw, "data: ")
				if body == "" || body == "[DONE]" {
					continue
				}
				var envelope struct {
					Choices []struct {
						Message struct {
							Calls []functionCall `json:"tool_calls"`
						}
						Delta struct {
							Calls []functionCall `json:"tool_calls"`
						}
					}
				}
				if err := json.Unmarshal([]byte(body), &envelope); err != nil {
					t.Fatal(err)
				}
				for _, choice := range envelope.Choices {
					for _, part := range append(choice.Message.Calls, choice.Delta.Calls...) {
						if part.ID != "" {
							call.ID = part.ID
						}
						call.Function.Arguments += part.Function.Arguments
					}
				}
			}
			if call.ID == "" {
				t.Fatal("missing translated tool call ID")
			}
			assertSameGeminiJSON(t, call.Function.Arguments, arguments)
			messages = append(messages,
				map[string]any{"role": "assistant", "tool_calls": []map[string]any{
					{"type": "function", "id": call.ID, "function": map[string]any{"name": "relay", "arguments": call.Function.Arguments}},
				}},
				map[string]any{"role": "tool", "tool_call_id": call.ID, "content": `{"ok":true}`})
			if reply := send(messages); !strings.Contains(reply, "received result") || requests != 2 {
				t.Fatal("missing answer to the tool result")
			}
		})
	}
}

func assertSameGeminiJSON(t *testing.T, got, want string) {
	t.Helper()
	parse := func(raw string) any {
		var out any
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&out); err != nil {
			t.Fatalf("invalid JSON %q: %v", raw, err)
		}
		return out
	}
	if !reflect.DeepEqual(parse(got), parse(want)) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestUnspecifiedGeminiEndpointKeepsParameters(t *testing.T) {
	req := &ir.Request{Model: "g", Tools: []ir.Tool{{Name: "open", Schema: json.RawMessage(`{"type":"object","properties":{"args":{"type":"object"}}}`)}}}
	p := &provider.Provider{Endpoints: provider.Endpoints{Gemini: "https://mirror.invalid/v1beta"}}
	payload, ge := buildUpstreamPayload(ir.ProtoOpenAIChat, ir.ProtoGemini, false, false, req, nil, routing.Candidate{Provider: p})
	if ge != nil || bytes.Contains(payload, []byte(`"parametersJsonSchema"`)) || !bytes.Contains(payload, []byte(`"parameters"`)) {
		t.Fatalf("unexpected schema for a custom endpoint: %s, %v", payload, ge)
	}
}
