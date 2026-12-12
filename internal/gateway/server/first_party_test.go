package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
)

func TestFirstPartyChatEgress(t *testing.T) {
	srv, database := setupTestServer(t, &mockUpstreamBehavior{})
	p, _ := srv.Registry.Get("openai")
	p.Endpoints.OpenAIChat = "https://api.openai.com/v1"
	if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "notes", TargetProvider: "openai",
		TargetModel: "gpt-6.1-terra", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	redirect := false
	srv.Registry.HTTPClient().Transport = rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[]}`)), Header: http.Header{}}, nil
		}
		calls++
		if req.URL.String() != "https://api.openai.com/v1/chat/completions" {
			t.Fatal("unexpected upstream destination", req.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body["store"] != false || body["model"] != "gpt-6.1-terra" {
			t.Fatal("incorrect outgoing private chat")
		}
		rec := httptest.NewRecorder()
		if redirect {
			rec.Header().Set("Location", "https://mirror.invalid/v1/chat/completions")
			rec.WriteHeader(http.StatusTemporaryRedirect)
		} else {
			rec.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(rec, `{"id":"chatcmpl-test","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
		}
		return rec.Result(), nil
	})
	send := func(provider string, caller *clientkey.Caller) int {
		req := httptest.NewRequest("POST", "/v1/policies/openai-api/chat/completions", strings.NewReader(`{"model":"notes","store":true,"messages":[{"role":"user","content":"sample"}]}`))
		if provider != "" {
			req.Header.Set("X-Nexus-Provider", provider)
		}
		if caller != nil {
			req = withCaller(req, caller)
		}
		rec := httptest.NewRecorder()
		srv.HandleFirstPartyOpenAIChat(rec, req)
		return rec.Code
	}
	if code := send("", nil); code != http.StatusOK || calls != 1 {
		t.Fatalf("official API got %d, calls %d", code, calls)
	}
	if code := send("amd", nil); code != http.StatusForbidden || calls != 1 {
		t.Fatalf("provider override got %d, calls %d", code, calls)
	}
	if code := send("", &clientkey.Caller{AllowedProviders: []string{"amd"}}); code != http.StatusForbidden || calls != 1 {
		t.Fatalf("caller restriction got %d, calls %d", code, calls)
	}
	redirect = true
	if code := send("", nil); code == http.StatusOK || calls != 2 {
		t.Fatalf("redirect got %d, calls %d", code, calls)
	}
	p.Endpoints.OpenAIChat = "https://mirror.invalid/v1"
	if code := send("", nil); code != http.StatusForbidden || calls != 2 {
		t.Fatalf("changed base URL got %d, calls %d", code, calls)
	}
}
