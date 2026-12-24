package provider

import (
	"slices"
)

// RoutingView pins immutable indexes. Availability and credentials stay live.
type RoutingView struct {
	P          *Provider
	State      CatalogState
	Generation uint64
	snap       *catalogSnapshot
}

func (v RoutingView) ModelCount() int {
	if v.snap == nil {
		return 0
	}
	return len(v.snap.models)
}

func (v RoutingView) RangeModels(yield func(string) bool) {
	if v.snap != nil {
		for _, m := range v.snap.models {
			if !yield(m.ID) {
				return
			}
		}
	}
}

// RangeKind yields the backend's models of one kind.
func (v RoutingView) RangeKind(kind ModelKind) func(func(string) bool) {
	return func(yield func(string) bool) {
		if v.snap == nil {
			return
		}
		models := v.snap.models
		if kind != Chat {
			models = v.snap.aux[kind]
		}
		for _, m := range models {
			if m.Kind == kind && !yield(m.ID) {
				return
			}
		}
	}
}
func (v RoutingView) Inventory() []ModelInfo {
	if v.snap == nil {
		return nil
	}
	return slices.Clone(v.snap.inventory)
}
func (v RoutingView) Match(name string, kind ModelKind) (string, bool, bool) {
	if v.snap == nil {
		return "", false, false
	}
	idx := v.snap.route
	if kind != Chat {
		idx = v.snap.auxIndex[kind]
	}
	if id, ok := idx.exact[name]; ok {
		return id, true, true
	}
	id, ok := idx.match(name)
	return id, false, ok
}

// RoutingViews takes registry and catalog locks in reload order.
func (r *Registry) RoutingViews() ([]RoutingView, uint64) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c := r.catalog
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]RoutingView, 0, len(r.order))
	for _, id := range r.order {
		v := RoutingView{P: r.byID[id], State: c.stateLocked(c.slots[id])}
		if s := c.slots[id]; s != nil {
			v.snap, v.Generation = s.snap, s.generation
			if v.snap == nil {
				v.snap = s.static
			}
		}
		out = append(out, v)
	}
	return out, c.generation
}

func (c *Catalog) Generation() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.generation
}

// SetPublishSignal installs a nonblocking notification only. It must not acquire locks.
func (c *Catalog) SetPublishSignal(signal func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onPublish = signal
}
func (c *Catalog) publishLocked(slot *providerCatalog) {
	c.generation++
	if slot != nil {
		slot.generation = c.generation
	} else {
		for _, s := range c.slots {
			s.generation = c.generation
		}
	}
	if c.onPublish != nil {
		c.onPublish()
	}
}

func (v RoutingView) MatchInventory(name string) (string, bool, bool) {
	if v.snap == nil {
		return "", false, false
	}
	if id, ok := v.snap.inv.exact[name]; ok {
		return id, true, true
	}
	id, ok := v.snap.inv.match(name)
	return id, false, ok
}

// Similar enumerates non-free inventory variants without changing match priority.
func (v RoutingView) Similar(name string) []string {
	if v.snap == nil {
		return nil
	}
	key := CanonicalModelID(name)
	idx := v.snap.inv
	if first, ok := idx.canon[key]; ok && key != "" {
		return append([]string{first}, idx.variants[key]...)
	}
	return nil
}
