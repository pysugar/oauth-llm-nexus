package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/modelmeta"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

func TestChatModelDirectoryUsesCallerPolicyAndPinnedTarget(t *testing.T) {
	client := &http.Client{Transport: rtFunc(func(_ *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		_, _ = w.WriteString(`{"data":[
			{"id":"shared","type":"chat","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]}},
			{"id":"vector","type":"embedding"},
			{"id":"image-only","type":"chat","architecture":{"input_modalities":["image"],"output_modalities":["text"]}},
			{"id":"opaque"}
		]}`)
		return w.Result(), nil
	})}
	first := &provider.Provider{ID: "first", Enabled: true, NoKey: true, IncludeNonChat: true, Endpoints: provider.Endpoints{OpenAIChat: "http://first/v1"}}
	second := &provider.Provider{ID: "second", Enabled: true, NoKey: true, IncludeNonChat: true, Endpoints: provider.Endpoints{OpenAIChat: "http://second/v1"}}
	reg := provider.NewRegistryWithProviders(client, first, second)
	db.SetProviderRegistry(reg)
	t.Cleanup(func() { db.SetProviderRegistry(nil) })
	database, err := db.InitDB(filepath.Join(t.TempDir(), "chat-models.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []models.ModelRoute{
		{ClientModel: "shared", TargetProvider: "second", TargetModel: "shared", Priority: 0, IsActive: true},
		{ClientModel: "shared", TargetProvider: "first", TargetModel: "shared", Priority: 1, IsActive: true},
		{ClientModel: "wrong-target", TargetProvider: "first", TargetModel: "vector", Priority: 0, IsActive: true},
		{ClientModel: "wrong-target", TargetProvider: "second", TargetModel: "shared", Priority: 1, IsActive: true},
	} {
		if err := routingtest.Member(database, &row); err != nil {
			t.Fatal(err)
		}
	}
	for _, alias := range []string{"shared", "wrong-target"} {
		if err := routingtest.Policy(database, alias, models.StrategyPinned); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(reg, database, nil)
	warmCatalog(t, srv)
	list := func(query string, caller *clientkey.Caller) []chatDirectoryModel {
		t.Helper()
		w := httptest.NewRecorder()
		r := withCaller(httptest.NewRequest(http.MethodGet, "/v1/models/chat"+query, nil), caller)
		r.Header.Set("X-Nexus-Provider", "first")
		srv.HandleChatModelsList(w, r)
		var response struct {
			Capability string
			Data       []chatDirectoryModel
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Capability != "text-chat" {
			t.Fatal(w.Code, w.Body.String())
		}
		return response.Data
	}
	rows := list("", nil)
	if len(rows) != 1 || rows[0].ID != "shared" || rows[0].Provider != "second" || rows[0].Strategy != models.StrategyPinned {
		t.Fatalf("expected the sole, pinned text-chat row, got %+v", rows)
	}
	if rows := list("?id=shared", &clientkey.Caller{AllowedProviders: []string{"first"}}); len(rows) != 0 {
		t.Fatalf("a pinned alias is unavailable when the caller cannot use its primary: %+v", rows)
	}
	if rows := list("?id=shared", &clientkey.Caller{AllowedModels: []string{"some-other-model"}}); len(rows) != 0 {
		t.Fatalf("model allowlist was ignored: %+v", rows)
	}
}

func TestModelCatalogExactIdentityAndPersistentTagDeltas(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		w := httptest.NewRecorder()
		_, _ = w.WriteString(`{"data":[{"id":"org/shared","pipeline_tag":"text-ranking","architecture":{"input_modalities":["text"],"output_modalities":["text"]}},{"id":"vision-model","type":"chat","supported_parameters":["reasoning","tools"],"architecture":{"input_modalities":["text","image"],"output_modalities":["text"]}}]}`)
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
		if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "pkm-rerank-voyage", TargetProvider: id,
			TargetModel: "org/shared", Priority: i, IsActive: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := routingtest.Policy(database, "pkm-rerank-voyage", "pinned"); err != nil {
		t.Fatal(err)
	}
	if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "private-alias", TargetProvider: "first", TargetModel: "route-only", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if err := routingtest.Member(database, &models.ModelRoute{ClientModel: "pkm-astra", TargetProvider: "first", TargetModel: "vision-model", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	for _, prov := range reg.List() {
		if _, err := reg.Catalog().Refresh(t.Context(), prov); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(reg, database, nil)
	srv.Meta = modelmeta.New(modelmeta.Options{Disabled: true, Overrides: func(pid, m string) (modelmeta.Meta, bool) {
		if pid == "first" && m == "vision-model" {
			return modelmeta.Meta{HasPrice: true, Input: 1.25, Output: 10, Context: 400000, MaxOutput: 128000, Source: "override"}, true
		}
		return modelmeta.Meta{}, false
	}})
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
	vision := rows[catalogKey{p.ID, "vision-model"}]
	if len(vision.PKMAssignments) != 1 || vision.PKMAssignments[0].Selection != "manual_only" || len(vision.PKMTasks) != 0 ||
		!slices.Contains(vision.Uses, catalogUse{"caption_figure", "visual-reasoning"}) ||
		!slices.Contains(vision.Uses, catalogUse{"complex_analysis", "reasoning-capability"}) ||
		!slices.Equal(vision.Features, []string{"reasoning", "tool-use"}) {
		t.Fatalf("wrong workflow or uses for a reasoning vision model: %+v", vision)
	}
	// Context and price come from the same metadata that prices usage; rows without it carry none.
	if vision.Context != 400000 || vision.MaxOutput != 128000 || vision.Price == nil || *vision.Price != (catalogPrice{1.25, 10}) {
		t.Fatalf("missing context or price metadata: %+v", vision)
	}
	if rows[a].Price != nil || rows[a].Canonical == "" || rows[a].Canonical != rows[b].Canonical {
		t.Fatalf("the same model on two backends must share a canonical id and carry no invented price: %+v / %+v", rows[a], rows[b])
	}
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

func TestModelCatalogUseEvidence(t *testing.T) {
	official := &provider.Provider{ID: "renamed", Endpoints: provider.Endpoints{OpenAIChat: "https://api.openai.com/v1"}}
	mirror := &provider.Provider{ID: "openai", Preset: "openai", Endpoints: provider.Endpoints{OpenAIChat: "https://custom.invalid/v1"}}
	for _, tc := range []struct {
		label   string
		p       *provider.Provider
		info    provider.ModelInfo
		want    []string
		profile bool
	}{
		{"exact official model", official, provider.ModelInfo{ID: "gpt-6.2-astra", Kind: provider.Chat, Operations: []provider.ModelKind{provider.Chat}},
			[]string{"conversation", "complex_analysis", "caption_figure", "understand-images", "complex_code_review"}, true},
		{"name alone on a proxy", mirror, provider.ModelInfo{ID: "gpt-6.2-astra", Kind: provider.Chat, Operations: []provider.ModelKind{provider.Chat}},
			[]string{"conversation"}, false},
		{"text only as served", official, provider.ModelInfo{ID: "gpt-6.2-sol", Kind: provider.Chat, Operations: []provider.ModelKind{provider.Chat}, InputModalities: []string{"text"}},
			[]string{"conversation", "complex_analysis", "complex_code_review"}, true},
		{"reranker with classifier tag", mirror, provider.ModelInfo{Kind: provider.Rerank, Task: "text-classification", Operations: []provider.ModelKind{provider.Rerank}}, []string{"rank-passages"}, false},
		{"image embedding", mirror, provider.ModelInfo{Kind: provider.Embedding, InputModalities: []string{"image"}, Operations: []provider.ModelKind{provider.Embedding}}, []string{"vectorize"}, false},
		{"specific image captioner", mirror, provider.ModelInfo{Kind: provider.Other, Task: "image-to-text", Operations: []provider.ModelKind{provider.Other}}, []string{"image-to-text"}, false},
		{"image generation", mirror, provider.ModelInfo{Kind: provider.Image, OutputModalities: []string{"image"}, Operations: []provider.ModelKind{provider.Image}}, []string{"make-image"}, false},
		{"unknown", mirror, provider.ModelInfo{Kind: provider.Unknown}, nil, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			row := catalogModel{ModelInfo: tc.info}
			row.classifyUses(tc.p)
			var ids []string
			for _, u := range row.Uses {
				ids = append(ids, u.ID)
			}
			if !slices.Equal(ids, tc.want) || (row.ProfileURL != "") != tc.profile {
				t.Fatalf("uses %v, profile %q", row.Uses, row.ProfileURL)
			}
		})
	}
}
