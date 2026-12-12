package provider

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const DefaultCatalogWait = 3 * time.Second

type CatalogState string

const (
	CatalogFresh       CatalogState = "fresh"
	CatalogStale       CatalogState = "stale"
	CatalogCold        CatalogState = "cold"
	CatalogUnavailable CatalogState = "unavailable"
)

type providerCatalog struct {
	generation          uint64
	provider            *Provider
	identity            [32]byte
	static, snap        *catalogSnapshot
	discoverable        bool
	attempted           bool
	stale               bool
	failures            int
	lastErr             string
	lastRefresh         time.Time
	publicError         string
	nextRetry, lastMiss time.Time
	periodicDelay       time.Duration
	call                *refreshCall
}

type refreshCall struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error
}

var errCatalogReconfigured = errors.New("provider catalog configuration changed")

type RefreshEvent struct {
	Provider, Trigger, Result string
	Duration                  time.Duration
}

type WaitEvent struct {
	Reason, Outcome string
	Duration        time.Duration
}

type CatalogStats struct {
	Enabled                bool
	LastRefresh, NextRetry time.Time
	LastError              string
	Failures               int
	SnapshotAgeSeconds     int64
	Discoverable           bool
	Provider               string
	State                  CatalogState
	FetchedAt              time.Time
	Models                 int
	Refreshing             bool
}

func (c *Catalog) SetObservers(refresh func(RefreshEvent), wait func(WaitEvent)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onRefresh, c.onWait = refresh, wait
}

func catalogIdentity(p *Provider) [32]byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var keys [][32]byte
	if p.Keys != nil {
		p.Keys.mu.Lock()
		for _, key := range p.Keys.keys {
			keys = append(keys, sha256.Sum256([]byte(key)))
		}
		p.Keys.mu.Unlock()
	}
	encoded, _ := json.Marshal([]any{p.Endpoints, p.Preset, p.workersAccount, p.AuthMode, p.NoKey, p.Native,
		p.StaticHeaders, p.FreeOnly, p.IncludeNonChat, p.NoChat, p.ModelCapabilities, keys})
	return sha256.Sum256(encoded)
}

func newProviderCatalog(p *Provider) *providerCatalog {
	target, _ := p.ModelsListURL()
	return &providerCatalog{
		provider: p, identity: catalogIdentity(p), discoverable: target != "",
		static: makeCatalogSnapshot(p, nil, time.Time{}),
	}
}

// SetStaticModels publishes configuration for the current registry generation.
func (c *Catalog) SetStaticModels(providers []*Provider) {
	c.mu.Lock()
	updated := make(map[string]*providerCatalog, len(providers))
	for _, p := range providers {
		if p == nil || p.ID == "" {
			continue
		}
		slot := newProviderCatalog(p)
		if previous := c.slots[p.ID]; previous != nil && previous.identity == slot.identity {
			slot.snap, slot.stale, slot.attempted = previous.snap, previous.stale, previous.attempted
			if slot.snap != nil && !slices.Equal(previous.provider.StaticModels, p.StaticModels) {
				slot.snap = makeCatalogSnapshot(p, slot.snap.discovered, slot.snap.fetchedAt)
			}
			slot.lastErr, slot.failures, slot.nextRetry = previous.lastErr, previous.failures, previous.nextRetry
			slot.lastRefresh, slot.publicError = previous.lastRefresh, previous.publicError
			slot.lastMiss, slot.periodicDelay = previous.lastMiss, previous.periodicDelay
		}
		updated[p.ID] = slot
	}
	for _, old := range c.slots {
		retireRefresh(old)
	}
	c.slots, c.configured = updated, true
	c.publishLocked(nil)
	started := c.started
	c.mu.Unlock()
	if started {
		for _, p := range providers {
			if p != nil && c.State(p) == CatalogCold {
				c.schedule(p, "config")
			}
		}
	}
}

func retireRefresh(slot *providerCatalog) {
	if call := slot.call; call != nil {
		slot.call = nil
		call.cancel()
		call.err = errCatalogReconfigured
		close(call.done)
	}
}

// ApplyProviderPatch updates live settings and invalidates discovery under the same lock as publication.
func (c *Catalog) ApplyProviderPatch(p *Provider, opts RuntimePatchOptions) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	slot := c.slots[p.ID]
	if slot == nil || slot.provider != p {
		return false, errCatalogReconfigured
	}
	wasEnabled, wasFree := p.IsEnabled(), p.IsFreeOnly()
	affected, err := p.ApplyRuntimePatchOptions(opts)
	if err != nil {
		return false, err
	}
	enabled := p.IsEnabled()
	if !affected {
		if enabled != wasEnabled {
			retireRefresh(slot)
			return enabled && c.stateLocked(slot) != CatalogFresh, nil
		}
		return false, nil
	}
	retireRefresh(slot)
	defer c.publishLocked(slot)
	slot.identity = catalogIdentity(p)
	slot.static = makeCatalogSnapshot(p, nil, time.Time{})
	if p.IsFreeOnly() && !wasFree {
		slot.snap = nil
	}
	if slot.snap != nil {
		slot.snap = makeCatalogSnapshot(p, slot.snap.discovered, slot.snap.fetchedAt)
	}
	slot.stale, slot.attempted = true, false
	slot.lastErr, slot.failures, slot.nextRetry, slot.lastMiss = "", 0, time.Time{}, time.Time{}
	return true, nil
}

