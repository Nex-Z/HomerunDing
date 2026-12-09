package main

import (
	"context"
	"encoding/json"
	"homerunding/internal/cloud"
	"testing"
)

func TestVisitMatching(t *testing.T) {
	e := cloud.Event{Time: "12", Title: "如厕", Serial: "box"}
	out := supplement([]cloud.Event{e, e}, map[string][]cloud.Event{"cat": {e}}, "box")
	if len(out) != 2 || len(out[0].Pets)+len(out[1].Pets) != 0 {
		t.Fatal("ambiguous event assigned")
	}
	linked := e
	linked.UUID = "known"
	linked.Pets = []string{"current"}
	if matchEvent([]cloud.Event{e, e, linked}, linked, "box") != 2 {
		t.Fatal("exact ID must win")
	}
	out = supplement([]cloud.Event{linked}, map[string][]cloud.Event{"old": {linked}}, "box")
	if len(out) != 1 || len(out[0].Pets) != 1 || out[0].Pets[0] != "current" {
		t.Fatal("stale association")
	}
	out = supplement([]cloud.Event{e}, map[string][]cloud.Event{"B": {e}, "A": {e}}, "box")
	if len(out) != 1 || len(out[0].Pets) != 2 || out[0].Pets[0] != "A" {
		t.Fatal("shared event counted twice")
	}
}

func testSharedVisits(t *testing.T, a *app) {
	ctx := context.Background()
	a.snapshot = &cloud.Snapshot{Families: []cloud.Family{{ID: "shared", Devices: []cloud.Device{{Serial: "box"}}}}}
	for _, family := range []string{"shared", "elsewhere"} {
		names := []string{"A", "B"}
		if family != "shared" {
			names = []string{"private", "other"}
		}
		events := []cloud.Event{{Time: "12", Title: "如厕", Pets: names, Serial: "box"}}
		if _, err := a.db.Exec(ctx, "insert into ding.reports(family,subject,metric,period,payload) values($1,'box','events','2030-02-01',$2)", family, events); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := json.Marshal([]cloud.Event{{Time: "12", Title: "如厕", Serial: "box"}, {Time: "12", Title: "如厕", Serial: "other"}})
	r := report{Rows: raw}
	a.enrichTimeline(ctx, input{Family: "shared", Subject: "pet", Period: "2030-02-01", Metric: "petEvents"}, &r)
	var events []cloud.Event
	if json.Unmarshal(r.Rows, &events) != nil || len(events) != 2 || len(events[0].Pets) != 2 || events[0].Pets[0] != "A" || len(events[1].Pets) != 0 {
		t.Fatal("wrong shared visit association")
	}
}
