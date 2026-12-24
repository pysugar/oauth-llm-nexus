package routing

import (
	"context"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"gorm.io/gorm"
)

type Origin string

const (
	Auto                 = "auto"
	Manual               = "manual"
	Mixed         Origin = "mixed"
	Alias         Origin = "alias"
	PolicyOnly    Origin = "policy_only"
	Discovered    Origin = "discovered"
	StaleFallback Origin = "stale_fallback"
)

type Target struct {
	Provider string `json:"provider"`
	Upstream string `json:"upstream"`
	Source   string `json:"source"`
	Effort   string `json:"effort"`
	Priority int    `json:"priority,omitempty"`
	RouteID  uint   `json:"route_id,omitempty"`
}
type Entry struct {
	Mode     string          `json:"mode"`
	Explicit bool            `json:"explicit"`
	Excludes map[string]bool `json:"excludes"`
	excluded []Target
	Name     string   `json:"name"`
	Strategy string   `json:"strategy"`
	Origin   Origin   `json:"origin"`
	Targets  []Target `json:"targets"`
	Stale    []uint   `json:"stale,omitempty"`
	// Spellings are the names backends list a shared model under. Each of them reaches this entry.
	Spellings []string `json:"spellings,omitempty"`
	// Kind is set for a shared model.
	Kind  provider.ModelKind `json:"kind,omitempty"`
	doc   string             // the name its saved configuration is under
	picks map[string]string  // backend to its own name for a shared model
}

// Shared tells whether the entry stands for one model under all its names.
func (e Entry) Shared() bool { return len(e.Spellings) > 0 }

type InputStamp struct {
	Routes, Catalog uint64
	Generations     map[string]uint64
}
type Table struct {
	Version   uint64
	BuiltAt   time.Time
	stamp     InputStamp
	providers []provider.RoutingView
	byID      map[string]provider.RoutingView
	routes    map[string]db.ModelRouting
	names     map[string]*Entry
	listed    []string
}

func (t *Table) Lookup(name string) (Entry, bool) {
	e := t.entry(name)
	if e == nil {
		return Entry{}, false
	}
	out := *e
	out.Excludes = maps.Clone(e.Excludes)
	out.excluded = slices.Clone(e.excluded)
	out.Targets = slices.Clone(e.Targets)
	out.Stale = slices.Clone(e.Stale)
	return out, true
}

// entry finds a name, or the shared model that name is another way of writing.
func (t *Table) entry(name string) *Entry {
	if e := t.names[name]; e != nil {
		return e
	}
	if e := t.names[provider.CanonicalModelID(name)]; e != nil && e.Shared() {
		return e
	}
	return nil
}

// SharedName is the name under which the backend's model takes part in a shared one, "" when it does not.
func (t *Table) SharedName(providerID, model string) string {
	if e := t.names[model]; e != nil && e.picks[providerID] == model {
		return e.Name
	}
	return ""
}

// Doc is the name the routing configuration of name is saved under.
func (t *Table) Doc(name string) string {
	if e := t.entry(name); e != nil {
		return e.doc
	}
	return name
}

// Allows applies a client key's model allowlist, which may write a shared model any way.
func (t *Table) Allows(allowed func(string) bool, name string) bool {
	if allowed == nil || allowed(name) {
		return true
	}
	e := t.entry(name)
	return e != nil && e.Shared() && (allowed(e.Name) || slices.ContainsFunc(e.Spellings, allowed))
}

// Provider returns the backend's inventory this table was built from.
func (t *Table) Provider(id string) (provider.RoutingView, bool) {
	v, ok := t.byID[id]
	return v, ok
}

