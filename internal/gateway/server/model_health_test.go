package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestBackendWithoutTheModelIsTriedLast(t *testing.T) {
	missing := `{"error":{"message":"Function 'f-1': Not found for account 'a-1'"}}`
	alphaStatus, alphaBody := 404, missing
	var hosts []string
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		status, body := 200, `{"data":[{"id":"shared"}]}`
		if req.Method == http.MethodPost {
			hosts = append(hosts, req.URL.Host)
			body = `{"id":"c","object":"chat.completion","model":"shared","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}]}`
			if req.URL.Host == "alpha.test" && alphaStatus != 200 {
				status, body = alphaStatus, alphaBody
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	var ps []*provider.Provider
	for _, id := range []string{"alpha", "beta"} {
		ps = append(ps, &provider.Provider{ID: id, Enabled: true, NoKey: true, StaticModels: []string{"shared"}, Native: []ir.Protocol{ir.ProtoOpenAIChat},
			Prefer: ir.ProtoOpenAIChat, Endpoints: provider.Endpoints{OpenAIChat: "http://" + id + ".test/v1"}})
	}
	srv := New(provider.NewRegistryWithProviders(client, ps...), nil, nil)
	ask := func(want int, tried ...string) {
		t.Helper()
		hosts = nil
		rec := httptest.NewRecorder()
		srv.HandleOpenAIChat(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"shared","messages":[{"role":"user","content":"hi"}]}`)))
		if rec.Code != want || !slices.Equal(hosts, tried) {
			t.Fatalf("got %d from %v, want %d from %v: %s", rec.Code, hosts, want, tried, rec.Body)
		}
	}
	refresh := func() {
		t.Helper()
		rec := httptest.NewRecorder()
		router := chi.NewRouter()
		router.Post("/{id}/refresh", srv.HandleRefreshProvider)
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/alpha/refresh", nil))
	}

	ask(200, "alpha.test", "beta.test") // found out
	ask(200, "beta.test")               // and remembered

	// It stays the last resort: with the other one gone it is still asked.
	srv.Cooldown.MarkFailure("beta", 429, "slow down")
	alphaStatus = 200
	ask(200, "alpha.test")
	srv.Cooldown.Clear("beta")
	ask(200, "alpha.test") // an answer restores its place

	alphaStatus = 404
	ask(200, "alpha.test", "beta.test")
	refresh()
	ask(200, "alpha.test", "beta.test") // so does reading its model list again

	// A 404 about something else says nothing about the model.
	refresh()
	alphaBody = `{"error":{"message":"Item with id 'rs_1' not found."}}`
	ask(200, "alpha.test", "beta.test")
	ask(200, "alpha.test", "beta.test")
}
