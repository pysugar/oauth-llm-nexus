package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestModelCatalogExactIdentityAndPersistentTagDeltas(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		w := httptest.NewRecorder()
		_, _ = w.WriteString(`{"data":[{"id":"org/shared","pipeline_tag":"text-ranking","architecture":{"input_modalities":["text"],"output_modalities":["text"]}}]}`)
		return w.Result(), nil
	})}
	p := &provider.Provider{ID: "first", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "http://first/v1"}}
	q := &provider.Provider{ID: "second", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIChat: "http://second/v1"},
		ModelCapabilities: map[string][]string{"org/shared": {"embedding"}}}
	reg := provider.NewRegistryWithProviders(client, p, q)
	db.SetProviderRegistry(reg)
	t.Cleanup(func() { db.SetProviderRegistry(nil) })
	path := filepath.Join(t.TempDir(), "catalog.db")
	database, err := db.InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{p.ID, q.ID} {
		if err := db.CreateModelRoute(database, &models.ModelRoute{ClientModel: "pkm-rerank-voyage", TargetProvider: id,
			TargetModel: "org/shared", Priority: i, IsActive: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetModelPolicy(database, "pkm-rerank-voyage", "pinned"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateModelRoute(database, &models.ModelRoute{ClientModel: "private-alias", TargetProvider: "first", TargetModel: "route-only", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	for _, prov := range reg.List() {
		if _, err := reg.Catalog().Refresh(t.Context(), prov); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(reg, database, nil)
	read := func() map[catalogKey]catalogModel {
		t.Helper()
		w := httptest.NewRecorder()
		srv.HandleModelCatalog(w, httptest.NewRequest("GET", "/api/gateway/model-catalog", nil))
		var result struct{ Models []catalogModel }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		rows := make(map[catalogKey]catalogModel)
		for _, r := range result.Models {
			rows[catalogKey{r.ProviderID, r.ID}] = r
		}
		return rows
	}
	a, b := catalogKey{p.ID, "org/shared"}, catalogKey{q.ID, "org/shared"}
	rows := read()
	if rows[a].Kind != provider.Rerank || rows[b].Kind != provider.Embedding || rows[b].Task != "" ||
		!slices.Contains(rows[a].PKMTasks, "rerank_cloud_passages") || len(rows[b].Aliases) != 0 ||
		!slices.Equal(rows[a].InputModalities, []string{"text"}) || rows[a].Task != "text-ranking" ||
		rows[catalogKey{p.ID, "route-only"}].Origin != "route" {
		t.Fatalf("wrong inventory: %+v", rows)
	}
	patch := func(want int, models []catalogKey, add, remove []string) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"models": models, "add": add, "remove": remove})
		w := httptest.NewRecorder()
		srv.HandleModelCatalogTags(w, httptest.NewRequest("PATCH", "/api/gateway/model-catalog/tags", strings.NewReader(string(raw))))
		if w.Code != want {
			t.Fatalf("HTTP %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	patch(200, []catalogKey{a, b}, []string{" RAG ", "rag", "知识 问答"}, nil)
	patch(200, []catalogKey{a}, []string{"RAG"}, nil)
	patch(200, []catalogKey{a}, nil, []string{"知识  问答"})
	patch(409, []catalogKey{a, {p.ID, "missing"}}, []string{"partial"}, nil)
	patch(400, []catalogKey{a}, []string{"Tag"}, []string{"TAG"})
	patch(400, []catalogKey{b}, []string{"bad\ntag"}, nil)
	if requests != 2 {
		t.Fatalf("catalog reads/tagging contacted an upstream: %d requests", requests)
	}
	sql, _ := database.DB()
	if err := sql.Close(); err != nil {
		t.Fatal(err)
	}
	database, err = db.InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	srv = New(reg, database, nil)
	if _, err := reg.Catalog().Refresh(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	rows = read()
	if !slices.Equal(rows[a].Tags, []string{"rag"}) || !slices.Equal(rows[b].Tags, []string{"rag", "知识 问答"}) {
		t.Fatalf("incorrect persisted tags after reopening and discovery: %v / %v", rows[a].Tags, rows[b].Tags)
	}
	sql, _ = database.DB()
	t.Cleanup(func() { _ = sql.Close() })
}