func (c *Catalog) stateLocked(slot *providerCatalog) CatalogState {
	if slot == nil {
		return CatalogCold
	}
	if !slot.discoverable {
		return CatalogFresh
	}
	if slot.snap != nil {
		if slot.stale || c.now().Sub(slot.snap.fetchedAt) >= c.ttl {
			return CatalogStale
		}
		return CatalogFresh
	}
	if slot.attempted {
		return CatalogUnavailable
	}
	return CatalogCold
}

func (c *Catalog) State(p *Provider) CatalogState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.stateLocked(c.slots[p.ID])
}

func (c *Catalog) Stats() []CatalogStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	stats := make([]CatalogStats, 0, len(c.slots))
	for id, slot := range c.slots {
		stat := CatalogStats{Provider: id, State: c.stateLocked(slot), Refreshing: slot.call != nil}
		stat.Enabled, stat.Discoverable = slot.provider.IsEnabled(), slot.discoverable
		stat.LastRefresh, stat.NextRetry = slot.lastRefresh, slot.nextRetry
		stat.LastError, stat.Failures = slot.publicError, slot.failures
		if slot.snap != nil {
			stat.SnapshotAgeSeconds = max(0, int64(c.now().Sub(slot.snap.fetchedAt).Seconds()))
			stat.FetchedAt, stat.Models = slot.snap.fetchedAt, len(slot.snap.inventory)
		} else {
			stat.Models = len(slot.static.inventory)
		}
		stats = append(stats, stat)
	}
	return stats
}

