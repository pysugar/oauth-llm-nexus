package usage

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"gorm.io/gorm"
)

func TestSummarizeByTime(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.UsageRecord{}, &models.ClientKey{}); err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// 15:50 and 16:10 UTC are the two sides of midnight in Shanghai, and of an hour in Kolkata's :30.
	for i, r := range []models.UsageRecord{
		{TS: at("2026-12-20T15:50:00Z").UnixMilli(), Status: 200, TTFTMS: 100, OutputTokens: 10},
		{TS: at("2026-12-20T16:10:00Z").UnixMilli(), Status: 200, TTFTMS: 900, OutputTokens: 20},
		{TS: at("2026-12-20T16:40:00Z").UnixMilli(), Status: 502, Error: "x"},
	} {
		r.Provider = "p"
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(i, err)
		}
	}
	zone := func(name string) *time.Location {
		z, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	q := Query{GroupBy: "day", Zone: zone("Asia/Shanghai"), Filter: Filter{From: at("2026-12-18T16:00:00Z"), To: at("2026-12-21T01:00:00Z")}}
	sum, err := Summarize(db, q, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, r := range sum.Rows {
		got = append(got, r.Requests, r.Errors)
	}
	if len(sum.Rows) != 3 || sum.Rows[0].Key != "2026-12-19" || sum.Rows[2].Start != at("2026-12-20T16:00:00Z").UnixMilli() ||
		got[0] != 0 || got[2] != 1 || got[4] != 2 || got[5] != 1 {
		t.Fatalf("days: %+v", sum.Rows)
	}
	if sum.Total.TTFTP50 != 100 || sum.Total.Errors != 1 || sum.Rows[2].TTFTP95 != 900 || sum.Rows[2].Output != 20 {
		t.Fatalf("totals: %+v", sum)
	}

	q.GroupBy, q.Zone, q.From, q.To = "hour", zone("Asia/Kolkata"), at("2026-12-20T15:30:00Z"), at("2026-12-20T17:00:00Z")
	if sum, err = Summarize(db, q, nil); err != nil || len(sum.Rows) != 2 || sum.Rows[0].Requests != 2 || sum.Rows[1].Errors != 1 ||
		sum.Rows[1].Start != at("2026-12-20T16:30:00Z").UnixMilli() {
		t.Fatalf("hours: %+v %v", sum.Rows, err)
	}

	// A target is a backend and its own model name, whatever the client called it.
	for _, r := range []models.UsageRecord{
		{Provider: "p", ClientModel: "writer", UpstreamModel: "org/m-1"}, {Provider: "p", ClientModel: "org/m-1"}, {Provider: "q", ClientModel: "writer", UpstreamModel: "org/m-1"},
	} {
		r.TS, r.Status = at("2026-12-10T00:00:00Z").UnixMilli(), 200
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	targets := Query{GroupBy: "target", Filter: Filter{From: at("2026-12-09T00:00:00Z"), To: at("2026-12-11T00:00:00Z")}}
	if sum, err = Summarize(db, targets, nil); err != nil || len(sum.Rows) != 2 || sum.Rows[0].Key != "p/org/m-1" || sum.Rows[0].Requests != 2 || sum.Rows[1].Key != "q/org/m-1" {
		t.Fatalf("targets: %+v %v", sum.Rows, err)
	}
	targets.Upstream, targets.Provider = "org/m-1", "p"
	if rows, err := List(db, targets.Filter, 0, 10); err != nil || len(rows) != 2 {
		t.Fatalf("calls of a target: %+v %v", rows, err)
	}

	q.GroupBy, q.From = "status", at("2026-12-20T00:00:00Z")
	if sum, err = Summarize(db, q, nil); err != nil || len(sum.Rows) != 2 || sum.Rows[0].Key != "200" {
		t.Fatalf("statuses: %+v %v", sum.Rows, err)
	}
}
