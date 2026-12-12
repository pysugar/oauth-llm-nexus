package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
)

func TestGeminiNativeActionUsageAndCap(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	if err := g.AutoMigrate(&models.UsageRecord{}, &models.SpendCap{}); err != nil {
		t.Fatal(err)
	}
	s.EnableUsageLedger(0)
	defer s.Ledger.Close(context.Background())
	const content = `{"content":{"parts":[{"text":"hello"},{"text":"!"}]}}`
	const metadata = `{"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":8,"thoughtsTokenCount":2,"cachedContentTokenCount":3}}`
	calls := 0
	var response string
	s.Registry.HTTPClient().Transport = rtFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	call := func(action, body string, status int) models.UsageRecord {
		t.Helper()
		req := httptest.NewRequest("POST", "/v1beta/models/gemini-embedding-001:"+action, strings.NewReader(body))
		req = req.WithContext(clientkey.WithCaller(req.Context(), &clientkey.Caller{ID: 7, Name: "fixture"}))
		rec := httptest.NewRecorder()
		s.HandleGeminiModels(rec, req)
		if rec.Code != status || (status == 200 && rec.Body.String() != response) || (status == 429 && rec.Header().Get("Retry-After") == "") {
			t.Fatalf("%s: %d %s", action, rec.Code, rec.Body)
		}
		s.Ledger.Flush()
		var row models.UsageRecord
		if err := g.Last(&row).Error; err != nil || row.Kind != "gemini_action" || row.CallerName != "fixture" || row.Status != status {
			t.Fatalf("%v %+v", err, row)
		}
		return row
	}
	response = metadata
	row := call("embedContent", content, 200)
	if row.InputTokens != 10 || row.OutputTokens != 10 || row.Reasoning != 2 || row.CacheRead != 3 {
		t.Fatal(row)
	}
	response = `{"embedding":{"values":[1]}}`
	if row = call("embedContent", content, 200); row.InputTokens != 2 || row.OutputTokens != 0 {
		t.Fatal(row)
	}
	if row = call("batchEmbedContents", `{"requests":[`+content+","+content+`]}`, 200); row.InputTokens != 4 {
		t.Fatal(row)
	}
	if err := g.Create(&models.SpendCap{Subject: "caller:fixture", Period: "day", Tokens: 1}).Error; err != nil {
		t.Fatal(err)
	}
	s.loadCaps()
	before := calls
	call("embedContent", content, 429)
	if calls != before {
		t.Fatal("capped request reached the upstream")
	}
	response = metadata
	row = call("countTokens", content, 200)
	if calls != before+1 || row.InputTokens+row.OutputTokens+row.Reasoning+row.CacheRead != 0 {
		t.Fatal(row)
	}
}
