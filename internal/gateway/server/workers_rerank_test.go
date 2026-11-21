package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

func TestWorkersAIRerankThroughAlias(t *testing.T) {
	t.Setenv("CF_ACCOUNT_ID", "0123456789abcdef0123456789abcdef")
	t.Setenv("CF_API_TOKEN", "test-workers-token")
	file := filepath.Join(t.TempDir(), "providers.yaml")
	if err := os.WriteFile(file, []byte("providers:\n  - id: cf-test\n    preset: cloudflare\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEXUS_PROVIDERS_FILE", file)
	t.Setenv("NEXUS_OPENAI_COMPAT_PROVIDERS_FILE", "")
	reg, err := provider.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&models.Account{}, &models.ModelRoute{}, &models.ModelPolicy{}, &models.Config{}); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&models.ModelRoute{ClientModel: "pkm-rerank-cloudflare", TargetProvider: "cf-test", TargetModel: provider.WorkersReranker, IsActive: true}).Error; err != nil {
		t.Fatal(err)
	}
	db.RefreshModelRouteCache(gdb)
	srv := New(reg, gdb, nil)
	good := `{"success":true,"result":{"response":[{"id":1,"score":0.98}],"meta":{"cost_metric_name_1":"input_tokens","cost_metric_value_1":36,"neurons":0.01017}}}`
	reply := good
	calls := 0
	reg.HTTPClient().Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer test-workers-token" {
			t.Fatal("incorrect authorization")
		}
		rec := httptest.NewRecorder()
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models/search"):
			io.WriteString(rec, `{"success":true,"result":[{"source":1,"name":"@cf/baai/bge-reranker-base","task":{"name":"Text Classification"},"properties":[]}]}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/ai/run/"+provider.WorkersReranker):
			calls++
			var wire struct {
				Query    string
				Contexts []workersContext
				TopK     int `json:"top_k"`
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil || json.Unmarshal(raw, &wire) != nil || wire.Query != "capital?" || wire.TopK != 1 ||
				!slices.Equal(wire.Contexts, []workersContext{{Text: "Sun"}, {Text: "Paris"}}) || strings.Contains(string(raw), "metadata") {
				t.Fatal("incorrect native rerank payload")
			}
			io.WriteString(rec, reply)
		default:
			t.Fatalf("unexpected upstream operation %s", r.Method)
		}
		return rec.Result(), nil
	})
	post := func(fn http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("X-Nexus-Provider", "cf-test")
		w := httptest.NewRecorder()
		fn(w, r)
		return w
	}
	raw := `{"model":"pkm-rerank-cloudflare","query":"capital?","documents":["Sun",{"text":"Paris","metadata":{"source":"sample"}}],"top_n":1,"return_documents":true}`
	w := post(srv.HandleRerank, "/v1/rerank", raw)
	if w.Code != 200 || w.Header().Get("X-Nexus-Route") != "translated:workers-ai" || w.Header().Get("X-Nexus-Upstream-Model") != provider.WorkersReranker {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var decoded struct {
		Results []rankedDocument
		Usage   struct {
			Neurons float64
			Tokens  int `json:"total_tokens"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil || len(decoded.Results) != 1 || decoded.Results[0].Index != 1 ||
		decoded.Results[0].Score != 0.98 || !strings.Contains(string(decoded.Results[0].Document), "sample") || decoded.Usage.Tokens != 36 || decoded.Usage.Neurons != 0.01017 {
		t.Fatalf("unexpected response %s", w.Body)
	}
	if snap := srv.Metrics.ProviderSnapshot("cf-test"); snap == nil || snap.InputTokens != 36 {
		t.Fatal("missing upstream token usage")
	}
	for _, bad := range []string{strings.Replace(raw, `"top_n":1`, `"top_k":2,"top_n":1`, 1), strings.Replace(raw, `"Sun"`, `{}`, 1),
		strings.Replace(raw, "pkm-rerank-cloudflare", "@cf/other/unlisted", 1)} {
		if got := post(srv.HandleRerank, "/v1/rerank", bad); got.Code != 400 {
			t.Fatalf("bad input accepted: %d", got.Code)
		}
	}
	if got := post(srv.HandleOpenAIChat, "/v1/chat/completions", `{"model":"openai/external","messages":[{"role":"user","content":"hi"}]}`); got.Code != 400 {
		t.Fatalf("external model status %d", got.Code)
	}
	if got := post(srv.HandleOpenAIEmbeddings, "/v1/embeddings", `{"model":"@cf/baai/bge-reranker-base","input":"abc"}`); got.Code != 400 {
		t.Fatalf("wrong operation status %d", got.Code)
	}
	if calls != 1 {
		t.Fatal("blocked requests reached inference")
	}
	for _, bad := range []string{`{"success":false}`, strings.Replace(good, `"id":1`, `"id":8`, 1), strings.Replace(good, `"score":0.98`, `"score":null`, 1)} {
		reply = bad
		if got := post(srv.HandleRerank, "/v1/rerank", raw); got.Code != 502 {
			t.Fatalf("invalid upstream response accepted: %d", got.Code)
		}
	}
}
