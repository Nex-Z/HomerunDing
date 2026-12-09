package main

import (
	"context"
	"encoding/json"
	"homerunding/internal/cloud"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEvidenceWindow(t *testing.T) {
	start := time.Date(2030, 1, 1, 23, 58, 0, 0, china)
	calls := 0
	read := func(_ context.Context, b input) (report, error) {
		calls++
		if b.Subject != "box" || b.Metric != "events" || b.Family != "home" {
			t.Fatal("scope")
		}
		var rows []cloud.Event
		warning := ""
		switch b.Period {
		case "2030-01-01":
			rows = []cloud.Event{{Time: "2030-01-01 23:57:59", Title: "early"}, {Time: "2030-01-01 23:58:00", Title: "start"}, {Time: "2030-01-01 23:58:10", Serial: "other", Title: "foreign"}}
		case "2030-01-02":
			warning = "cached"
			rows = []cloud.Event{{Time: "2030-01-02 00:13:01", Title: "late"}, {Time: "2030-01-02 00:13:00", Title: "end"}, {Time: "2030-01-02 00:01:00", Title: "automatic"}}
		default:
			t.Fatal("wrong day")
		}
		raw, _ := json.Marshal(rows)
		return report{Rows: raw, Warning: warning}, nil
	}
	b := input{Family: "home", Subject: "box"}
	r := evidenceWindow(context.Background(), b, start.UTC(), start.Add(time.Minute).UTC(), read)
	if calls != 1 || !r.Pending || r.Incomplete || len(r.Events) != 1 || r.Events[0].Title != "start" {
		t.Fatal(r)
	}
	r = evidenceWindow(context.Background(), b, start.UTC(), start.Add(time.Hour).UTC(), read)
	if calls != 3 || r.Pending || !r.Incomplete || len(r.Events) != 3 || r.Events[1].Title != "automatic" || r.Events[2].Title != "end" {
		t.Fatal(r)
	}
}

func testReviewStore(t *testing.T, a *app) {
	ctx := context.Background()
	a.token = "test"
	a.snapshot = &cloud.Snapshot{Families: []cloud.Family{{ID: "home", Devices: []cloud.Device{{Serial: "box"}, {Serial: "other"}}}}}
	const id = "11111111-1111-4111-8111-111111111111"
	if _, err := a.db.Exec(ctx, "insert into ding.commands(request_id,device,action,portions,outcome) values($1,'box','clean',0,'accepted')", id); err != nil {
		t.Fatal(err)
	}
	b := input{Family: "home", Subject: "box", RequestID: id, Value: "done", Confirm: true}
	for _, bad := range []func(*input){func(x *input) { x.Subject = "other" }, func(x *input) { x.Family = "other" }, func(x *input) { x.Confirm = false }, func(x *input) { x.Value = "verified" }, func(x *input) { x.Version = 1 }} {
		x := b
		bad(&x)
		if _, err := a.saveReview(ctx, x); err == nil {
			t.Fatal("invalid review accepted")
		}
	}
	if _, err := a.saveReview(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err := a.saveReview(ctx, b); err == nil {
		t.Fatal("stale update")
	}
	b.Version = 1
	b.Value = "unclear"
	if _, err := a.saveReview(ctx, b); err != nil {
		t.Fatal(err)
	}
	a.publish()
	w := httptest.NewRecorder()
	if err := a.commands(ctx, b, w); err != nil {
		t.Fatal(err)
	}
	var logs []struct {
		ID, Outcome string
		Review      commandReview
	}
	if json.Unmarshal(w.Body.Bytes(), &logs) != nil || len(logs) != 1 || logs[0].ID != id || logs[0].Outcome != "accepted" || logs[0].Review.Result != "unclear" || logs[0].Review.Version != 2 {
		t.Fatal("review or transport outcome lost")
	}

	if _, err := a.db.Exec(ctx, `insert into ding.commands(request_id,device,action,portions,outcome,sent_at)
 select md5('page'||i)::uuid,'box','plan',0,'unknown','2020-01-01' from generate_series(1,31)i`); err != nil {
		t.Fatal(err)
	}
	type entry struct {
		ID      string
		HasMore bool
		Outcome string
		Review  commandReview
	}
	page := func(before string) []entry {
		w := httptest.NewRecorder()
		if err := a.commands(ctx, input{Family: "home", Subject: "box", BeforeID: before}, w); err != nil {
			t.Fatal(err)
		}
		var rows []entry
		if json.Unmarshal(w.Body.Bytes(), &rows) != nil {
			t.Fatal("invalid page")
		}
		return rows
	}
	first := page("")
	if len(first) != 30 || !first[29].HasMore {
		t.Fatal("missing cursor")
	}
	rest := page(first[29].ID)
	if len(rest) != 2 || rest[1].HasMore {
		t.Fatal("wrong last page")
	}
	seen := map[string]bool{}
	for _, row := range append(first, rest...) {
		if seen[row.ID] {
			t.Fatal("duplicate across pages")
		}
		seen[row.ID] = true
	}
	b.RequestID = rest[0].ID
	b.Version = 0
	b.Value = "done"
	if _, err := a.evidence(ctx, b); err == nil {
		t.Fatal("settings have no physical evidence")
	}
	if _, err := a.saveReview(ctx, b); err != nil {
		t.Fatal(err)
	}
	row := page(first[29].ID)[0]
	if row.Outcome != "unknown" || row.Review.Result != "done" {
		t.Fatal("manual review replaced original outcome")
	}
	if _, err := a.db.Exec(ctx, "update ding.commands set outcome='verified' where request_id=$1", b.RequestID); err != nil {
		t.Fatal(err)
	}
	b.Version = 1
	if _, err := a.saveReview(ctx, b); err == nil {
		t.Fatal("accepted review for verified setting")
	}
	intent := input{Family: "home", Subject: "other", Action: "plan", RequestID: "44444444-4444-4444-8444-444444444444", Meals: []cloud.Meal{{Time: "08:00", Mask: 65, Portions: 3}}}
	if err := a.reserve(ctx, intent, "other", "plan", time.Now()); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	if err := a.commands(ctx, intent, w); err != nil {
		t.Fatal(err)
	}
	var requested []struct{ Intent []string }
	if json.Unmarshal(w.Body.Bytes(), &requested) != nil || len(requested) != 1 || len(requested[0].Intent) != 1 || requested[0].Intent[0] != "08:00 · 周一、日 · 3 份 · 关闭" {
		t.Fatal("lost requested settings")
	}
	a.token = ""
	a.publish()
	if err := a.commands(ctx, b, httptest.NewRecorder()); err == nil {
		t.Fatal("logs visible after logout")
	}
}

func TestCommandIntent(t *testing.T) {
	night := input{Action: "nightWindow", Night: cloud.NightEdit{Start: "22:00", End: "08:00"}}
	if got := commandIntent(night); len(got) != 1 || got[0] != "22:00 至 次日 08:00" {
		t.Fatal(got)
	}
	night.Night.End = "unexpected"
	if commandIntent(night) != nil {
		t.Fatal("unrecognized input retained")
	}
	if got := commandIntent(input{Action: "cleanPlan", Clear: true}); len(got) != 1 || got[0] != "清空定时清理计划" {
		t.Fatal(got)
	}
}
