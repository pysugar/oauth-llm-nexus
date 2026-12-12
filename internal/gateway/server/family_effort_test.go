package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestFamilyEffortOnUpstreamWire(t *testing.T) {
	srv, database := setupTestServer(t, &mockUpstreamBehavior{})
	if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "notes", TargetProvider: "openai", TargetModel: "gpt-6.1-terra", IsActive: true}); err != nil {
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
	for _, cand := range []routing.Candidate{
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

func TestSameBackendCandidatesInRoutingAndTester(t *testing.T) {
	srv, database := setupTestServer(t, &mockUpstreamBehavior{})
	const client = "translation"
	terra := models.ModelRoute{ClientModel: client, TargetProvider: "openai", TargetModel: "gpt-6.1-terra", IsActive: true}
	gemini := models.ModelRoute{ClientModel: client, TargetProvider: "gemini", TargetModel: "gemini-2.5-flash", Priority: 1, IsActive: true}
	for _, route := range []*models.ModelRoute{&terra, &gemini} {
		if err := routingtest.Member(database, route); err != nil {
			t.Fatal(err)
		}
	}

	r := chi.NewRouter()
	r.Get("/api/gateway/models/matrix", srv.HandleModelsMatrix)
	r.Get("/api/gateway/test/plan", srv.HandleGatewayTestPlan)
	r.Post("/api/gateway/test", srv.HandleGatewayTest)
	r.Post("/v1/chat/completions", srv.HandleOpenAIChat)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: HTTP %d: %s", method, path, rec.Code, rec.Body)
		}
		return rec
	}

	const luna = "gpt-6-luna"
	if err := routingtest.Member(database, &models.ModelRoute{ClientModel: client, TargetProvider: "openai", TargetModel: luna, Priority: -1, IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if err := routingtest.Policy(database, client, models.StrategyPinned); err != nil {
		t.Fatal(err)
	}
	view := viewOf(t, routingAdminRouter(srv), client)
	if view.ActiveProvider != "openai" || view.ActiveModel != luna || len(view.Candidates) != 3 ||
		view.Candidates[0].DefaultReasoningEffort != "xhigh" ||
		view.Candidates[1].ID != terra.ID || view.Candidates[1].DefaultReasoningEffort != "medium" ||
		view.Candidates[2].ID != gemini.ID || view.Candidates[2].DefaultReasoningEffort != "" {
		t.Fatalf("unexpected routing candidates: %+v", view)
	}
	var matrix struct{ Models []adminMatrixEntryDTO }
	rec := call(http.MethodGet, "/api/gateway/models/matrix?q="+client, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &matrix); err != nil {
		t.Fatal(err)
	}
	if len(matrix.Models) != 1 || matrix.Models[0].BackendCount != 2 || len(matrix.Models[0].Backends) != 3 ||
		matrix.Models[0].ActiveModel != luna {
		t.Fatalf("matrix lost a candidate or used the wrong primary: %+v", matrix)
	}

	rec = call(http.MethodGet, fmt.Sprintf("/api/gateway/test/plan?model=%s&provider=openai&candidate_id=%d", client, terra.ID), "")
	var plan modelTestPlan
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil || plan.UpstreamModel != terra.TargetModel {
		t.Fatalf("test plan did not select the requested candidate: %s", rec.Body)
	}
	rec = call(http.MethodPost, "/api/gateway/test", fmt.Sprintf(`{"model":%q,"provider":"openai","protocol":"openai-chat","candidate_id":%d}`, client, terra.ID))
	var result gatewayTestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || !result.OK || result.UpstreamModel != terra.TargetModel {
		t.Fatalf("test did not call the requested inactive candidate: %s", rec.Body)
	}
	chat := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"Translate the sentence."}]}`, client)
	rec = call(http.MethodPost, "/v1/chat/completions", chat)
	if got := rec.Header().Get("X-Nexus-Upstream-Model"); got != luna {
		t.Fatalf("Pinned request went to %q, want %q", got, luna)
	}
	cfg := srv.Compiler.Latest().Bindings(client)
	cfg.Members[0], cfg.Members[1] = cfg.Members[1], cfg.Members[0]
	rev, err := db.RoutingRevision(database, client)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceRoutingName(database, client, rev, &cfg); err != nil {
		t.Fatal(err)
	}
	rec = call(http.MethodPost, "/v1/chat/completions", chat)
	if got := rec.Header().Get("X-Nexus-Upstream-Model"); got != terra.TargetModel {
		t.Fatalf("Pinned request after promotion went to %q, want %q", got, terra.TargetModel)
	}
}

func TestCandidateReasoningScopesDefaultsAndPreservesRequestOverrides(t *testing.T) {
	srv, database := setupTestServer(t, &mockUpstreamBehavior{})
	translate := models.ModelRoute{ClientModel: "pkm-translate", TargetProvider: "openai", TargetModel: "gpt-6-luna", IsActive: true}
	fast := models.ModelRoute{ClientModel: "pkm-fast", TargetProvider: "openai", TargetModel: translate.TargetModel, IsActive: true}
	plain := models.ModelRoute{ClientModel: "plain", TargetProvider: "openai", TargetModel: "gpt-4o", IsActive: true}
	for _, route := range []*models.ModelRoute{&translate, &fast, &plain} {
		if err := routingtest.Member(database, route); err != nil {
			t.Fatal(err)
		}
	}
	var sent map[string]any
	client := srv.Registry.HTTPClient()
	original := client.Transport
	client.Transport = rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPost {
			data, err := io.ReadAll(req.Body)
			sent = nil
			if err != nil || json.Unmarshal(data, &sent) != nil {
				t.Fatal("invalid upstream body")
			}
			req.Body.Close()
			req.Body = io.NopCloser(bytes.NewReader(data))
		}
		return original.RoundTrip(req)
	})
	r := chi.NewRouter()
	r.Post("/chat", srv.HandleOpenAIChat)
	r.Post("/responses", srv.HandleOpenAIResponses)
	r.Post("/test", srv.HandleGatewayTest)
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, rec.Code, status, rec.Body)
		}
		return rec
	}
	update := func(effort string) {
		cfg := srv.Compiler.Latest().Bindings(translate.ClientModel)
		cfg.Members[0].ReasoningEffort = effort
		rev, err := db.RoutingRevision(database, translate.ClientModel)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.ReplaceRoutingName(database, translate.ClientModel, rev, &cfg); err != nil {
			t.Fatal(err)
		}
		translate = srv.Compiler.Latest().Bindings(translate.ClientModel).Members[0]
	}
	update("none")
	candidate := viewOf(t, routingAdminRouter(srv), translate.ClientModel).Candidates[0]
	if candidate.Reasoning == nil || candidate.DefaultReasoningEffort != "none" || candidate.Reasoning.InheritedEffort != "xhigh" {
		t.Fatalf("unexpected defaults: %+v", candidate)
	}
	for _, check := range []struct{ model, explicit, want string }{
		{"pkm-translate", "", "none"},
		{"openai/pkm-translate", "", "none"},
		{"pkm-translate", "low", "low"},
		{"pkm-fast", "", "xhigh"},
	} {
		body, err := json.Marshal(map[string]any{
			"model": check.model, "messages": []map[string]string{{"role": "user", "content": "Translate this"}},
			"reasoning_effort": check.explicit,
		})
		if err != nil {
			t.Fatal(err)
		}
		call(http.MethodPost, "/chat", string(body), http.StatusOK)
		if got := sent["reasoning_effort"]; got != check.want {
			t.Fatalf("%s with %q sent effort %v, want %s", check.model, check.explicit, got, check.want)
		}
	}
	call(http.MethodPost, "/responses", `{"model":"pkm-translate","input":"Translate","reasoning":{"summary":"auto"}}`, http.StatusOK)
	reasoning, ok := sent["reasoning"].(map[string]any)
	if !ok || reasoning["effort"] != "none" || reasoning["summary"] != "auto" {
		t.Fatalf("unexpected Responses reasoning: %v", sent["reasoning"])
	}
	call(http.MethodPost, "/test", fmt.Sprintf(`{"model":"pkm-translate","provider":"openai","protocol":"openai-chat","candidate_id":%d}`, translate.ID), http.StatusOK)
	if got := sent["reasoning_effort"]; got != "none" {
		t.Fatalf("candidate Test sent %v instead of its configured effort", got)
	}

	const translateChat = `{"model":"pkm-translate","messages":[{"role":"user","content":"Translate this"}]}`
	update("upstream")
	call(http.MethodPost, "/chat", translateChat, http.StatusOK)
	if _, exists := sent["reasoning_effort"]; exists {
		t.Fatalf("upstream default injected an effort: %v", sent["reasoning_effort"])
	}
	update("")
	call(http.MethodPost, "/chat", translateChat, http.StatusOK)
	if got := sent["reasoning_effort"]; got != "xhigh" {
		t.Fatalf("clearing the candidate override sent %v, want family default xhigh", got)
	}
}
