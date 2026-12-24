package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/modelmeta"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
	"gorm.io/gorm"
)

// checkServer has one Chat backend that lists llama-9 and llama-9-20260101. answer gives the reply to a
// request body: the message of a chat completion chunk.
func checkServer(t *testing.T, answer func(body string) string) *Server {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file:"+strings.ReplaceAll(t.Name(), "/", "_")+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{}, &models.ModelTag{}, &models.ModelCheck{}, &models.RequestLog{}); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if req.Method == http.MethodGet {
			_, _ = w.WriteString(`{"data":[{"id":"llama-9"},{"id":"llama-9-20260101"}]}`)
			return w.Result(), nil
		}
		sent, _ := io.ReadAll(req.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.WriteString(`data: {"id":"c","model":"llama-9","choices":[{"index":0,"delta":` + answer(string(sent)) + `}]}` + "\n\n" +
			`data: {"id":"c","model":"llama-9","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":100}}` + "\n\ndata: [DONE]\n\n")
		return w.Result(), nil
	})}
	p := &provider.Provider{ID: "alpha", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "http://alpha.test/v1"}, Native: []ir.Protocol{ir.ProtoOpenAIChat}}
	srv := New(provider.NewRegistryWithProviders(client, p), gdb, nil)
	srv.Meta = modelmeta.New(modelmeta.Options{Disabled: true, Overrides: func(string, string) (modelmeta.Meta, bool) {
		return modelmeta.Meta{HasPrice: true, Input: 1, Output: 10}, true
	}})
	srv.Monitor = monitor.NewProxyMonitor(gdb)
	srv.Monitor.SetEnabled(true)
	warmCatalog(t, srv)
	return srv
}

func tryModel(t *testing.T, srv *Server, req gatewayTestRequest, wantHTTP int) gatewayTestResponse {
	t.Helper()
	req.Model, req.Provider, req.Native = "llama-9", "alpha", true
	body, _ := json.Marshal(req)
	w := httptest.NewRecorder()
	srv.HandleGatewayTest(w, httptest.NewRequest("POST", "/api/gateway/test", bytes.NewReader(body)))
	var res gatewayTestResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != wantHTTP {
		t.Fatalf("%+v: HTTP %d %s", req, w.Code, w.Body.String())
	}
	return res
}

