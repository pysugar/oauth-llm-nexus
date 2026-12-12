package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
)

func routingAdminRouter(srv *Server) http.Handler {
	r := chi.NewRouter()
	r.Get("/api/gateway/models", srv.HandleListGatewayModels)
	r.Put("/api/gateway/candidates/order", srv.HandleReorderCandidates)
	r.Delete("/api/gateway/alias", srv.HandleDeleteAlias)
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
		if err := db.CreateModelRoute(gdb, &models.ModelRoute{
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
	if err := db.SetModelPolicy(gdb, "alias-x", models.StrategyRotate); err != nil {
		t.Fatal(err)
	}
	v = viewOf(t, h, "alias-x")
	if v.Health != healthDegraded || v.ServingIndex != 0 {
		t.Fatalf("rotate with one of three backends down: health=%s serving=%d", v.Health, v.ServingIndex)
	}

	if err := db.SetModelPolicy(gdb, "alias-x", models.StrategyPinned); err != nil {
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

func TestReorderDeleteAliasAndCleanupRoutes(t *testing.T) {
	srv, gdb := setupTestServer(t, &mockUpstreamBehavior{})
	h := routingAdminRouter(srv)
	ids := map[string]uint{}
	for i, prov := range []string{"deepseek", "amd", "ghost"} {
		row := &models.ModelRoute{ClientModel: "alias/y", TargetProvider: prov, TargetModel: prov + "-m", Priority: i, IsActive: true}
		if err := db.CreateModelRoute(gdb, row); err != nil {
			t.Fatal(err)
		}
		ids[prov] = row.ID
	}
	_ = db.SetModelPolicy(gdb, "alias/y", models.StrategyRotate)

	var v adminModelViewDTO
	body := fmt.Sprintf(`{"client_model":"alias/y","ids":[%d,%d,%d]}`, ids["amd"], ids["ghost"], ids["deepseek"])
	if code := callJSON(t, h, http.MethodPut, "/api/gateway/candidates/order", body, &v); code != http.StatusOK {
		t.Fatalf("reorder: %d", code)
	}
	if states(v) != "amd=ok,ghost=unregistered,deepseek=ok" {
		t.Fatalf("reordered view: %s", states(v))
	}

	// A stale page that misses a route, or names one twice, is refused rather than half applied.
	for _, bad := range []string{
		fmt.Sprintf(`{"client_model":"alias/y","ids":[%d,%d]}`, ids["amd"], ids["deepseek"]),
		fmt.Sprintf(`{"client_model":"alias/y","ids":[%d,%d,%d]}`, ids["amd"], ids["amd"], ids["deepseek"]),
	} {
		if code := callJSON(t, h, http.MethodPut, "/api/gateway/candidates/order", bad, nil); code != http.StatusConflict {
			t.Fatalf("stale reorder %s: got %d, want 409", bad, code)
		}
	}

	var cleaned struct {
		Deleted int `json:"deleted"`
	}
	if code := callJSON(t, h, http.MethodPost, "/api/gateway/routing/cleanup", "", &cleaned); code != http.StatusOK || cleaned.Deleted != 1 {
		t.Fatalf("cleanup: code=%d deleted=%d", code, cleaned.Deleted)
	}
	if v = viewOf(t, h, "alias/y"); states(v) != "amd=ok,deepseek=ok" {
		t.Fatalf("after cleanup: %s", states(v))
	}

	var deleted struct {
		Deleted int `json:"deleted"`
	}
	if code := callJSON(t, h, http.MethodDelete, "/api/gateway/alias?model=alias/y", "", &deleted); code != http.StatusOK || deleted.Deleted != 2 {
		t.Fatalf("delete alias: code=%d deleted=%d", code, deleted.Deleted)
	}
	if v = viewOf(t, h, "alias/y"); v.Explicit || len(v.Candidates) != 0 || v.Strategy != models.StrategyFailover {
		t.Fatalf("alias should be gone with its policy: %+v", v)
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
	if err := db.CreateModelRoute(g, &a); err != nil {
		t.Fatal(err)
	}
	if v := viewOf(t, h, "sample"); len(v.Candidates) != 1 || v.Candidates[0].Provider != "deepseek" {
		t.Fatal(v)
	}
	for _, r := range db.GetAllModelRoutes(g) {
		if r.ID == x.ID {
			t.Fatal("exclude listed as member")
		}
	}
	order := func(ids string) int {
		return callJSON(t, h, "PUT", "/api/gateway/candidates/order", fmt.Sprintf(`{"client_model":"sample","ids":[%s]}`, ids), nil)
	}
	if order(fmt.Sprint(a.ID)) != 200 || order(fmt.Sprintf("%d,%d", x.ID, a.ID)) != 409 {
		t.Fatal("wrong member order check")
	}
	if err := db.DeleteModelRoute(g, x.ID); err != nil {
		t.Fatal(err)
	}
	if !s.Compiler.Latest().Bindings("sample").Excludes["amd"] {
		t.Fatal("lost exclusion")
	}
	if n, err := db.DeleteModelAlias(g, "sample"); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
