package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/router"
)

func TestFamilyEffortOnUpstreamWire(t *testing.T) {
	srv, database := setupTestServer(t, &mockUpstreamBehavior{})
	if err := db.CreateModelRoute(database, &models.ModelRoute{ClientModel: "notes", TargetProvider: "openai", TargetModel: "gpt-6.1-terra", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	httpClient := srv.Registry.HTTPClient()
	next := httpClient.Transport
	httpClient.Transport = rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPost {
			data, err := io.ReadAll(req.Body)
			if err != nil || json.Unmarshal(data, &sent) != nil {
				t.Fatal("invalid upstream body")
			}
			req.Body.Close()
			req.Body = io.NopCloser(bytes.NewReader(data))
		}
		return next.RoundTrip(req)
	})
	r := chi.NewRouter()
	r.Post("/chat", srv.HandleOpenAIChat)
	r.Post("/responses", srv.HandleOpenAIResponses)
	r.Post("/messages", srv.HandleAnthropicMessages)
	r.Post("/v1beta/models/*", srv.HandleGeminiModels)
	for _, tc := range []struct{ path, body, want string }{
		{"/chat", `{"model":"notes","messages":[{"role":"user","content":"hi"}]}`, "medium"},
		{"/responses", `{"model":"notes","input":"hi","reasoning":{"summary":"auto"}}`, "medium"},
		{"/chat", `{"model":"gpt-6-luna","reasoning_effort":"low","messages":[{"role":"user","content":"hi"}]}`, "low"},
		{"/messages", `{"model":"notes","max_tokens":512,"messages":[{"role":"user","content":"hi"}]}`, "medium"},
		{"/messages", `{"model":"notes","thinking":{"type":"disabled"},"max_tokens":512,"messages":[{"role":"user","content":"hi"}]}`, "none"},
		{"/v1beta/models/notes:generateContent", `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, "medium"},
		{"/v1beta/models/notes:generateContent", `{"contents":[{"parts":[{"text":"hi"}]}],"generationConfig":{"thinkingConfig":{"thinkingLevel":"HIGH"}}}`, "high"},
		{"/chat", `{"model":"gpt-6-luna","messages":[{"role":"user","content":"hi"}]}`, "xhigh"},
		{"/chat", `{"model":"gpt-6.2-sol","messages":[{"role":"user","content":"hi"}]}`, "high"},
		{"/chat", `{"model":"gpt-6.2-astra-2026-11-12","messages":[{"role":"user","content":"hi"}]}`, "xhigh"},
	} {
		sent = nil
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("X-Nexus-Provider", "openai")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", tc.path, rec.Code, rec.Body)
		}
		got := sent["reasoning_effort"]
		if tc.path == "/responses" {
			reasoning := sent["reasoning"].(map[string]any)
			got = reasoning["effort"]
			if reasoning["summary"] != "auto" {
				t.Fatal("lost native Responses summary")
			}
		}
		if got != tc.want {
			t.Fatalf("%s: upstream effort %v, want %s", tc.body, got, tc.want)
		}
	}
	for _, cand := range []router.Candidate{
		{Provider: &provider.Provider{ID: "gemini"}, UpstreamModel: "gemini-4-hydrogen"},
		{Provider: &provider.Provider{ID: "other"}, UpstreamModel: "gpt-6.1-terra"},
		{Provider: &provider.Provider{ID: "openai"}, UpstreamModel: "gpt-image-2.6-flare"},
		{Provider: &provider.Provider{ID: "openai"}, UpstreamModel: "x-gpt-6.1-terra"},
	} {
		body := []byte(`{"temperature":0.3}`)
		got, err := srv.applyFamilyEffort(ir.ProtoOpenAIChat, body, cand)
		if err != nil || !bytes.Equal(got, body) {
			t.Errorf("unexpected effort for %s/%s", cand.Provider.ID, cand.UpstreamModel)
		}
	}
}

func TestFamilyEffortSettings(t *testing.T) {
	srv, database := setupTestServer(t, &mockUpstreamBehavior{})
	r := chi.NewRouter()
	r.Get("/effort", srv.HandleGetFamilyEfforts)
	r.Put("/effort/{family}", srv.HandlePutFamilyEffort)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/effort", nil))
	var view struct{ Families []familyEffortView }
	if json.Unmarshal(rec.Body.Bytes(), &view) != nil || len(view.Families) != 4 {
		t.Fatal("missing initial settings", rec.Body)
	}
	for _, tc := range []struct {
		family, value string
		status        int
	}{
		{"terra", "high", 200}, {"luna", "max", 200}, {"astra", "upstream", 200},
		{"terra", "invalid", 400}, {"sol", "none", 400}, {"unknown", "medium", 404},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("PUT", "/effort/"+tc.family, strings.NewReader(`{"effort":"`+tc.value+`"}`)))
		if rec.Code != tc.status {
			t.Fatalf("%s=%s: %d", tc.family, tc.value, rec.Code)
		}
	}
	for _, server := range []*Server{srv, New(srv.Registry, database, nil)} {
		for family, want := range map[string]string{"luna": "max", "terra": "high", "sol": "high", "astra": "upstream"} {
			if got := server.familyEffort(family); got != want {
				t.Fatalf("%s: got %s, want %s", family, got, want)
			}
		}
	}
}
