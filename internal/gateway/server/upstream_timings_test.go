package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
)

func TestGatewayUpstreamTimings(t *testing.T) {
	waiting := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"cancel"`) {
			close(waiting)
			<-r.Context().Done()
			return
		}
		time.Sleep(10 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp_a","object":"response","status":"completed","output":[]}`))
	}))
	t.Cleanup(upstream.Close)
	gdb, err := db.InitDB(filepath.Join(t.TempDir(), "nexus.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	pm := monitor.NewProxyMonitor(gdb)
	pm.SetEnabled(true)
	srv := New(provider.NewRegistryWithProviders(upstream.Client(), &provider.Provider{
		ID: "openai", Enabled: true, NoKey: true, Endpoints: provider.Endpoints{OpenAIResponses: upstream.URL},
		Native: []ir.Protocol{ir.ProtoOpenAIResp},
	}), gdb, pm)
	if err := db.CreateModelRoute(gdb, &models.ModelRoute{
		ClientModel: "timing-test", TargetModel: "gpt-4o", TargetProvider: "openai", IsActive: true,
	}); err != nil {
		t.Fatal(err)
	}
	call := func(ctx context.Context, input string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses",
			strings.NewReader(`{"model":"timing-test","input":"`+input+`"}`))
		w := httptest.NewRecorder()
		srv.HandleOpenAIResponses(w, req)
		return w
	}
	for range 2 {
		if w := call(context.Background(), "hello"); w.Code != http.StatusOK {
			t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- call(ctx, "cancel") }()
	select {
	case <-waiting:
		cancel()
	case <-ctx.Done():
		t.Fatal("request did not reach upstream")
	}
	if w := <-done; w.Code != 499 {
		t.Fatalf("expected 499, got %d %s", w.Code, w.Body.String())
	}

	var rows []models.RequestLog
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		rows, _ = pm.GetLogsWithPagination(1, 3, "timing-test")
		if len(rows) == 3 {
			break
		}
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 request logs, got %d", len(rows))
	}
	for _, row := range rows {
		if row.RouteUS == nil || row.RouteMS == nil || *row.RouteUS < 0 || *row.RouteUS/1000 != *row.RouteMS {
			t.Fatalf("expected compatible microsecond and millisecond route timings for log %s", row.ID)
		}
		if row.CatalogWaitMS == nil || *row.CatalogWaitMS != 0 {
			t.Fatalf("expected no catalog wait for a database alias, got %v", row.CatalogWaitMS)
		}
		if len(row.UpstreamTimings) != 1 {
			t.Fatalf("expected one upstream attempt per log, got %+v", row.UpstreamTimings)
		}
	}
	newConn, reused, canceled := rows[2].UpstreamTimings[0], rows[1].UpstreamTimings[0], rows[0].UpstreamTimings[0]
	if newConn.Reused == nil || *newConn.Reused || newConn.TCPMS == nil || newConn.TLSMS == nil {
		t.Fatalf("missing new connection timings: %+v", newConn)
	}
	if reused.Reused == nil || !*reused.Reused || reused.TCPMS != nil || reused.TLSMS != nil {
		t.Fatalf("incorrect reused connection timings: %+v", reused)
	}
	for _, attempt := range []models.UpstreamTiming{newConn, reused} {
		if attempt.Status != 200 || attempt.FirstByteMS == nil || attempt.ResponseBodyMS == nil ||
			attempt.BodyFullyRead == nil || !*attempt.BodyFullyRead || attempt.CancelStage != "" {
			t.Fatalf("missing completed request timings: %+v", attempt)
		}
	}
	if rows[0].Status != 499 || canceled.CancelStage != "response_first_byte" || canceled.FirstByteMS != nil {
		t.Fatalf("incorrect canceled request timings: %+v", canceled)
	}

	pm.SetEnabled(false)
	if w := call(context.Background(), "logging disabled"); w.Code != http.StatusOK {
		t.Fatalf("unexpected response with logging disabled: %d", w.Code)
	}
	w := httptest.NewRecorder()
	srv.PrometheusHandler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("metrics returned %d", w.Code)
	}
	for _, want := range []string{
		`nexus_gateway_requests_total{protocol="openai-responses",provider="openai",status="200"} 3`,
		`nexus_gateway_requests_total{protocol="openai-responses",provider="openai",status="499"} 1`,
		`nexus_upstream_attempts_total{connection="new",provider="openai"}`,
		`nexus_upstream_attempts_total{connection="reused",provider="openai"}`,
		`nexus_upstream_phase_duration_seconds_count{connection="new",phase="tls",provider="openai"}`,
		`nexus_upstream_phase_duration_seconds_count{connection="reused",phase="first_byte",provider="openai"}`,
		`nexus_upstream_cancellations_total{provider="openai",stage="response_first_byte"} 1`,
		`nexus_route_resolve_duration_seconds_count{path="db",result="ok"} 4`,
		`nexus_gateway_dispatch_delay_seconds_count{protocol="openai-responses"} 4`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("missing metric %s", want)
		}
	}
	if _, total := pm.GetLogsWithPagination(1, 10, "timing-test"); total != 3 {
		t.Fatalf("expected no additional request log, got %d logs", total)
	}
}

