package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/usage"
)

// parseWhen accepts RFC 3339, unix milliseconds, or a duration back from now ("24h", "7d").
func parseWhen(v string, now time.Time) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, true
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true
	}
	if ms, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.UnixMilli(ms), true
	}
	if strings.HasSuffix(v, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(v, "d")); err == nil {
			return now.Add(-time.Duration(n) * 24 * time.Hour), true
		}
	}
	if d, err := time.ParseDuration(v); err == nil {
		return now.Add(-d), true
	}
	return time.Time{}, false
}

// requestFilter reads the conditions GET /requests and /usage share. ok is false after it answered
// a bad one.
func (s *Server) requestFilter(w http.ResponseWriter, r *http.Request) (f usage.Filter, ok bool) {
	if s.DB == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "usage ledger unavailable"})
		return f, false
	}
	q := r.URL.Query()
	now := time.Now()
	from, ok1 := parseWhen(q.Get("from"), now)
	to, ok2 := parseWhen(q.Get("to"), now)
	if !ok1 || !ok2 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from/to must be RFC 3339, unix ms, or a duration like 24h / 7d"})
		return f, false
	}
	s.Ledger.Flush()
	return usage.Filter{From: from, To: to, Status: q.Get("status"), Model: q.Get("model"), Upstream: q.Get("upstream"), Provider: q.Get("provider"),
		Caller: q.Get("caller"), Search: strings.TrimSpace(q.Get("q")), Converted: q.Get("converted") != "", Tests: q.Get("tests") != ""}, true
}

// HandleUsage serves GET /api/gateway/usage?group_by=provider|model|target|caller|key|status|hour|day with
// the filters of /requests, priced from model metadata. tz names the zone hours and days follow.
func (s *Server) HandleUsage(w http.ResponseWriter, r *http.Request) {
	f, ok := s.requestFilter(w, r)
	if !ok {
		return
	}
	query := usage.Query{Filter: f, GroupBy: r.URL.Query().Get("group_by")}
	if query.GroupBy == "" {
		query.GroupBy = "provider"
	}
	if tz := r.URL.Query().Get("tz"); tz != "" {
		zone, err := time.LoadLocation(tz)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown time zone " + tz})
			return
		}
		query.Zone = zone
	}
	sum, err := usage.Summarize(s.DB, query, s.priceUsage)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resp := map[string]any{"summary": sum}
	if s.Ledger != nil {
		resp["dropped"] = s.Ledger.Dropped()
	}
	writeJSON(w, http.StatusOK, resp)
}

// requestRow is a ledger row with its cost, which most rows only get when read.
type requestRow struct {
	models.UsageRecord
	Cost *float64 `json:"cost_usd"` // null when the model has no known price
}

func (s *Server) requestRow(rec models.UsageRecord) requestRow {
	row := requestRow{UsageRecord: rec, Cost: rec.CostUSD}
	if row.Cost == nil && rec.Provider != "" {
		model := rec.UpstreamModel
		if model == "" {
			model = rec.ClientModel
		}
		if usd, ok := s.priceUsage(rec.Provider, model, ir.Usage{InputTokens: rec.InputTokens, OutputTokens: rec.OutputTokens,
			CacheReadTokens: rec.CacheRead, CacheWriteTokens: rec.CacheWrite}); ok {
			row.Cost = &usd
		}
	}
	return row
}

// HandleListRequests serves GET /api/gateway/requests: the calls a filter selects, newest first.
// before continues after a page's last id; the first page also lists the filter choices.
func (s *Server) HandleListRequests(w http.ResponseWriter, r *http.Request) {
	f, ok := s.requestFilter(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	before, _ := strconv.ParseUint(q.Get("before"), 10, 64)
	recs, err := usage.List(s.DB, f, uint(before), limit+1)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	resp := map[string]any{"more": len(recs) > limit}
	rows := make([]requestRow, 0, limit)
	for _, rec := range recs[:min(limit, len(recs))] {
		rows = append(rows, s.requestRow(rec))
	}
	resp["requests"] = rows
	if before == 0 {
		facets, err := usage.ListFacets(s.DB, f)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		resp["facets"] = facets
	}
	writeJSON(w, http.StatusOK, resp)
}

// HandleGetRequest serves GET /api/gateway/requests/{id}: a ledger row by request ID (or, for rows
// older than those, ledger ID) with its log entry, null when none was kept.
func (s *Server) HandleGetRequest(w http.ResponseWriter, r *http.Request) {
	if s.DB == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "usage ledger unavailable"})
		return
	}
	s.Ledger.Flush()
	id := chi.URLParam(r, "id")
	tx := s.DB.Where("request_id = ?", id)
	if n, err := strconv.ParseUint(id, 10, 64); err == nil {
		tx = s.DB.Where("id = ?", n)
	}
	var recs []models.UsageRecord
	if err := tx.Limit(1).Find(&recs).Error; err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if len(recs) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such request"})
		return
	}
	resp := map[string]any{"request": s.requestRow(recs[0]), "log": nil}
	if recs[0].RequestID != "" && s.Monitor != nil {
		if entry := s.Monitor.Get(recs[0].RequestID); entry != nil {
			resp["log"] = entry
			// A passed-through stream is logged frame by frame; also give the reply it adds up to.
			if reply := assembleSSE(ir.Protocol(recs[0].Proto), entry.ResponseBody); reply != nil {
				resp["reply"] = reply
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
