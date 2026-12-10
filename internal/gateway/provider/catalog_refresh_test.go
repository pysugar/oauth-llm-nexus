package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

func catalogTestProvider(url string) *Provider {
	return &Provider{ID: "openrouter", Enabled: true, NoKey: true, Keys: NewKeyRing(true),
		Endpoints: Endpoints{OpenAIChat: url + "/v1"}, Native: []ir.Protocol{ir.ProtoOpenAIChat}}
}

func TestCatalogStaleReadsShareRefreshAndRetainLastSuccess(t *testing.T) {
	var requests atomic.Int32
	blocked, release := make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	finish := func() { unblock.Do(func() { close(release) }) }
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, `{"data":[{"id":"known-model"}]}`)
		case 2:
			close(blocked)
			select {
			case <-release:
				http.Error(w, "catalog down", http.StatusInternalServerError)
			case <-r.Context().Done():
			}
		default:
			http.Error(w, "unexpected refresh", http.StatusInternalServerError)
		}
	}))
	defer upstream.Close()
	defer finish()
	p := catalogTestProvider(upstream.URL)
	cat := NewRegistryWithProviders(upstream.Client(), p).Catalog()
	now := time.Now()
	cat.now = func() time.Time { return now }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := cat.Refresh(ctx, p); err != nil {
		t.Fatal(err)
	}
	_, fetched, _ := cat.Snapshot(p.ID)
	now = now.Add(11 * time.Minute)
	calls := make(chan *refreshCall, 50)
	for range cap(calls) {
		go func() {
			if !cat.HasExactModel(ctx, p, "known-model") {
				t.Error("stale snapshot lost a known model")
			}
			calls <- cat.schedule(p, "stale_read")
		}()
	}
	take := func() *refreshCall {
		t.Helper()
		select {
		case call := <-calls:
			return call
		case <-ctx.Done():
			t.Fatal("stale catalog blocked a snapshot read")
			return nil
		}
	}
	call := take()
	for range cap(calls) - 1 {
		if next := take(); call == nil || next != call {
			t.Fatal("stale readers did not share one refresh")
		}
	}
	select {
	case <-blocked:
	case <-ctx.Done():
		t.Fatal("background refresh did not start")
	}
	finish()
	select {
	case <-call.done:
	case <-ctx.Done():
		t.Fatal("background refresh did not finish")
	}
	models, lastSuccess, msg := cat.Snapshot(p.ID)
	if len(models) != 1 || !lastSuccess.Equal(fetched) || msg == "" || cat.State(p) != CatalogStale {
		t.Fatalf("refresh failure changed snapshot: models=%v, last success=%v, error=%q", models, lastSuccess, msg)
	}
	if next := cat.schedule(p, "stale_read"); next != nil || requests.Load() != 2 {
		t.Fatalf("expected no refresh during backoff, requests=%d", requests.Load())
	}
}

func TestCatalogBackgroundRefreshLifecycle(t *testing.T) {
	ctx, timeout := context.WithTimeout(t.Context(), 5*time.Second)
	defer timeout()
	background, stop := context.WithCancel(ctx)
	defer stop()
	pending, release := context.WithCancel(ctx)
	defer release()
	p1 := catalogTestProvider("http://first.invalid")
	p1.ID = "first"
	p2 := catalogTestProvider("http://second.invalid")
	p2.ID = "second"
	calls := map[string]*atomic.Int32{"first.invalid": {}, "second.invalid": {}}
	periodicStarted := make(chan string, 2)
	client := &http.Client{Transport: catalogTransport(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if calls[req.URL.Host].Add(1) == 1 {
			fmt.Fprint(w, `{"data":[{"id":"startup-model"}]}`)
		} else {
			periodicStarted <- req.URL.Host
			<-pending.Done() // Simulate a result that arrives after the scheduler context is canceled.
			fmt.Fprint(w, `{"data":[{"id":"late-periodic-model"}]}`)
		}
		return w.Result(), nil
	})}
	reg := NewRegistryWithProviders(client, p1, p2)
	cat := reg.Catalog()
	var clock atomic.Int64
	clock.Store(time.Now().UnixNano())
	cat.now = func() time.Time { return time.Unix(0, clock.Load()) }
	cat.refreshInterval = 10 * time.Millisecond
	events := make(chan RefreshEvent, 4)
	cat.SetObservers(func(event RefreshEvent) { events <- event }, nil)
	done := cat.StartBackground(background, reg.List)
	checkEvents := func(trigger, result string) {
		t.Helper()
		seen := make(map[string]bool)
		for range 2 {
			select {
			case event := <-events:
				if event.Trigger != trigger || event.Result != result || seen[event.Provider] {
					t.Fatalf("unexpected refresh outcome: %+v", event)
				}
				seen[event.Provider] = true
			case <-ctx.Done():
				t.Fatalf("missing refresh outcomes for %s", trigger)
			}
		}
		if !seen[p1.ID] || !seen[p2.ID] {
			t.Fatalf("expected %s from both providers, got %v", trigger, seen)
		}
	}
	checkEvents("startup", "success")
	for host, count := range calls {
		if count.Load() != 1 {
			t.Fatalf("%s startup calls = %d", host, count.Load())
		}
	}
	clock.Add(int64(11 * time.Minute))
	for range 2 {
		select {
		case <-periodicStarted:
		case <-ctx.Done():
			t.Fatal("ticker did not start both periodic refreshes")
		}
	}
	stop()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("background scheduler did not exit")
	}
	release()
	checkEvents("periodic", "discarded")
	for _, p := range reg.List() {
		if cat.schedule(p, "periodic") != nil || !cat.HasExactModel(ctx, p, "startup-model") ||
			cat.HasExactModel(ctx, p, "late-periodic-model") {
			t.Fatalf("shutdown changed the catalog or allowed another refresh for %s", p.ID)
		}
	}
	for host, count := range calls {
		if count.Load() != 2 {
			t.Fatalf("%s refresh calls = %d, want 2", host, count.Load())
		}
	}
}