func TestGeminiNativeActionTimings(t *testing.T) {
	const success = `{"totalTokens":42}`
	const failure = `{"error":{"code":400,"message":"invalid contents","status":"INVALID_ARGUMENT"}}`
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/models/native-invalid:countTokens":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, failure)
		case r.Header.Get("x-goog-api-key") == "synthetic-first-key":
			w.WriteHeader(http.StatusTooManyRequests)
		case r.URL.Path == "/models/native-tokenize:countTokens" &&
			r.Header.Get("x-goog-api-key") == "synthetic-second-key":
			_, _ = io.WriteString(w, success)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	gdb, err := db.InitDB(filepath.Join(t.TempDir(), "nexus.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	pm := monitor.NewProxyMonitor(gdb)
	pm.SetEnabled(true)
	srv := New(provider.NewRegistryWithProviders(upstream.Client(), &provider.Provider{
		ID: "gemini", Enabled: true, Endpoints: provider.Endpoints{Gemini: upstream.URL},
		Native: []ir.Protocol{ir.ProtoGemini}, Keys: provider.NewKeyRing(false, "synthetic-first-key", "synthetic-second-key"),
	}), gdb, pm)
	for _, tc := range []struct {
		model, body string
		status      int
	}{
		{"native-tokenize", success, http.StatusOK},
		{"native-invalid", failure, http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1beta/models/"+tc.model+":countTokens",
			strings.NewReader(`{"contents":[{"parts":[{"text":"hi"}]}]}`))
		srv.HandleGeminiModels(rec, req)
		if rec.Code != tc.status || rec.Body.String() != tc.body || rec.Header().Get("X-Nexus-Provider") != "gemini" ||
			rec.Header().Get("X-Nexus-Route") != "passthrough" || rec.Header().Get("X-Nexus-Upstream-Model") != tc.model {
			t.Fatalf("native response changed: status=%d headers=%v body=%q", rec.Code, rec.Header(), rec.Body.String())
		}
	}

	var rows []models.RequestLog
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		rows, _ = pm.GetLogsWithPagination(1, 5, "native-")
		if len(rows) == 2 {
			break
		}
	}
	if len(rows) != 2 {
		t.Fatalf("got %d native request logs, want 2", len(rows))
	}
	for _, row := range rows {
		if row.Provider != "gemini" || len(row.UpstreamTimings) == 0 {
			t.Fatalf("native request missing upstream timings: %+v", row)
		}
		attempts := row.UpstreamTimings
		last := attempts[len(attempts)-1]
		if last.Status != row.Status || last.FirstByteMS == nil || last.ResponseBodyMS == nil {
			t.Fatalf("missing native attempt timings: %+v", attempts)
		}
		if row.Status == http.StatusOK && (len(attempts) != 2 || attempts[0].Status != http.StatusTooManyRequests) {
			t.Fatalf("successful rotation should log both attempts: %+v", attempts)
		}
		if row.Status == http.StatusBadRequest && row.Error != "invalid contents" {
			t.Fatalf("missing native error: %q", row.Error)
		}
	}
	metrics := httptest.NewRecorder()
	srv.PrometheusHandler().ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, want := range []string{
		`nexus_gateway_dispatch_delay_seconds_count{protocol="gemini"} 2`,
		`nexus_route_resolve_duration_seconds_count{path="passthrough",result="ok"} 2`,
		`nexus_gateway_requests_total{protocol="gemini_action",provider="gemini",status="200"} 1`,
		`nexus_gateway_requests_total{protocol="gemini_action",provider="gemini",status="400"} 1`,
	} {
		if !strings.Contains(metrics.Body.String(), want) {
			t.Errorf("missing metric %s", want)
		}
	}
}
