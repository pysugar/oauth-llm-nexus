// Package router resolves logical models to ordered backend candidates, failover plans, and cooldown state.
package router

import (
	"sync"
	"time"
)

// CooldownInfo describes the current cooldown state of a provider.
type CooldownInfo struct {
	CoolingDown bool      `json:"cooling_down"`
	Until       time.Time `json:"until,omitempty"`
	RemainingS  int       `json:"remaining_seconds,omitempty"`
	Failures    int       `json:"failures"`
	Reason      string    `json:"reason,omitempty"`
}

type cooldownEntry struct {
	until         time.Time
	failures      int
	reason        string
	status        int
	explicitRetry bool
	setAt         time.Time
	lastProbe     time.Time
}

// Cooldown tracks per-provider transient backoff windows after upstream errors.
type Cooldown struct {
	mu      sync.RWMutex
	entries map[string]*cooldownEntry
	nowFunc func() time.Time
}

// NewCooldown initializes a thread-safe provider cooldown tracker.
func NewCooldown() *Cooldown {
	return &Cooldown{
		entries: make(map[string]*cooldownEntry),
		nowFunc: time.Now,
	}
}

func (c *Cooldown) now() time.Time {
	if c != nil && c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}

// IsCoolingDown reports whether providerID is currently within an active cooldown window.
func (c *Cooldown) IsCoolingDown(providerID string) (bool, time.Duration, string) {
	if c == nil {
		return false, 0, ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	ent := c.entries[providerID]
	if ent == nil {
		return false, 0, ""
	}
	rem := ent.until.Sub(c.now())
	if rem <= 0 {
		return false, 0, ""
	}
	return true, rem, ent.reason
}

// MarkFailure places providerID in exponential backoff based on failure class and consecutive count.
func (c *Cooldown) MarkFailure(providerID string, status int, reason string) time.Duration {
	return c.MarkFailureWithRetry(providerID, status, reason, 0)
}

// MarkFailureWithRetry places providerID in cooldown, preferring retryAfter when positive
// (parsed from upstream Retry-After / x-ratelimit-reset headers) over exponential backoff.
func (c *Cooldown) MarkFailureWithRetry(providerID string, status int, reason string, retryAfter time.Duration) time.Duration {
	if c == nil || providerID == "" {
		return 0
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	ent, exists := c.entries[providerID]
	if !exists {
		ent = &cooldownEntry{}
		c.entries[providerID] = ent
	}
	ent.failures++
	ent.reason = reason
	ent.status = status
	ent.explicitRetry = retryAfter > 0
	ent.setAt = now

	dur := retryAfter
	if dur <= 0 {
		dur = computeBackoff(status, ent.failures)
	}
	ent.until = now.Add(dur)
	return dur
}

// ProbeCandidate grants at most one early recovery probe every 30s (starting 15s after failure)
// for a provider cooling from a transient outage. Auth/credit failures (401/402/403) and explicit
// upstream Retry-After windows are never probed early.
func (c *Cooldown) ProbeCandidate(providerID string) (bool, time.Duration) {
	return c.probe(providerID, false)
}

// PeekProbe checks eligibility without consuming a probe slot.
func (c *Cooldown) PeekProbe(providerID string) (bool, time.Duration) {
	return c.probe(providerID, true)
}

func (c *Cooldown) probe(providerID string, dryRun bool) (bool, time.Duration) {
	if c == nil || providerID == "" {
		return false, 0
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	ent := c.entries[providerID]
	if ent == nil {
		return false, 0
	}
	rem := ent.until.Sub(now)
	if rem <= 0 {
		return false, 0
	}
	if ent.explicitRetry || ent.status == 401 || ent.status == 402 || ent.status == 403 {
		return false, rem
	}
	if ent.setAt.IsZero() || now.Sub(ent.setAt) < 15*time.Second {
		return false, rem
	}
	if !ent.lastProbe.IsZero() && now.Sub(ent.lastProbe) < 30*time.Second {
		return false, rem
	}
	if !dryRun {
		ent.lastProbe = now
	}
	return true, rem
}

// RecordSuccess clears cooldown and failure counters for providerID.
func (c *Cooldown) RecordSuccess(providerID string) {
	if c == nil || providerID == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, providerID)
	c.mu.Unlock()
}

// Clear removes cooldown state for providerID, or all providers when providerID is empty.
func (c *Cooldown) Clear(providerID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if providerID == "" {
		c.entries = make(map[string]*cooldownEntry)
		return
	}
	delete(c.entries, providerID)
}

// Snapshot returns active cooldown metadata keyed by provider ID.
func (c *Cooldown) Snapshot() map[string]CooldownInfo {
	if c == nil {
		return nil
	}
	now := c.now()
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make(map[string]CooldownInfo, len(c.entries))
	for id, ent := range c.entries {
		rem := ent.until.Sub(now)
		if rem <= 0 {
			continue
		}
		out[id] = CooldownInfo{
			CoolingDown: true,
			Until:       ent.until,
			RemainingS:  int(rem.Seconds()),
			Failures:    ent.failures,
			Reason:      ent.reason,
		}
	}
	return out
}

func computeBackoff(status int, failures int) time.Duration {
	var base, max time.Duration
	switch {
	case status == 401 || status == 403:
		base = 2 * time.Minute
		max = 10 * time.Minute
	case status == 402:
		// Out of credit: 30m, 1h, 2h, 4h, 8h... until topped up (a success clears it).
		base = 30 * time.Minute
		max = 24 * time.Hour
	case status == 429:
		base = time.Minute
		max = 30 * time.Minute
	default:
		base = 15 * time.Second
		max = 2 * time.Minute
	}
	shift := failures - 1
	if shift > 4 {
		shift = 4
	}
	d := base * time.Duration(1<<shift)
	if d > max {
		return max
	}
	return d
}

// NewCooldownWithClock allows deterministic observation of probe windows.
func NewCooldownWithClock(now func() time.Time) *Cooldown {
	c := NewCooldown()
	c.nowFunc = now
	return c
}
