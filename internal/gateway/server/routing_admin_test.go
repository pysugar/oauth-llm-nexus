package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/db/routingtest"
)

func routingAdminRouter(srv *Server) http.Handler {
	r := chi.NewRouter()
	r.Get("/api/gateway/models", srv.HandleListGatewayModels)
	r.Post("/api/gateway/routing/cleanup", srv.HandleCleanupRoutes)
	return r
}

func callJSON(t *testing.T, h http.Handler, method, path, body string, out any) int {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil && rec.Code < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: decode %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

func viewOf(t *testing.T, h http.Handler, model string) adminModelViewDTO {
	t.Helper()
	var v adminModelViewDTO
	if code := callJSON(t, h, http.MethodGet, "/api/gateway/models?model="+model, "", &v); code != http.StatusOK {
		t.Fatalf("get view: %d", code)
	}
	return v
}

func states(v adminModelViewDTO) string {
	parts := make([]string, len(v.Candidates))
	for i, c := range v.Candidates {
		parts[i] = c.Provider + "=" + c.State
	}
	return strings.Join(parts, ",")
}

func TestModelViewReportsWhereRequestsGoAndWhy(t *testing.T) {
	srv, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	h := routingAdminRouter(srv)
	for i, prov := range []string{"deepseek", "amd", "ghost"} {
		if err := routingtest.Member(gdb, &models.ModelRoute{
			ClientModel: "alias-x", TargetProvider: prov, TargetModel: prov + "-m", Priority: i, IsActive: true,
		}); err != nil {
			t.Fatal(err)
		}
	}

	v := viewOf(t, h, "alias-x")
	if !v.Explicit || v.Health != healthOK || v.ServingIndex != 0 || states(v) != "deepseek=ok,amd=ok,ghost=unregistered" {
		t.Fatalf("healthy view: explicit=%v health=%s serving=%d states=%s", v.Explicit, v.Health, v.ServingIndex, states(v))
	}

	ds, _ := srv.Registry.Get("deepseek")
	ds.Keys.MarkFailureDetailed("ds-key", 401, "invalid key", 0)
	v = viewOf(t, h, "alias-x")
	if v.Health != healthDegraded || v.ServingIndex != 1 || v.ActiveProvider != "amd" ||
		v.Candidates[0].State != stateKeysCooling || v.Candidates[0].StateDetail != "HTTP 401: invalid key" || v.Candidates[0].StateSeconds <= 0 {
		t.Fatalf("expired first key should fall back to amd: health=%s serving=%d first=%+v", v.Health, v.ServingIndex, v.Candidates[0])
	}

	srv.Cooldown.MarkFailure("amd", 500, "boom")
	v = viewOf(t, h, "alias-x")
	if v.Health != healthDown || v.ServingIndex != 0 || v.Candidates[1].State != stateCooling || v.Candidates[1].StateDetail != "boom" {
		t.Fatalf("nothing healthy left: health=%s serving=%d states=%s", v.Health, v.ServingIndex, states(v))
	}

	ds.Keys.ClearCooldowns()
	if err := routingtest.Policy(gdb, "alias-x", models.StrategyRotate); err != nil {
		t.Fatal(err)
	}
	v = viewOf(t, h, "alias-x")
	if v.Health != healthDegraded || v.ServingIndex != 0 {
		t.Fatalf("rotate with one of three backends down: health=%s serving=%d", v.Health, v.ServingIndex)
	}

	if err := routingtest.Policy(gdb, "alias-x", models.StrategyPinned); err != nil {
		t.Fatal(err)
	}
	ds.Keys.MarkFailure("ds-key", 401)
	v = viewOf(t, h, "alias-x")
	if v.Health != healthDown || v.ServingIndex != 0 {
		t.Fatalf("pinned to a backend whose keys cool: health=%s serving=%d", v.Health, v.ServingIndex)
	}

	// A view with no saved routes and no catalog match has nowhere to go.
	v = viewOf(t, h, "nothing-here")
	if v.Explicit || v.ServingIndex != -1 || v.Health != healthDown {
		t.Fatalf("unknown model: %+v", v)
	}
}

func TestLegacyRoutesIgnoreExclusions(t *testing.T) {
	s, g := setupTestServer(t, &mockUpstreamBehavior{})
	h := routingAdminRouter(s)
	x := models.ModelRoute{ClientModel: "sample", TargetProvider: "amd", Role: "exclude"}
	if err := g.Create(&x).Error; err != nil {
		t.Fatal(err)
	}
	a := models.ModelRoute{ClientModel: "sample", TargetProvider: "deepseek", TargetModel: "one"}
	if err := routingtest.Member(g, &a); err != nil {
		t.Fatal(err)
	}
	if v := viewOf(t, h, "sample"); len(v.Candidates) != 1 || v.Candidates[0].Provider != "deepseek" {
		t.Fatal(v)
	}
}