func (c *Catalog) schedule(p *Provider, trigger string) *refreshCall {
	if p == nil || !p.Available() {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	slot := c.slots[p.ID]
	if slot == nil && !c.configured {
		slot = newProviderCatalog(p)
		c.slots[p.ID] = slot
	}
	if slot == nil || !slot.discoverable || slot.provider != p || !p.Available() || c.background.Err() != nil {
		return nil
	}
	now := c.now()
	if trigger == "miss" && (slot.snap == nil || now.Sub(slot.snap.fetchedAt) < time.Minute) {
		return nil
	}
	if call := slot.call; call != nil {
		return call
	}
	state := c.stateLocked(slot)
	if trigger != "admin" && trigger != "config" {
		if now.Before(slot.nextRetry) {
			return nil
		}
		switch trigger {
		case "cold", "listing", "test":
			if state != CatalogCold {
				return nil
			}
		case "miss":
			if now.Sub(slot.lastMiss) < time.Minute {
				return nil
			}
			slot.lastMiss = now
		case "stale_read":
			if state != CatalogStale {
				return nil
			}
		case "periodic":
			if state == CatalogFresh || (slot.snap != nil && !slot.stale && now.Sub(slot.snap.fetchedAt) < c.ttl+slot.periodicDelay) {
				return nil
			}
		}
	}
	switch trigger {
	case "listing", "test":
		trigger = "cold"
	}
	ctx, cancel := context.WithCancel(c.background)
	call := &refreshCall{done: make(chan struct{}), cancel: cancel}
	slot.call = call
	go c.runRefresh(ctx, p, slot, call, trigger)
	return call
}

func (c *Catalog) runRefresh(ctx context.Context, p *Provider, slot *providerCatalog, call *refreshCall, trigger string) {
	defer call.cancel()
	var inventory []ModelInfo
	var err error
	started := time.Now()
	select {
	case c.queue <- struct{}{}:
		started = time.Now()
		budget, cancel := context.WithTimeout(ctx, 20*time.Second)
		if err = budget.Err(); err == nil {
			inventory, err = c.fetchInventory(budget, p)
		}
		if budget.Err() != nil {
			err = budget.Err()
		}
		cancel()
		<-c.queue
	case <-ctx.Done():
		err = ctx.Err()
	}
	var snapshot *catalogSnapshot
	if err == nil {
		snapshot = makeCatalogSnapshot(p, inventory, time.Time{})
	}
	result := "success"
	c.mu.Lock()
	if c.slots[p.ID] != slot || slot.call != call || ctx.Err() != nil {
		result = "discarded"
	} else if err != nil {
		result = "error"
		if errors.Is(err, context.DeadlineExceeded) {
			result = "timeout"
		}
		delays := [...]time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
		delay := time.Duration(float64(delays[min(slot.failures, len(delays)-1)]) * (0.8 + rand.Float64()*0.4))
		slot.attempted, slot.lastErr, slot.nextRetry = true, p.SafeError(err).Error(), c.now().Add(delay)
		slot.failures++
	} else {
		snapshot.fetchedAt = c.now()
		slot.snap = snapshot
		slot.attempted, slot.stale, slot.lastErr, slot.failures, slot.nextRetry = true, false, "", 0, time.Time{}
		slot.periodicDelay = time.Duration(rand.Int64N(int64(30 * time.Second)))
	}
	if result != "discarded" {
		slot.lastRefresh = c.now()
		slot.publicError = ""
		if err != nil {
			// Do not expose upstream messages: even an HTTP error body can echo credentials.
			slot.publicError = "catalog refresh " + result
			var ge *ir.GatewayError
			if errors.As(p.SafeError(err), &ge) {
				slot.publicError = fmt.Sprintf("catalog refresh failed (HTTP %d)", ge.HTTPStatus)
			}
		}
		c.publishLocked(slot)
	}
	if slot.call == call {
		slot.call, call.err = nil, err
		close(call.done)
	}
	message := slot.publicError
	observer := c.onRefresh
	c.mu.Unlock()
	duration := time.Since(started)
	if observer != nil {
		observer(RefreshEvent{p.ID, trigger, result, duration})
	}
	log.Printf("[Catalog] provider=%s trigger=%s result=%s duration=%s models=%d error=%q", p.ID, trigger, result, duration.Round(time.Millisecond), len(inventory), message)
}

func (c *Catalog) RefreshStale(p *Provider) { c.schedule(p, "stale_read") }

func (c *Catalog) currentProvider(id string) *Provider {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if slot := c.slots[id]; slot != nil {
		return slot.provider
	}
	return nil
}

// Await joins refreshes in parallel, with one wait budget for the caller.
func (c *Catalog) Await(ctx context.Context, providers []*Provider, reason string, budget time.Duration) WaitEvent {
	if budget <= 0 || ctx.Err() != nil {
		return WaitEvent{}
	}
	started := time.Now()
	waitCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	type pending struct {
		id   string
		call *refreshCall
	}
	calls := make([]pending, 0, len(providers))
	for _, p := range providers {
		if call := c.schedule(p, reason); call != nil {
			calls = append(calls, pending{p.ID, call})
		}
	}
	if len(calls) == 0 {
		return WaitEvent{}
	}
	event := WaitEvent{Reason: reason, Outcome: "completed"}
wait:
	for _, item := range calls {
		for call := item.call; call != nil; {
			select {
			case <-call.done:
				if !errors.Is(call.err, errCatalogReconfigured) || waitCtx.Err() != nil {
					call = nil
					continue
				}
				call = c.schedule(c.currentProvider(item.id), reason)
			case <-waitCtx.Done():
				event.Outcome = "budget_exceeded"
				if ctx.Err() != nil {
					event.Outcome = "canceled"
				}
				break wait
			}
		}
	}
	event.Duration = time.Since(started)
	c.reportWait(event)
	return event
}

func (c *Catalog) reportWait(event WaitEvent) {
	c.mu.RLock()
	observer := c.onWait
	c.mu.RUnlock()
	if observer != nil {
		observer(event)
	}
}

func (c *Catalog) RefreshNow(ctx context.Context, p *Provider, trigger string) ([]ModelInfo, error) {
	if p == nil {
		return nil, nil
	}
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		call := c.schedule(p, trigger)
		if call == nil {
			models, _, _ := c.Snapshot(p.ID)
			return models, nil
		}
		started := time.Now()
		select {
		case <-call.done:
			c.reportWait(WaitEvent{"admin", "completed", time.Since(started)})
			if errors.Is(call.err, errCatalogReconfigured) {
				p = c.currentProvider(p.ID)
				if p == nil {
					return nil, errCatalogReconfigured
				}
				continue
			}
			models, _, _ := c.Snapshot(p.ID)
			return models, call.err
		case <-ctx.Done():
			c.reportWait(WaitEvent{"admin", "canceled", time.Since(started)})
			return nil, ctx.Err()
		}
	}
}

// StartBackground preloads registered providers and refreshes them independently of request traffic.
// The returned channel closes when the periodic scheduler exits.
func (c *Catalog) StartBackground(ctx context.Context, list func() []*Provider) <-chan struct{} {
	providers := list()
	c.SetStaticModels(providers)
	c.mu.Lock()
	c.background, c.started = ctx, true
	c.mu.Unlock()
	for _, p := range providers {
		c.schedule(p, "startup")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(c.refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for _, p := range list() {
					c.schedule(p, "periodic")
				}
			}
		}
	}()
	return done
}

// CatalogUnavailable reports a temporary lack of discovery data, distinct from a known miss.
func (c *Catalog) UnavailableProviders(providers []*Provider) string {
	var ids []string
	for _, p := range providers {
		if c.State(p) == CatalogUnavailable {
			ids = append(ids, p.ID)
		}
	}
	slices.Sort(ids)
	return strings.Join(ids, ", ")
}
