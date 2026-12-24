package usage

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"gorm.io/gorm"
)

// Pricer prices usage of model on provider; ok=false when no price is known.
type Pricer func(provider, model string, u ir.Usage) (usd float64, ok bool)

// failed matches a call that did not end well, including a stream that broke off after its 200.
const failed = "(status >= 400 OR error != '')"

// healthCheck matches calls from the test console, marked X-Nexus-Test or sent with a probe key.
const healthCheck = "(test OR caller_id IN (SELECT id FROM client_keys WHERE probe))"

// upstreamModel is the backend's name for the model; a call that reached no backend has only the client's.
const upstreamModel = "COALESCE(NULLIF(upstream_model, ''), client_model)"

// Filter selects ledger rows. The request list, its totals and its chart share one.
type Filter struct {
	From, To  time.Time // To defaults to now, From to a day before
	Status    string    // "ok", "err" or an HTTP status
	Model     string    // the name the client asked for
	Upstream  string    // the backend's own model name
	Provider  string
	Caller    string
	Search    string // in models, errors, the request ID and the logged bodies
	Converted bool   // only calls translation changed something in
	Tests     bool   // include health checks
}

func (f *Filter) setDefaults() {
	if f.To.IsZero() {
		f.To = time.Now()
	}
	if f.From.IsZero() {
		f.From = f.To.Add(-24 * time.Hour)
	}
}

// rows is the query for the ledger rows f selects.
func (f Filter) rows(db *gorm.DB) *gorm.DB {
	tx := db.Model(&models.UsageRecord{}).Where("ts >= ? AND ts <= ?", f.From.UnixMilli(), f.To.UnixMilli())
	switch code, err := strconv.Atoi(f.Status); {
	case f.Status == "ok":
		tx = tx.Where("NOT " + failed)
	case f.Status == "err":
		tx = tx.Where(failed)
	case err == nil:
		tx = tx.Where("status = ?", code)
	}
	for col, v := range map[string]string{"client_model": f.Model, upstreamModel: f.Upstream, "provider": f.Provider, "caller_name": f.Caller} {
		if v != "" {
			tx = tx.Where(col+" = ?", v)
		}
	}
	if f.Converted {
		tx = tx.Where("converted > 0")
	}
	if !f.Tests {
		tx = tx.Where("NOT " + healthCheck)
	}
	if f.Search != "" {
		tx = tx.Where(`(request_id = @id OR client_model LIKE @q ESCAPE '\' OR upstream_model LIKE @q ESCAPE '\' OR error LIKE @q ESCAPE '\'
			OR request_id IN (SELECT id FROM request_logs WHERE error LIKE @q ESCAPE '\' OR peer_ip LIKE @q ESCAPE '\' OR user_agent LIKE @q ESCAPE '\'
				OR request_body LIKE @q ESCAPE '\' OR response_body LIKE @q ESCAPE '\' OR request_body LIKE @ascii ESCAPE '\' OR response_body LIKE @ascii ESCAPE '\'))`,
			map[string]any{"id": f.Search, "q": likePattern(f.Search), "ascii": likePattern(asciiJSON(f.Search))})
	}
	return tx
}

func likePattern(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
}

// asciiJSON spells s the way clients that escape every non-ASCII character do in a JSON body.
func asciiJSON(s string) string {
	q := strconv.QuoteToASCII(s)
	return q[1 : len(q)-1]
}

// List returns up to limit calls older than the one with ledger ID before (0 = the newest), newest first.
func List(db *gorm.DB, f Filter, before uint, limit int) ([]models.UsageRecord, error) {
	f.setDefaults()
	tx := f.rows(db)
	if before > 0 {
		tx = tx.Where("id < ?", before)
	}
	var out []models.UsageRecord
	return out, tx.Order("id DESC").Limit(limit).Find(&out).Error
}

// Facet is one value a request filter can take, with the calls that have it.
type Facet struct {
	Value    string `json:"value"`
	Requests int64  `json:"requests"`
}

// Facets lists the values present in a time range, whatever else is filtered.
type Facets struct {
	Models    []Facet `json:"models"`
	Providers []Facet `json:"providers"`
	Callers   []Facet `json:"callers"`
	Statuses  []Facet `json:"statuses"`
	Tests     int64   `json:"tests"` // health checks, counted above only when f includes them
}

