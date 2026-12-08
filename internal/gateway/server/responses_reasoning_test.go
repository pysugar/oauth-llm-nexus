package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const rejectedReasoningMessage = "The encrypted content gAAA...yQE= could not be verified. Reason: Encrypted content could not be decrypted or parsed."

const openClawResponsesHistory = `{
	"model":"m","stream":true,"store":false,"reasoning":{"summary":"auto"},
	"include":["reasoning.encrypted_content"],"metadata":{"fixture":"retained"},
	"tools":[{"type":"function","name":"read_fixture","parameters":{"type":"object"}}],
	"input":[
		{"role":"user","content":"Remember the fixture value."},
		{"type":"reasoning","summary":[],"encrypted_content":"gAAA-expired-fixture-yQE="},
		{"type":"reasoning","id":"rs_valid","summary":[],"encrypted_content":"gAAA-valid-fixture-YfA="},
		{"type":"function_call","call_id":"call_fixture","name":"read_fixture","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_fixture","output":"fixture value"},
		{"role":"assistant","content":[{"type":"output_text","text":"I read it."}]},
		{"role":"user","content":"What was the value?"}
	]
}`

func TestResponsesReasoningReplayRequiresReplayableAndUnambiguousHistory(t *testing.T) {
	for _, field := range []string{
		`"store":true,`,
		`"store":false,"previous_response_id":"resp_fixture",`,
		`"store":false,"conversation":"conv_fixture",`,
	} {
		body := strings.Replace(openClawResponsesHistory, `"store":false,`, field, 1)
		if parseResponsesReasoningInput([]byte(body)) != nil {
			t.Errorf("unexpected replay for %s", field)
		}
	}
	for _, itemType := range []string{"compaction", "context_compaction", "item_reference"} {
		body := strings.Replace(openClawResponsesHistory, `"input":[`, `"input":[{"type":"`+itemType+`"},`, 1)
		if parseResponsesReasoningInput([]byte(body)) != nil {
			t.Errorf("unexpected replay for %s item", itemType)
		}
	}
	body := parseResponsesReasoningInput([]byte(openClawResponsesHistory))
	if body == nil {
		t.Fatal("failed to parse fixture history")
	}
	for _, ge := range []*ir.GatewayError{
		ir.NewError(400, invalidEncryptedContent, "Encrypted content could not be decrypted or parsed."),
		ir.NewError(400, invalidEncryptedContent, "The encrypted content for item rs_unrecognized could not be verified."),
		ir.NewError(400, "invalid_request_error", "Invalid value for reasoning.effort."),
	} {
		if _, ok := body.rejectedIndex(ge, nil); ok {
			t.Errorf("unexpected replay for %q", ge.Message)
		}
	}
}

func TestResponsesRejectsOnlyOneSealedReasoningItem(t *testing.T) {
	for _, wire := range []string{"http-400", "sse-before-output", "sse-after-output"} {
		t.Run(wire, func(t *testing.T) {
			mock := &respMock{}
			srv := setupResponsesServer(t, mock)
			var requests []struct {
				key, path string
				body      map[string]any
			}
			srv.Registry.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				var body map[string]any
				if err := json.Unmarshal(raw, &body); err != nil {
					return nil, err
				}
				requests = append(requests, struct {
					key, path string
					body      map[string]any
				}{r.Header.Get("Authorization"), r.URL.Path, body})
				r.Body = io.NopCloser(strings.NewReader(string(raw)))
				if !strings.Contains(string(raw), "gAAA-expired-fixture-yQE=") {
					return mock.roundTrip(r)
				}
				rec := httptest.NewRecorder()
				if wire == "http-400" {
					rec.WriteHeader(http.StatusBadRequest)
					io.WriteString(rec, `{"error":{"code":"invalid_encrypted_content","message":"`+rejectedReasoningMessage+`"}}`)
				} else {
					rec.Header().Set("Content-Type", "text/event-stream")
					io.WriteString(rec, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_abandoned\"}}\n\n")
					if wire == "sse-after-output" {
						io.WriteString(rec, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"partial reply\"}\n\n")
					}
					io.WriteString(rec, "event: response.failed\ndata: "+`{"type":"response.failed","response":{"error":{"code":"invalid_encrypted_content","message":"`+rejectedReasoningMessage+`"}}}`+"\n\n")
				}
				resp := rec.Result()
				resp.Request = r
				return resp, nil
			})
			call := func(callerID uint, session string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(openClawResponsesHistory))
				r.Header.Set("X-Nexus-Provider", "oa")
				r.Header.Set("X-Nexus-Session", session)
				r = r.WithContext(clientkey.WithCaller(r.Context(), &clientkey.Caller{ID: callerID, Name: "fixture-client"}))
				rec := httptest.NewRecorder()
				srv.HandleOpenAIResponses(rec, r)
				return rec
			}
			first := call(1, "fixture-session")
			if wire == "sse-after-output" {
				if first.Code != http.StatusOK || len(requests) != 1 || !strings.Contains(first.Body.String(), "partial reply") ||
					!strings.Contains(first.Body.String(), invalidEncryptedContent) || strings.Contains(first.Body.String(), "response.completed") {
					t.Fatalf("committed stream must report its error without retry: %d, %d attempts, %s", first.Code, len(requests), first.Body)
				}
				return
			}
			if first.Code != http.StatusOK || len(requests) != 2 || !strings.Contains(first.Body.String(), "response.completed") ||
				strings.Contains(first.Body.String(), "resp_abandoned") || strings.Contains(first.Body.String(), invalidEncryptedContent) {
				t.Fatalf("expected one clean recovered response: %d, %d attempts, %s", first.Code, len(requests), first.Body)
			}
			if requests[0].key == "" || requests[0].key != requests[1].key || requests[1].path != "/v1/responses" {
				t.Fatal("expected to replay on the same key and Responses endpoint")
			}
			original := requests[0].body
			input := original["input"].([]any)
			original["input"] = append(append([]any(nil), input[:1]...), input[2:]...)
			if !reflect.DeepEqual(original, requests[1].body) {
				t.Fatal("retry changed fields other than the rejected reasoning item")
			}
			if rec := call(1, "fixture-session"); rec.Code != http.StatusOK || len(requests) != 3 {
				t.Fatalf("same conversation sent a known rejected item again: %d, %d attempts", rec.Code, len(requests))
			}
			if rec := call(2, "fixture-session"); rec.Code != http.StatusOK || len(requests) != 5 {
				t.Fatalf("another caller reused the rejection: %d, %d attempts", rec.Code, len(requests))
			}
			if rec := call(1, "other-fixture-session"); rec.Code != http.StatusOK || len(requests) != 7 {
				t.Fatalf("another conversation reused the rejection: %d, %d attempts", rec.Code, len(requests))
			}
		})
	}
}