func TestCatalogRefreshDiscardedOnFreeOnlyChange(t *testing.T) {
	firstStarted, release := make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	finish := func() { unblock.Do(func() { close(release) }) }
	defer finish()
	var requests atomic.Int32
	client := &http.Client{Transport: catalogTransport(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(rec, `{"data":[{"id":"paid","pricing":{"prompt":"1","completion":"1"}}]}`)
		case 2:
			close(firstStarted)
			<-release // A late result can arrive even though the old generation was canceled.
			fmt.Fprint(rec, `{"data":[{"id":"paid-late","pricing":{"prompt":"1","completion":"1"}}]}`)
		default:
			fmt.Fprint(rec, `{"data":[{"id":"free:free","pricing":{"prompt":"0","completion":"0"}}]}`)
		}
		return rec.Result(), nil
	})}
	p := catalogTestProvider("http://catalog.invalid")
	cat := NewRegistryWithProviders(client, p).Catalog()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	events := make(chan RefreshEvent, 3)
	cat.SetObservers(func(event RefreshEvent) { events <- event }, nil)
	if _, err := cat.Refresh(ctx, p); err != nil {
		t.Fatal(err)
	}
	cat.schedule(p, "admin")
	select {
	case <-firstStarted:
	case <-ctx.Done():
		t.Fatal("second refresh did not start")
	}
	free := true
	if _, err := cat.ApplyProviderPatch(p, RuntimePatchOptions{FreeOnly: &free}); err != nil {
		t.Fatal(err)
	}
	if cat.State(p) != CatalogCold || cat.HasExactModel(ctx, p, "paid") {
		t.Fatal("free-only mode reused the paid catalog")
	}
	if _, err := cat.RefreshNow(ctx, p, "config"); err != nil {
		t.Fatal(err)
	}
	finish()
	var discarded bool
	for range 3 {
		select {
		case event := <-events:
			discarded = discarded || event.Result == "discarded"
		case <-ctx.Done():
			t.Fatal("expected refresh outcomes for all generations")
		}
	}
	if !discarded || !cat.HasExactModel(ctx, p, "free:free") || cat.HasExactModel(ctx, p, "paid-late") {
		t.Fatal("late refresh was not discarded")
	}
}

func TestCatalogMissRefreshAgeAndRateLimit(t *testing.T) {
	var requests int
	cat := NewCatalog(&http.Client{Transport: catalogTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		rec := httptest.NewRecorder()
		if requests == 1 {
			fmt.Fprint(rec, `{"data":[{"id":"old-model"}]}`)
		} else {
			fmt.Fprint(rec, `{"data":[{"id":"old-model"},{"id":"new-model"}]}`)
		}
		return rec.Result(), nil
	})})
	p := catalogTestProvider("http://catalog.invalid")
	now := time.Now()
	cat.now = func() time.Time { return now }
	ctx := t.Context()
	if _, err := cat.Refresh(ctx, p); err != nil {
		t.Fatal(err)
	}
	if event := cat.Await(ctx, []*Provider{p}, "miss", time.Second); event.Reason != "" {
		t.Fatal("a recent snapshot should not refresh on a miss")
	}
	now = now.Add(time.Minute)
	if event := cat.Await(ctx, []*Provider{p}, "miss", time.Second); event.Outcome != "completed" || !cat.HasExactModel(ctx, p, "new-model") {
		t.Fatalf("expected the miss refresh to publish the new model, got %+v", event)
	}
	for range 100 {
		if event := cat.Await(ctx, []*Provider{p}, "miss", time.Second); event.Reason != "" {
			t.Fatalf("misses scheduled another refresh: %+v", event)
		}
	}
	if requests != 2 {
		t.Fatalf("expected two catalog HTTP calls, got %d", requests)
	}
}

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCatalogIndexMatchesLegacyLinearLookup(t *testing.T) {
	entries := []ModelInfo{{ID: "nvidia/model-a:free"}, {ID: "nvidia/Model-A"}, {ID: "NVIDIA/model-a"},
		{ID: "deepseek/deepseek-reasoner"}, {ID: "K-mod"}, {ID: "nvidia/model-b:free"}}
	idx := indexModels(entries)
	for _, id := range []string{"nvidia/model-a:free", "NVIDIA/model-A", "model-a", "model-b", "deepseek-r1", "K-mod", "missing"} {
		want, found := matchCanonicalInList(entries, id, CanonicalModelID(id))
		got, ok := idx.match(id)
		if got != want || ok != found {
			t.Errorf("lookup %s: got %q, %t; want %q, %t", id, got, ok, want, found)
		}
	}
}

func matchCanonicalInList(models []ModelInfo, clientModel, targetCanon string) (string, bool) {
	for _, m := range models {
		if m.ID == clientModel {
			return m.ID, true
		}
	}
	for _, m := range models {
		if strings.EqualFold(m.ID, clientModel) {
			return m.ID, true
		}
	}
	var freeCand string
	for _, m := range models {
		if CanonicalModelID(m.ID) == targetCanon {
			if strings.HasSuffix(strings.ToLower(m.ID), ":free") {
				if freeCand == "" {
					freeCand = m.ID
				}
				continue
			}
			return m.ID, true
		}
	}
	if freeCand != "" {
		return freeCand, true
	}
	return "", false
}
