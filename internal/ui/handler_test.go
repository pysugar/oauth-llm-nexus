package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler_ServesIndexAndAssets(t *testing.T) {
	h := Handler()

	for _, path := range []string{"/ui", "/ui/", "/ui/providers"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("GET %s expected text/html content type, got %q", path, rec.Header().Get("Content-Type"))
		}
		if !strings.Contains(rec.Body.String(), "/ui/app.js") || !strings.Contains(rec.Body.String(), "/ui/app.css") ||
			!strings.Contains(rec.Body.String(), `id="clientKeysList"`) {
			t.Fatalf("GET %s missing asset references", path)
		}
	}

	for _, asset := range []struct {
		path string
		want string
	}{
		{path: "/ui/app.css", want: "--seg-track"},
		{path: "/ui/app.css", want: ".runtime-controls"},
		{path: "/ui/app.css", want: ".key-pills"},
		{path: "/ui/app.js", want: "/api/gateway/test"},
		{path: "/ui/app.js", want: "/api/gateway/stats"},
		{path: "/ui/app.js", want: "/api/gateway/stats/reset"},
		{path: "/ui/app.js", want: "/api/gateway/models/matrix"},
		{path: "/ui/model-catalog.js", want: "/api/gateway/model-catalog/tags"},
		{path: "/ui/app.js", want: `"PATCH"`},
		{path: "/ui/app.js", want: "/api/gateway/keys"},
		{path: "/ui/app.css", want: ".key-row"},
		{path: "/ui/favicon.svg", want: "<svg"},
	} {
		req := httptest.NewRequest(http.MethodGet, asset.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", asset.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), asset.want) {
			t.Fatalf("GET %s missing expected content %q", asset.path, asset.want)
		}
	}
}

// The console's tabs end with Logs and then the model catalog, and the connect guide ships with it.
func TestHandler_NavOrderAndConnectGuide(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui", nil))
	body := rec.Body.String()
	var order []string
	for _, view := range []string{"providers", "routing", "tester", "usage", "connect", "logs", "catalog"} {
		i := strings.Index(body, `data-view="`+view+`"`)
		if i < 0 {
			t.Fatalf("nav has no %q tab", view)
		}
		order = append(order, view)
		if len(order) > 1 && i < strings.Index(body, `data-view="`+order[len(order)-2]+`"`) {
			t.Fatalf("tab %q comes before %q", view, order[len(order)-2])
		}
	}
	if !strings.Contains(body, `data-view-panel="logs"`) || !strings.Contains(body, `id="harnessGuidePanel"`) ||
		!strings.Contains(body, "/ui/connect-guide.js") {
		t.Fatal("index is missing the logs view or the harness guide")
	}
	if strings.Index(body, `id="activityTitle"`) < strings.Index(body, `data-view-panel="logs"`) {
		t.Fatal("the activity log should live in the logs view, not the connect view")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/connect-guide.js", nil))
	for _, want := range []string{"Claude Code", "Codex CLI", "Gemini CLI", "OpenCode", "wire_api", "ANTHROPIC_BASE_URL"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("connect guide missing %q", want)
		}
	}
}