// ListFacets reads the filter choices for f's time range.
func ListFacets(db *gorm.DB, f Filter) (Facets, error) {
	f.setDefaults()
	var groups []struct {
		Model, Provider, Caller, Status string
		Test                            bool
		Requests                        int64
	}
	err := Filter{From: f.From, To: f.To, Tests: true}.rows(db).
		Select("client_model AS model, provider, caller_name AS caller, status, " + healthCheck + " AS test, COUNT(*) AS requests").
		Group("1, 2, 3, 4, 5").Scan(&groups).Error
	var tests int64
	counts := [4]map[string]int64{{}, {}, {}, {}}
	for _, g := range groups {
		if g.Test {
			tests += g.Requests
			if !f.Tests {
				continue
			}
		}
		for i, v := range [4]string{g.Model, g.Provider, g.Caller, g.Status} {
			if v != "" {
				counts[i][v] += g.Requests
			}
		}
	}
	list := func(m map[string]int64) []Facet {
		out := make([]Facet, 0, len(m))
		for v, n := range m {
			out = append(out, Facet{v, n})
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].Requests > out[j].Requests || out[i].Requests == out[j].Requests && out[i].Value < out[j].Value
		})
		return out
	}
	return Facets{Models: list(counts[0]), Providers: list(counts[1]), Callers: list(counts[2]), Statuses: list(counts[3]), Tests: tests}, err
}

// Query is what Summarize groups.
type Query struct {
	Filter
	GroupBy string         // provider | model | target | caller | key | status | hour | day
	Zone    *time.Location // whose hours and days; nil means the server's
}

// Row is one summary group.
type Row struct {
	Key        string  `json:"key"`
	Start      int64   `json:"start,omitempty"` // unix ms, for hours and days
	Requests   int64   `json:"requests"`
	Errors     int64   `json:"errors"`
	Input      int64   `json:"input_tokens"`
	Output     int64   `json:"output_tokens"`
	CacheRead  int64   `json:"cache_read_tokens"`
	CacheWrite int64   `json:"cache_write_tokens"`
	Reasoning  int64   `json:"reasoning_tokens"`
	CostUSD    float64 `json:"cost_usd"`
	Unpriced   int64   `json:"unpriced_requests,omitempty"` // requests whose model has no known price
	AvgLatency int64   `json:"avg_latency_ms"`
	TTFTP50    int64   `json:"ttft_p50_ms,omitempty"` // time to first content, over the calls that measured it
	TTFTP95    int64   `json:"ttft_p95_ms,omitempty"`
	ttfts      []int64
}

// Summary is Summarize's answer.
type Summary struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	GroupBy string    `json:"group_by"`
	Rows    []Row     `json:"rows"`
	Total   Row       `json:"total"`
}

// Every zone's hours start on a quarter hour, so SQL groups by quarters and Go does the calendar.
const quarter = 15 * time.Minute

var groupCols = map[string]string{
	"provider": "provider",
	"model":    "client_model",
	"target":   "provider || '/' || " + upstreamModel,
	"caller":   "caller_name",
	"key":      "provider || '#' || key_fp",
	"status":   "status",
	"hour":     fmt.Sprintf("ts / %d", quarter.Milliseconds()),
	"day":      fmt.Sprintf("ts / %d", quarter.Milliseconds()),
}

// calendar maps the times of q to its hours or days; nil when q groups by something else.
func (q Query) calendar() func(time.Time) (start, next time.Time) {
	zone := q.Zone
	if zone == nil {
		zone = time.Local
	}
	switch q.GroupBy {
	case "day":
		return func(t time.Time) (time.Time, time.Time) {
			y, m, d := t.In(zone).Date()
			return time.Date(y, m, d, 0, 0, 0, 0, zone), time.Date(y, m, d+1, 0, 0, 0, 0, zone)
		}
	case "hour":
		return func(t time.Time) (time.Time, time.Time) {
			t = t.In(zone)
			start := t.Add(-time.Duration(t.Minute())*time.Minute - time.Duration(t.Second())*time.Second - time.Duration(t.Nanosecond()))
			return start, start.Add(time.Hour)
		}
	}
	return nil
}

type aggRow struct {
	Stored     bool
	CostUSD    float64 `gorm:"column:cost_usd"`
	G          string
	Provider   string
	Model      string
	Requests   int64
	Errors     int64
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Reasoning  int64
	Latency    int64
}