// AllNames includes configured names which have no routable targets, and a shared model once.
func (t *Table) AllNames() []string {
	names := make([]string, 0, len(t.names))
	for name, e := range t.names {
		if name == e.Name {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (t *Table) Names() []string { return slices.Clone(t.listed) }

// sharedModels finds the chat and embedding models listed by several backends, by canonical ID. A
// saved configuration covers every name of its model, even while a single backend lists it. The
// result is keyed by each name in use.
func sharedModels(views []provider.RoutingView, routes map[string]db.ModelRouting) map[string]*Entry {
	out := map[string]*Entry{}
	for _, kind := range []provider.ModelKind{provider.Chat, provider.Embedding} {
		picks := map[string]map[string]string{}
		for _, v := range views {
			for id := range v.RangeKind(kind) {
				name := provider.CanonicalModelID(id)
				if picks[name] == nil {
					picks[name] = map[string]string{}
				} else if picks[name][v.P.ID] != "" {
					continue
				}
				// A backend takes part with one model. Its other variants, such as a free tier next
				// to the paid one, stay names of their own.
				if own, _, ok := v.Match(name, kind); ok {
					picks[name][v.P.ID] = own
				}
			}
		}
		for name, own := range picks {
			_, configured := routes[name]
			spellings := slices.Compact(slices.Sorted(maps.Values(own)))
			if out[name] != nil || len(own) == 0 || len(own) < 2 && (!configured || spellings[0] == name) {
				continue
			}
			e := &Entry{Name: name, Kind: kind, doc: name, Mode: Auto, Strategy: models.StrategyFailover, Origin: Discovered, Spellings: spellings, picks: own}
			if !configured {
				for _, id := range spellings {
					if _, ok := routes[id]; ok {
						e.doc = id // configured before the names were joined
						break
					}
				}
			}
			out[name] = e
			for _, id := range spellings {
				out[id] = e
			}
		}
	}
	return out
}

// compile consumes an immutable routing configuration ordered by priority and row ID.
func compile(views []provider.RoutingView, routes map[string]db.ModelRouting, stamp InputStamp) *Table {
	count := 0
	for _, v := range views {
		count += v.ModelCount()
	}
	size := count + len(routes)
	t := &Table{BuiltAt: time.Now(), stamp: stamp, providers: views, byID: make(map[string]provider.RoutingView, len(views)), routes: routes, names: make(map[string]*Entry, size), listed: make([]string, 0, size)}
	// Allocate discovered entries and their first targets together. Cap each
	// target slice at one so shared names grow independently.
	entries := make([]Entry, count)
	targets := make([]Target, count)
	t.stamp.Generations = make(map[string]uint64, len(views))
	for _, v := range views {
		t.byID[v.P.ID] = v
		t.stamp.Generations[v.P.ID] = v.Generation
	}
	shared := sharedModels(views, routes)
	for name, e := range shared {
		t.names[name] = e
	}
	for name, cfg := range routes {
		e := &Entry{Name: name, doc: name}
		if s := shared[name]; s != nil {
			if s.doc != name {
				continue
			}
			e = s
		}
		e.Strategy, e.Origin, e.Mode, e.Explicit, e.Excludes = cfg.Strategy, PolicyOnly, Auto, cfg.Discovery != nil, cfg.Excludes
		if cfg.Discovery != nil {
			e.Mode = *cfg.Discovery
		} else if len(cfg.Members) > 0 {
			e.Mode = Manual
		}
		if e.Mode == Manual {
			e.Origin = Alias
		} else if len(cfg.Members) > 0 {
			e.Origin = Mixed
		}
		t.names[e.Name] = e
		if len(cfg.Members) == 0 {
			continue
		}

		for _, r := range cfg.Members {
			v, ok := t.byID[r.TargetProvider]
			upstream := strings.TrimSpace(r.TargetModel)
			if !ok {
				e.Stale = append(e.Stale, r.ID)
			} else if upstream == "" {
				upstream = v.P.MapModel(name)
			}
			e.Targets = append(e.Targets, Target{r.TargetProvider, upstream, "db", r.ReasoningEffort, r.Priority, r.ID})
		}
		if e.Mode == Manual && len(e.Stale) == len(e.Targets) && cfg.Strategy != models.StrategyPinned {
			e.Origin = StaleFallback
			e.Mode = Auto
			e.Targets = nil
		} else {
			t.listed = append(t.listed, e.Name)
		}
	}
	slices.Sort(t.listed)
	for _, v := range views {
		for name, e := range shared {
			own := e.picks[v.P.ID]
			if e.Kind != provider.Embedding || name != e.Name || own == "" || e.Mode == Manual {
				continue
			}
			target := Target{Provider: v.P.ID, Upstream: v.P.MapModel(own), Source: "catalog"}
			if e.Excludes[v.P.ID] {
				e.excluded = append(e.excluded, target)
			} else if !slices.ContainsFunc(e.Targets, func(m Target) bool { return m.Provider == target.Provider }) {
				e.Targets = append(e.Targets, target)
			}
		}
		for id := range v.RangeModels {
			e := t.names[id]
			if e != nil && e.Shared() && (e.Kind != provider.Chat || e.picks[v.P.ID] != id) {
				continue
			}
			if e == nil {
				e = &entries[0]
				entries = entries[1:]
				*e = Entry{Name: id, doc: id, Mode: Auto, Strategy: models.StrategyFailover, Origin: Discovered, Targets: targets[:0:1]}
				targets = targets[1:]
				t.names[id] = e
			}
			if e.Mode == Manual {
				continue
			}
			target := Target{Provider: v.P.ID, Upstream: v.P.MapModel(id), Source: "catalog"}
			if e.Excludes[v.P.ID] {
				e.excluded = append(e.excluded, target)
				continue
			}
			if e.Origin == Mixed && slices.ContainsFunc(e.Targets, func(m Target) bool {
				return m.Provider == target.Provider && (e.Shared() || m.Upstream == target.Upstream)
			}) {
				continue
			}
			if len(e.Targets) == 0 {
				t.listed = append(t.listed, e.Name)
			}
			e.Targets = append(e.Targets, target)
		}
	}
	for name, e := range shared {
		if e.Kind != provider.Embedding || name != e.Name || slices.ContainsFunc(e.Targets, func(m Target) bool { return m.Source == "db" }) {
			continue
		}
		// Until someone chooses, the backend that uses the plain name goes first: an index made
		// before the names were joined came from it.
		if i := slices.IndexFunc(e.Targets, func(m Target) bool { return e.picks[m.Provider] == name }); i > 0 {
			first := e.Targets[i]
			e.Targets = slices.Insert(slices.Delete(e.Targets, i, i+1), 0, first)
		}
	}
	return t
}

type Compiler struct {
	database *gorm.DB
	reg      *provider.Registry
	mu       sync.Mutex
	current  atomic.Pointer[Table]
}

func NewCompiler(reg *provider.Registry, database *gorm.DB) *Compiler {
	c := &Compiler{reg: reg, database: database}
	if database != nil {
		db.ObserveRouting(database, c.Rebuild)
	}
	c.Rebuild()
	return c
}

func (c *Compiler) Load() *Table { return c.current.Load() }
func (c *Compiler) Current(t *Table) bool {
	return t != nil && t == c.Load() && t.stamp.Catalog == c.reg.Catalog().Generation()
}

// Latest also covers a publication during the background coalescing window.
func (c *Compiler) Latest() *Table {
	t := c.Load()
	if c.Current(t) {
		return t
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.Current(c.Load()) {
		old := c.Load()
		c.publishLocked(old.routes, old.stamp.Routes)
	}
	return c.Load()
}

func (c *Compiler) Rebuild() {
	c.mu.Lock()
	defer c.mu.Unlock()
	var routes map[string]db.ModelRouting
	if c.database != nil {
		err := c.database.Transaction(func(tx *gorm.DB) error {
			var err error
			routes, err = db.LoadRoutingConfig(tx)
			return err
		})
		if err != nil {
			if c.Load() == nil {
				panic(fmt.Errorf("load initial routing configuration: %w", err))
			}
			log.Printf("Cannot reload model routes: %v", err)
			return
		}
	}
	rv := uint64(1)
	if old := c.Load(); old != nil {
		rv += old.stamp.Routes
	}
	c.publishLocked(routes, rv)
}

func (c *Compiler) publishLocked(routes map[string]db.ModelRouting, rv uint64) {
	views, gen := c.reg.RoutingViews()
	t := compile(views, routes, InputStamp{Routes: rv, Catalog: gen})
	t.Version = 1
	if old := c.Load(); old != nil {
		t.Version += old.Version
	}
	c.current.Store(t)
}

// Start binds the single gateway compiler to the process lifetime. Route writes
// rebuild synchronously. A buffered signal coalesces bursts of catalog updates.
func (c *Compiler) Start(ctx context.Context) {
	dirty := make(chan struct{}, 1)
	cat := c.reg.Catalog()
	cat.SetPublishSignal(func() {
		select {
		case dirty <- struct{}{}:
		default:
		}
	})
	c.Latest()
	go func() {

		defer cat.SetPublishSignal(nil)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				select {
				case <-dirty:
					c.Latest()
				default:
				}
			}
		}
	}()
}

// Bindings returns saved members in priority order, including disabled and stale entries.
func (t *Table) Bindings(name string) db.ModelRouting { return t.saved(t.Doc(name)) }

func (t *Table) saved(name string) db.ModelRouting {
	cfg := t.routes[name]
	if cfg.Strategy == "" {
		cfg.Strategy = models.StrategyFailover
	}
	cfg.Members = slices.Clone(cfg.Members)
	cfg.Excludes = maps.Clone(cfg.Excludes)
	if cfg.Discovery != nil {
		mode := *cfg.Discovery
		cfg.Discovery = &mode
	}
	return cfg
}
func (t *Table) Config() map[string]db.ModelRouting {
	out := make(map[string]db.ModelRouting, len(t.routes))
	for name := range t.routes {
		out[name] = t.saved(name)
	}
	return out
}
func (e Entry) Eligible() []Target {
	if e.Strategy == models.StrategyPinned && len(e.Targets) > 0 {
		return e.Targets[:1]
	}
	return e.Targets
}

// Similar suggests alternatives only. It is never used to build an execution plan.
func (t *Table) Similar(e Entry) []Target {
	seen := map[[2]string]bool{}
	for _, m := range e.Targets {
		seen[[2]string{m.Provider, m.Upstream}] = true
	}
	out := []Target{}
	for _, v := range t.providers {
		if !v.P.IsEnabled() {
			continue
		}
		for _, id := range v.Similar(e.Name) {
			model := v.P.MapModel(id)
			pair := [2]string{v.P.ID, model}
			if seen[pair] || strings.HasSuffix(strings.ToLower(model), ":free") {
				continue
			}
			out = append(out, Target{Provider: v.P.ID, Upstream: model, Source: "catalog"})
			seen[pair] = true
		}
	}
	return out
}
