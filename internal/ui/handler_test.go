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
			!strings.Contains(rec.Body.String(), `id="keysRailList"`) {
			t.Fatalf("GET %s missing asset references", path)
		}
	}

	for _, asset := range []struct {
		path string
		want string
	}{
		{path: "/ui/app.css", want: "--seg-track"},
		{path: "/ui/tester-view.js", want: "/api/gateway/test"},
		{path: "/ui/model-facts.js", want: "/api/gateway/model-checks"},
		{path: "/ui/models-view.js", want: "/api/gateway/routing/names/"},
		{path: "/ui/app.js", want: "/api/gateway/models/matrix"},
		{path: "/ui/routing-view.js", want: "createRoutingView"},
		{path: "/ui/requests-view.js", want: "/api/gateway/requests"},
		{path: "/ui/overview-view.js", want: "/api/gateway/overview"},
		{path: "/ui/command-palette.js", want: "createCommandPalette"},
		{path: "/ui/models-view.js", want: "/api/gateway/model-catalog/tags"},
		{path: "/ui/backend-settings.js", want: `"PATCH"`},
		{path: "/ui/app.js", want: "/api/gateway/keys"},
		{path: "/ui/connect-view.js", want: "/api/gateway/routing/preview"},
		{path: "/ui/app.js", want: "/rotate"},
		{path: "/ui/app.css", want: ".chip-input"},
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

// The console's tabs are in order, and the requests view and the connect view (key rail, detail pane,
// harness guide) ship with it.
func TestHandler_NavOrderAndConnectGuide(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui", nil))
	body := rec.Body.String()
	var order []string
	for _, view := range []string{"overview", "requests", "models", "routing", "tester", "connect"} {
		i := strings.Index(body, `data-view="`+view+`"`)
		if i < 0 {
			t.Fatalf("nav has no %q tab", view)
		}
		order = append(order, view)
		if len(order) > 1 && i < strings.Index(body, `data-view="`+order[len(order)-2]+`"`) {
			t.Fatalf("tab %q comes before %q", view, order[len(order)-2])
		}
	}
	if !strings.Contains(body, `id="requestsDetail"`) || !strings.Contains(body, `id="keyDetailPane"`) ||
		!strings.Contains(body, `id="clientDirectory"`) || !strings.Contains(body, `id="connectKeys"`) ||
		!strings.Contains(body, "/ui/connect-guide.js") || !strings.Contains(body, "/ui/connect-view.js") {
		t.Fatal("index is missing the requests view or the connect view")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/connect-guide.js", nil))
	for _, want := range []string{"Claude Code", "Codex CLI", "Gemini CLI", "OpenCode", "Oh My Pi", "DeepSeek Harness", "Kilo Code", "wire_api", "ANTHROPIC_BASE_URL"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("connect guide missing %q", want)
		}
	}
}

// Assets and the index revalidate on every load: no-cache with a content ETag, 304 when unchanged.
func TestHandler_RevalidatesWithETags(t *testing.T) {
	h := Handler()
	for _, path := range []string{"/ui", "/ui/providers", "/ui/app.js", "/ui/chat-catalog.js", "/ui/app.css"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		tag := rec.Header().Get("ETag")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" || len(tag) < 10 || !strings.HasPrefix(tag, `"`) {
			t.Fatalf("GET %s: %d, Cache-Control %q, ETag %q", path, rec.Code, rec.Header().Get("Cache-Control"), tag)
		}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("If-None-Match", tag)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
			t.Fatalf("GET %s with its ETag: %d, %d body bytes", path, rec.Code, rec.Body.Len())
		}
		req = httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("If-None-Match", `"stale"`)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s with an old ETag: %d", path, rec.Code)
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, path, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("ETag") != tag {
			t.Fatalf("HEAD %s: %d, %d body bytes, ETag %q", path, rec.Code, rec.Body.Len(), rec.Header().Get("ETag"))
		}
	}
	app, css := httptest.NewRecorder(), httptest.NewRecorder()
	h.ServeHTTP(app, httptest.NewRequest(http.MethodGet, "/ui/app.js", nil))
	h.ServeHTTP(css, httptest.NewRequest(http.MethodGet, "/ui/app.css", nil))
	if app.Header().Get("ETag") == css.Header().Get("ETag") {
		t.Fatal("different files share an ETag")
	}
}