// Summarize groups ledger rows and prices each (provider, upstream model) bucket with price. Hours
// and days come in order without gaps; other groups come with the most expensive first.
func Summarize(db *gorm.DB, q Query, price Pricer) (Summary, error) {
	col, ok := groupCols[q.GroupBy]
	if !ok {
		return Summary{}, fmt.Errorf("unsupported group_by %q (provider, model, target, caller, key, status, hour, day)", q.GroupBy)
	}
	q.setDefaults()
	byKey := map[string]*Row{}
	rowFor := func(key string) *Row {
		row := byKey[key]
		if row == nil {
			row = &Row{Key: key}
			byKey[key] = row
		}
		return row
	}
	bucket := q.calendar()
	if bucket != nil {
		layout := map[string]string{"day": time.DateOnly, "hour": "2006-01-02 15:04 -07"}[q.GroupBy]
		if q.To.Sub(q.From) > 400*24*time.Hour || q.GroupBy == "hour" && q.To.Sub(q.From) > 32*24*time.Hour {
			return Summary{}, fmt.Errorf("the time range is too long to group by %s", q.GroupBy)
		}
		for start, next := bucket(q.From); !start.After(q.To); start, next = bucket(next) {
			rowFor(start.Format(layout)).Start = start.UnixMilli()
		}
		plain := rowFor
		rowFor = func(g string) *Row {
			n, _ := strconv.ParseInt(g, 10, 64)
			start, _ := bucket(time.UnixMilli(n * quarter.Milliseconds()))
			row := plain(start.Format(layout))
			row.Start = start.UnixMilli()
			return row
		}
	}

	var aggs []aggRow
	if err := q.rows(db).
		Select(col + ` AS g, provider, ` + upstreamModel + ` AS model,
 cost_usd IS NOT NULL AS stored, COALESCE(SUM(cost_usd),0) AS cost_usd,
			COUNT(*) AS requests, SUM(CASE WHEN ` + failed + ` THEN 1 ELSE 0 END) AS errors,
			SUM(input_tokens) AS input, SUM(output_tokens) AS output, SUM(cache_read) AS cache_read,
			SUM(cache_write) AS cache_write, SUM(reasoning) AS reasoning, SUM(latency_ms) AS latency`).
		Group("1, 2, 3, 4").Scan(&aggs).Error; err != nil {
		return Summary{}, err
	}
	total := Row{Key: "total"}
	for _, a := range aggs {
		u := ir.Usage{InputTokens: int(a.Input), OutputTokens: int(a.Output), CacheReadTokens: int(a.CacheRead), CacheWriteTokens: int(a.CacheWrite)}
		cost, priced := a.CostUSD, a.Stored
		if !priced && price != nil && a.Provider != "" {
			cost, priced = price(a.Provider, a.Model, u)
		}
		for _, r := range []*Row{rowFor(a.G), &total} {
			r.Requests += a.Requests
			r.Errors += a.Errors
			r.Input += a.Input
			r.Output += a.Output
			r.CacheRead += a.CacheRead
			r.CacheWrite += a.CacheWrite
			r.Reasoning += a.Reasoning
			r.AvgLatency += a.Latency // summed here, divided below
			r.CostUSD += cost
			if !priced && a.Requests > a.Errors {
				r.Unpriced += a.Requests - a.Errors
			}
		}
	}
	var ttfts []struct {
		G    string
		TTFT int64 `gorm:"column:ttftms"`
	}
	if err := q.rows(db).Select(col + " AS g, ttftms").Where("ttftms > 0").Scan(&ttfts).Error; err != nil {
		return Summary{}, err
	}
	for _, t := range ttfts {
		row := rowFor(t.G)
		row.ttfts, total.ttfts = append(row.ttfts, t.TTFT), append(total.ttfts, t.TTFT)
	}

	out := Summary{From: q.From, To: q.To, GroupBy: q.GroupBy, Rows: []Row{}}
	finish := func(r *Row) Row {
		if r.Requests > 0 {
			r.AvgLatency /= r.Requests
		}
		if n := len(r.ttfts); n > 0 {
			slices.Sort(r.ttfts)
			r.TTFTP50, r.TTFTP95 = r.ttfts[(n-1)*50/100], r.ttfts[(n-1)*95/100]
		}
		return *r
	}
	for _, r := range byKey {
		out.Rows = append(out.Rows, finish(r))
	}
	out.Total = finish(&total)
	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		switch {
		case bucket != nil:
			return a.Start < b.Start
		case a.CostUSD != b.CostUSD:
			return a.CostUSD > b.CostUSD
		case a.Requests != b.Requests:
			return a.Requests > b.Requests
		}
		return a.Key < b.Key
	})
	return out, nil
}

// SpendSince sums the priced cost of rows matching where/args since from (spend caps).
func SpendSince(db *gorm.DB, from time.Time, price Pricer, where string, args ...any) (float64, int64, error) {
	var aggs []aggRow
	tx := db.Model(&models.UsageRecord{}).
		Select(`provider, `+upstreamModel+` AS model,
 cost_usd IS NOT NULL AS stored, COALESCE(SUM(cost_usd),0) AS cost_usd,
			SUM(input_tokens) AS input, SUM(output_tokens) AS output, SUM(cache_read) AS cache_read, SUM(cache_write) AS cache_write`).
		Where("ts >= ?", from.UnixMilli())
	if where != "" {
		tx = tx.Where(where, args...)
	}
	if err := tx.Group("provider, model, stored").Scan(&aggs).Error; err != nil {
		return 0, 0, err
	}
	var usd float64
	var tokens int64
	for _, a := range aggs {
		tokens += a.Input + a.Output
		if a.Stored {
			usd += a.CostUSD
		} else if price != nil {
			if c, ok := price(a.Provider, a.Model, ir.Usage{InputTokens: int(a.Input), OutputTokens: int(a.Output),
				CacheReadTokens: int(a.CacheRead), CacheWriteTokens: int(a.CacheWrite)}); ok {
				usd += c
			}
		}
	}
	return usd, tokens, nil
}