func TestModelCheckup(t *testing.T) {
	schemaOK := true
	srv := checkServer(t, func(body string) string {
		switch {
		case strings.Contains(body, `"type":"custom"`):
			return `{"tool_calls":[{"index":0,"id":"c3","type":"custom","custom":{"name":"write_note","input":"HELLO NEXUS"}}]}`
		case strings.Contains(body, `"write_note"`):
			return `{"tool_calls":[{"index":0,"id":"c2","type":"function","function":{"name":"write_note","arguments":"{\"input\":\"HELLO NEXUS\"}"}}]}`
		case strings.Contains(body, `"get_weather"`):
			return `{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"}}]}`
		case strings.Contains(body, "image/png;base64,"):
			return `{"content":"Red."}`
		case strings.Contains(body, "capital_city") && schemaOK:
			return `{"content":"{\"capital_city\":\"Tokyo\"}"}`
		}
		return `{"content":"OK"}`
	})
	run := func() map[string]models.ModelCheck {
		for _, c := range modelChecks {
			for _, proto := range chatProtocols {
				if !slices.Contains(c.Protocols, proto) {
					if res := tryModel(t, srv, gatewayTestRequest{Protocol: string(proto), Check: c.ID}, 422); res.Code != "not_applicable" {
						t.Errorf("%s over %s: %+v", c.ID, proto, res)
					}
					continue
				}
				tryModel(t, srv, gatewayTestRequest{Protocol: string(proto), Check: c.ID}, 200)
			}
		}
		w := httptest.NewRecorder()
		srv.HandleModelChecks(w, httptest.NewRequest("GET", "/api/gateway/model-checks", nil))
		var got struct {
			Capabilities []struct {
				ID        string
				Protocols []string
			}
			Checks []models.ModelCheck
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Capabilities) != 5 || len(got.Checks) != 18 {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		out := map[string]models.ModelCheck{}
		for _, c := range got.Checks {
			if c.Provider != "alpha" || c.Model != "llama-9" || c.RequestID == "" || c.CheckedAt == 0 {
				t.Errorf("%+v", c)
			}
			out[c.Capability+" "+c.Protocol] = c
		}
		return out
	}
	for name, c := range run() {
		if !c.OK || c.Status != 200 || c.Error != "" {
			t.Errorf("%s: %+v", name, c)
		}
		// Only a Responses client's custom tool has to be rewritten for this Chat backend.
		if (c.Converted > 0) != (name == "custom_tool openai-responses") {
			t.Errorf("%s: %d conversions", name, c.Converted)
		}
	}
	// The next checkup replaces the results.
	schemaOK = false
	for name, c := range run() {
		if c.OK == strings.HasPrefix(name, "schema ") || !c.OK && (c.Error == "" || c.Status != 200) {
			t.Errorf("second run, %s: %+v", name, c)
		}
	}
	tryModel(t, srv, gatewayTestRequest{Protocol: "openai-chat", Check: "nope"}, 400)
}

func TestTryModelSendsWhatWasAsked(t *testing.T) {
	var sent string
	srv := checkServer(t, func(body string) string { sent = body; return `{"content":"Hello"}` })
	const pixel = "iVBORw0KGgo="
	var last gatewayTestResponse
	for _, proto := range chatProtocols {
		last = tryModel(t, srv, gatewayTestRequest{Protocol: string(proto), Prompt: "PROMPT1", System: "SYSTEM1", Effort: "high",
			Image: "data:image/png;base64," + pixel, Tool: "function", Stream: true}, 200)
		for _, want := range []string{"PROMPT1", "SYSTEM1", pixel, `"get_weather"`, `"reasoning_effort":"high"`, `"model":"llama-9"`} {
			if !strings.Contains(sent, want) {
				t.Errorf("%s: no %s in %s", proto, want, sent)
			}
		}
		if r := last.Request; !last.OK || last.Text != "Hello" || r == nil || r.RequestID == "" || !r.Test || r.InputTokens != 1000 || r.OutputTokens != 100 ||
			r.Cost == nil || *r.Cost != 0.002 {
			t.Errorf("%s: %+v %+v", proto, last, r)
		}
	}
	tryModel(t, srv, gatewayTestRequest{Protocol: "openai-chat", Image: "https://x.test/a.png"}, 400)
	tryModel(t, srv, gatewayTestRequest{Protocol: "openai-chat", Tool: "search"}, 400)

	// A logged request is sent again as it was written, in its own protocol only.
	for deadline := time.Now().Add(time.Second); srv.Monitor.Get(last.Request.RequestID) == nil && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	sent = ""
	res := tryModel(t, srv, gatewayTestRequest{Protocol: "gemini", Replay: last.Request.RequestID}, 200)
	if !res.OK || !strings.HasSuffix(res.Path, ":streamGenerateContent") || !strings.Contains(sent, "PROMPT1") || !strings.Contains(sent, pixel) {
		t.Errorf("replay: %+v sent %s", res, sent)
	}
	for _, req := range []gatewayTestRequest{{Protocol: "anthropic", Replay: last.Request.RequestID}, {Protocol: "gemini", Replay: "req_none"}} {
		if res := tryModel(t, srv, req, 422); res.Code != "test_not_sent" || res.Error == "" {
			t.Errorf("%+v: %+v", req, res)
		}
	}
}

func TestCatalogMarksSnapshots(t *testing.T) {
	srv := checkServer(t, func(string) string { return `{}` })
	rows, _ := srv.catalogIndex()
	if a, b := rows[catalogKey{"alpha", "llama-9"}], rows[catalogKey{"alpha", "llama-9-20260101"}]; a.SnapshotOf != "" || b.SnapshotOf != "llama-9" {
		t.Fatalf("%q %q", a.SnapshotOf, b.SnapshotOf)
	}
}
