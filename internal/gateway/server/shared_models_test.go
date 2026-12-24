package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// Choosing the backend of a shared model covers every name of it, and conversations follow at once.
func TestChooseBackendOfSharedModel(t *testing.T) {
	_, g := setupTestServer(t, &mockUpstreamBehavior{})
	if err := g.AutoMigrate(&models.ModelTag{}); err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer upstream.Close()
	backend := func(id, model string) *provider.Provider {
		return &provider.Provider{ID: id, Enabled: true, NoKey: true, StaticModels: []string{model}, Endpoints: provider.Endpoints{OpenAIChat: upstream.URL}}
	}
	s := New(provider.NewRegistryWithProviders(upstream.Client(), backend("a", "z-ai/glm-5.3-flash"), backend("b", "GLM-5.3-Flash")), g, nil)
	h := nameRouter(s)
	send := func(session, model string) string {
		return sessionCall(s, session, strings.Replace(plainBody, `"m"`, `"`+model+`"`, 1)).Header().Get("X-Nexus-Provider")
	}
	if p := send("", "GLM-5.3-Flash"); p != "a" {
		t.Fatalf("before any choice: %q", p)
	}
	s.observeRouting("conv", "GLM-5.3-Flash", "a", ir.Usage{CacheReadTokens: 4000})

	// Any name opens the same document.
	etag := nameCall(t, h, "GET", "/z-ai%2Fglm-5.3-flash", "", "", 200).Header().Get("ETag")
	nameCall(t, h, "PUT", "/glm-5.3-flash", etag, `{"strategy":"failover","discovery":"auto","members":[{"provider":"b","model":"GLM-5.3-Flash"}],"excludes":[]}`, 200)
	for _, model := range []string{"glm-5.3-flash", "z-ai/glm-5.3-flash", "GLM-5.3-Flash"} {
		if p := send("", model); p != "b" {
			t.Fatalf("%s went to %q", model, p)
		}
	}
	if p := send("conv", "GLM-5.3-Flash"); p != "b" {
		t.Fatalf("a running conversation stayed on %q", p)
	}

	var list struct{ Names []nameSummary }
	if err := json.Unmarshal(nameCall(t, h, "GET", "?view=multi", "", "", 200).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Names) != 1 || list.Names[0].Name != "glm-5.3-flash" || list.Names[0].Preferred.Provider != "b" || len(list.Names[0].Spellings) != 2 {
		t.Fatalf("%+v", list.Names)
	}
	// A saved choice is an adjusted name, not an alias, whichever discovery mode it uses.
	for view, want := range map[string]int{"auto": 1, "aliases": 0} {
		if err := json.Unmarshal(nameCall(t, h, "GET", "?view="+view, "", "", 200).Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Names) != want {
			t.Fatalf("view=%s: %+v", view, list.Names)
		}
	}
	// The catalog tells the console which rows are the same model.
	rec := httptest.NewRecorder()
	s.HandleModelCatalog(rec, httptest.NewRequest("GET", "/api/gateway/model-catalog", nil))
	var catalog struct {
		Shared map[string]struct {
			Configured bool
			Targets    []struct{ Provider string }
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if got := catalog.Shared["glm-5.3-flash"]; !got.Configured || len(got.Targets) != 2 || got.Targets[0].Provider != "b" {
		t.Fatalf("%+v", catalog.Shared)
	}
	// Clients see one name, also with a key whose allowlist writes the model another way.
	listed, _, _ := s.collectModelsForCaller(t.Context(), false, &clientkey.Caller{Name: "k", AllowedModels: []string{"z-ai/glm-5.3-flash"}})
	if len(listed) != 1 || listed[0].ID != "glm-5.3-flash" || listed[0].Provider != "b" {
		t.Fatalf("%+v", listed)
	}
}
