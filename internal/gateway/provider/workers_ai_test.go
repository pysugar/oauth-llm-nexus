package provider

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

func TestWorkersAICatalogEligibility(t *testing.T) {
	const account = "0123456789abcdef0123456789abcdef"
	t.Setenv("CF_ACCOUNT_ID", "")
	t.Setenv("CF_API_TOKEN", "fixture")
	if materializeProvider(ProviderYAML{ID: "cloudflare"}).Available() {
		t.Fatal("missing account")
	}
	t.Setenv("CF_ACCOUNT_ID", "../other")
	if materializeProvider(ProviderYAML{ID: "cloudflare"}).Available() {
		t.Fatal("invalid account")
	}
	t.Setenv("CF_ACCOUNT_ID", account)
	p := materializeProvider(ProviderYAML{ID: "cloudflare", Models: []string{"unverified"}})
	if !p.Available() || len(p.StaticModels) != 0 || strings.Contains(p.BaseURL(), account) {
		t.Fatal("expected account-scoped access with live-only discovery")
	}
	pages := []string{}
	fail := false
	c := NewCatalog(mockClient(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" || r.URL.Query().Get("source") != "1" ||
			r.URL.Path != "/client/v4/accounts/"+account+"/ai/models/search" {
			t.Fatal("wrong catalog request")
		}
		if fail {
			w.WriteHeader(503)
			return
		}
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		rows := `[{"source":1,"name":"@cf/baai/bge-reranker-base","task":{"name":"Text Classification"},"created_at":"2025-02-01 01:02:03.123","properties":[]},
			{"source":1,"name":"@cf/a/paid","task":{"name":"Text Generation"},"properties":[{"property_id":"require_workers_paid","value":"true"}]},
			{"source":1,"name":"@cf/a/paid2","properties":[{"property_id":"require_workers_paid","value":true}]},
			{"source":2,"name":"@cf/a/outsourced","properties":[]},{"source":1,"name":"openai/gpt-external","properties":[]},
			{"source":1,"name":"@cf/a/missing-flags"},{"source":1,"name":"@cf/a/../b","properties":[]}]`
		if page == "2" {
			rows = `[{"source":1,"name":"@cf/a/vector","task":{"name":"Text Embeddings"},"properties":[]},
			{"source":1,"name":"@cf/a/dialog","task":{"name":"Text Generation"},"properties":[{"property_id":"require_workers_paid","value":false}]},
			{"source":1,"name":"@cf/a/draw","task":{"name":"Text-to-Image"},"properties":[{"property_id":"partner","value":"true"}]}]`
		}
		fmt.Fprintf(w, `{"success":true,"result":%s,"result_info":{"total_count":108}}`, rows)
	}))
	ctx := context.Background()
	if _, err := c.Refresh(ctx, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pages, []string{"1", "2"}) {
		t.Fatal(pages)
	}
	models, _, _ := c.ModelEntries(p)
	if len(models) != 4 || models[0].Kind != Chat || models[1].Kind != Embedding || models[2].Kind != Rerank ||
		!slices.Equal(models[2].TestProfiles, []string{"rerank"}) || models[2].ListedOn.Date != "2025-02-01" ||
		models[3].Kind != Image || len(models[3].TestProfiles) != 0 {
		t.Fatalf("unexpected eligible models: %+v", models)
	}
	for _, id := range []string{"@cf/a/paid", "@cf/a/paid2", "@cf/a/outsourced", "openai/gpt-external", "unverified", "@cf/a/missing-flags", WorkersReranker} {
		if ge := c.CheckWorkersModel(ctx, p, id, Chat); ge == nil {
			t.Fatalf("allowed chat on %s", id)
		}
	}
	if ge := c.CheckWorkersModel(ctx, p, WorkersReranker, Rerank); ge != nil {
		t.Fatal(ge)
	}
	if !strings.HasSuffix(p.EndpointFor(ir.ProtoOpenAIChat), "/accounts/"+account+"/ai/v1") {
		t.Fatal("incorrect inference path")
	}
	fail = true
	if _, err := c.Refresh(ctx, p); err == nil {
		t.Fatal("failed refresh accepted")
	}
	if ge := c.CheckWorkersModel(ctx, p, WorkersReranker, Rerank); ge == nil || ge.HTTPStatus != 503 {
		t.Fatal("stale eligibility accepted")
	}
}
