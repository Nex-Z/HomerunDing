package main

import (
	"context"
	"homerunding/internal/cloud"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testLocalReport(t *testing.T, a *app) {
	a.token = "test"
	a.snapshot = &cloud.Snapshot{Families: []cloud.Family{{ID: "cache", PetIDs: []string{"pet"}}}}
	a.publish()
	_, err := a.db.Exec(context.Background(), `insert into ding.reports(family,subject,metric,period,fetched_at,payload) values('cache','pet','weight','day',now(),'[{"Value":3}]')`)
	if err != nil {
		t.Fatal(err)
	}
	query := func(family, metric, period string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/report-cache", strings.NewReader(`{"family":"`+family+`","subject":"pet","metric":"`+metric+`","period":"`+period+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-HomerunDing", "1")
		w := httptest.NewRecorder()
		a.api(w, req)
		return w
	}
	a.mu.Lock()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- query("cache", "weight", "day") }()
	select {
	case w := <-done:
		a.mu.Unlock()
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Value") {
			t.Fatal(w.Body.String())
		}
	case <-time.After(2 * time.Second):
		a.mu.Unlock()
		t.Fatal("local read waited for cloud lock")
	}
	if w := query("cache", "weight", "month"); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "null" {
		t.Fatal("missing copy must not imply empty data")
	}
	for _, x := range [][3]string{{"other", "weight", "day"}, {"cache", "review", "day"}, {"cache", "weight", "bad"}, {"cache", "events", "2026-01-01"}} {
		if query(x[0], x[1], x[2]).Code != 400 {
			t.Fatal(x)
		}
	}
	a.token = ""
	a.publish()
	if query("cache", "weight", "day").Code != 400 {
		t.Fatal("read after logout")
	}
}
