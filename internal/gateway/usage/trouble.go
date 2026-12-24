package usage

import (
	"cmp"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"gorm.io/gorm"
)

// Failure is one way a backend model kept failing, for one name clients asked for.
type Failure struct {
	Provider    string `json:"-"`
	Status      int    `json:"-"`
	Model       string `json:"model"` // at the backend
	ClientModel string `json:"client_model"`
	Requests    int64  `json:"requests"`            // that ended in this failure
	Recovered   int64  `json:"recovered,omitempty"` // that another backend answered after it
	Working     bool   `json:"working,omitempty"`   // the backend model has answered since
	RequestID   string `json:"request_id,omitempty"`
	Error       string `json:"error,omitempty"`
	LastID      uint   `json:"-"` // ledger ID of the latest
}

// Loss is content of requests, not a mere setting, that translation left out.
type Loss struct {
	Field     string `json:"field"`
	Reason    string `json:"reason"`
	Requests  int64  `json:"requests"`
	RequestID string `json:"request_id"` // the latest
}

// maxTroubleLogs bounds how many logged requests ListTrouble reads for failovers and losses.
const maxTroubleLogs = 500

// ListTrouble reads what went wrong in the requests f selects: failures by backend, status and model,
// and content lost in translation. Requests the client gave up on are nobody's failure.
func ListTrouble(db *gorm.DB, f Filter) (failures []Failure, losses []Loss, err error) {
	f.setDefaults()
	type key struct {
		provider, model, client string
		status                  int
	}
	byKey := map[key]*Failure{}
	var order []key
	note := func(k key) *Failure {
		row := byKey[k]
		if row == nil {
			row = &Failure{Provider: k.provider, Status: k.status, Model: k.model, ClientModel: k.client}
			byKey[k], order = row, append(order, k)
		}
		return row
	}

	// SQLite takes the bare columns from the row that has the MAX.
	var ended []struct {
		Provider, Model, Client, RequestID, Error string
		Status                                    int
		Requests                                  int64
		LastID                                    uint
	}
	if err = f.rows(db).Select("provider, upstream_model AS model, client_model AS client, status, COUNT(*) AS requests, MAX(id) AS last_id, request_id, error").
		Where(failed + " AND status <> 499").Group("1, 2, 3, 4").Scan(&ended).Error; err != nil {
		return nil, nil, err
	}
	for _, e := range ended {
		row := note(key{e.Provider, e.Model, e.Client, e.Status})
		row.Requests, row.LastID, row.RequestID, row.Error = e.Requests, e.LastID, e.RequestID, e.Error
	}

	var kept []models.UsageRecord
	if err = f.rows(db).Select("id, request_id, client_model, provider, upstream_model").
		Where("NOT " + failed + " AND request_id <> '' AND (attempts > 1 OR converted > 0)").
		Order("id DESC").Limit(maxTroubleLogs).Find(&kept).Error; err != nil {
		return nil, nil, err
	}
	ids := make([]string, len(kept))
	for i, rec := range kept {
		ids[i] = rec.RequestID
	}
	var logs []models.RequestLog
	if err = db.Select("id, upstream_timings, conversion").Where("id IN ?", ids).Find(&logs).Error; err != nil {
		return nil, nil, err
	}
	logOf := make(map[string]models.RequestLog, len(logs))
	for _, l := range logs {
		logOf[l.ID] = l
	}
	lost := map[string]*Loss{}
	for _, rec := range kept { // newest first
		entry := logOf[rec.RequestID]
		seen := map[key]bool{}
		for _, a := range entry.UpstreamTimings {
			k := key{a.Provider, a.Model, rec.ClientModel, a.Status}
			if a.Skipped || a.Error == "" && a.Status < 400 || a.Provider == rec.Provider && a.Model == rec.UpstreamModel || seen[k] {
				continue
			}
			seen[k] = true
			if k.status == 0 {
				k.status = 502 // it never answered
			}
			row := note(k)
			row.Recovered++
			if row.LastID < rec.ID {
				row.LastID, row.RequestID, row.Error = rec.ID, rec.RequestID, a.Error
			}
		}
		for _, c := range entry.Conversion {
			if c.Action != ir.ConversionDropped || !isContent(c.Field) {
				continue
			}
			row := lost[c.Field]
			if row == nil {
				row = &Loss{Field: c.Field, Reason: c.Reason, RequestID: rec.RequestID}
				lost[c.Field] = row
			}
			row.Requests++
		}
	}

	type answer struct {
		Provider, Model string
		LastID          uint
	}
	var answered []answer
	if err = f.rows(db).Select("provider, upstream_model AS model, MAX(id) AS last_id").Where("NOT " + failed).
		Group("1, 2").Scan(&answered).Error; err != nil {
		return nil, nil, err
	}
	for _, k := range order {
		row := byKey[k]
		row.Working = slices.ContainsFunc(answered, func(a answer) bool {
			return a.Provider == k.provider && a.Model == k.model && a.LastID > row.LastID
		})
		failures = append(failures, *row)
	}
	slices.SortFunc(failures, func(a, b Failure) int {
		return cmp.Or(cmp.Compare(b.Requests+b.Recovered, a.Requests+a.Recovered), cmp.Compare(b.LastID, a.LastID))
	})
	for _, row := range lost {
		losses = append(losses, *row)
	}
	slices.SortFunc(losses, func(a, b Loss) int {
		return cmp.Or(cmp.Compare(b.Requests, a.Requests), strings.Compare(a.Field, b.Field))
	})
	return failures, losses, nil
}

// isContent tells the parts of a request that carry its content from its settings. A tool search left
// out is no loss: the tools it would find are listed instead.
func isContent(field string) bool {
	return field != "tools.tool_search" &&
		(strings.HasPrefix(field, "tools") || strings.HasPrefix(field, "messages.") || strings.HasPrefix(field, "input."))
}
