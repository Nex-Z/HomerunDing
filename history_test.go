package main

import (
	"context"
	"encoding/json"
	"homerunding/internal/cloud"
	"testing"
	"time"
)

func testHistoryStore(t *testing.T, a *app) {
	ctx := context.Background()
	start := time.Date(2031, 2, 2, 0, 0, 0, 0, china)
	tx, err := a.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, offset := range []int{-1, 0, 1} {
		s := cloud.Snapshot{At: start.Add(time.Duration(offset) * time.Minute).UTC(), Families: []cloud.Family{{ID: "stable"}}}
		if _, err := tx.Exec(ctx, saveSnapshot, s.At, s.Families, s); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := tx.QueryRow(ctx, "select count(*) from ding.history where observed_at between $1 and $2", start.Add(-time.Minute), start.Add(time.Minute)).Scan(&count); err != nil || count != 2 {
		t.Fatal("expected one initial observation per Shanghai day", count, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		minute                   int
		family, device, settings string
	}{
		{-1, "other", "feed", "{}"},
		{0, "home", "feed", `{"OutPutSensorStatus":"Normal"}`},
		{1, "home", "feed", `{"OutPutSensorStatus":"Normal"}`},
		{2, "home", "feed", `{"OutPutSensorStatus":"Block"}`},
		{3, "home", "feed", `{"OutPutSensorStatus":"Block"}`},
		{4, "home", "feed", "{}"},
		{1440, "home", "other", "{}"},
		{2880, "home", "feed", "{}"},
	} {
		_, err := a.db.Exec(ctx, `insert into ding.history(observed_at,families) values($1,$2::jsonb)`, start.Add(time.Duration(v.minute)*time.Minute),
			`[{"ID":"`+v.family+`","Devices":[{"Serial":"`+v.device+`","Status":"1","Settings":`+v.settings+`}]}]`)
		if err != nil {
			t.Fatal(err)
		}
	}
	b := input{Family: "home", Subject: "feed", Metric: "history", Period: "2031-02-02"}
	r, err := a.history(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	var rows []observation
	if json.Unmarshal(r.Rows, &rows) != nil || len(rows) != 3 {
		t.Fatal(string(r.Rows))
	}
	if rows[2].Time != "2031-02-02 00:00:00" || rows[1].Time != "2031-02-02 00:02:00" || rows[1].Changes[0].Value != "正常 → 遮挡" || rows[0].Changes[0].Value != "遮挡 → 未记录" {
		t.Fatal(rows)
	}
	a.markRecordedDays(ctx, b, &r)
	if len(r.RecordedDays) != 2 || r.RecordedDays[0] != b.Period || r.RecordedDays[1] != "2031-02-04" {
		t.Fatal(r.RecordedDays)
	}
}
