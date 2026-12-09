package main

import (
	"context"
	"homerunding/internal/cloud"
	"testing"
	"time"
)

func testCalendarStore(t *testing.T, a *app) {
	ctx := context.Background()
	now := time.Date(2030, 1, 3, 0, 10, 0, 0, china)
	a.snapshot = &cloud.Snapshot{Families: []cloud.Family{{ID: "calendar", Devices: []cloud.Device{{Serial: "box"}}, PetIDs: []string{"pet"}}}}
	first := a.nextMissingDay(ctx, now.UTC())
	if first.Period != "2029-12-28" || first.Metric != "events" {
		t.Fatal("wrong local boundary")
	}
	if n := a.nextMissingDay(ctx, now); n.Subject == first.Subject && n.Period == first.Period {
		t.Fatal("failed day starves remaining jobs")
	}
	save := func(f, id, metric, period, data string, at time.Time) {
		t.Helper()
		if _, err := a.db.Exec(ctx, `insert into ding.reports(family,subject,metric,period,payload,fetched_at) values($1,$2,$3,$4,$5::jsonb,$6)
 on conflict(family,subject,metric,period) do update set payload=excluded.payload,fetched_at=excluded.fetched_at`, f, id, metric, period, data, at); err != nil {
			t.Fatal(err)
		}
	}
	save("calendar", "box", "events", first.Period, "[{}]", now.AddDate(0, 0, -6))
	save("different", "box", "events", "2030-01-02", "[{}]", now)
	save("calendar", "pet", "petEvents", "2030-01-02", "[{}]", now)
	for i := 0; i < 10; i++ {
		n := a.nextMissingDay(ctx, now)
		if n.Metric == "" {
			t.Fatal("missed a partial day")
		}
		data := "[]"
		if n.Period == first.Period {
			data = "[{}]"
		}
		save(n.Family, n.Subject, n.Metric, n.Period, data, now)
	}
	if n := a.nextMissingDay(ctx, now); n.Metric != "" {
		t.Fatal("completed days fetched again")
	}
	var r report
	a.markRecordedDays(ctx, input{Family: "calendar", Subject: "box", Metric: "events", Period: "2030-01-03"}, &r)
	if len(r.RecordedDays) != 1 || r.RecordedDays[0] != first.Period {
		t.Fatal(r.RecordedDays)
	}
}
