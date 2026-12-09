package main

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"homerunding/internal/cloud"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestAccess(t *testing.T) {
	a := &app{}
	h := protect("home:8788", "test-password", a.handlerScheme("home:8788", "https"))
	for _, tc := range []struct {
		origin       string
		auth, header bool
		want         int
	}{{"", false, true, 401}, {"https://other", true, true, 403}, {"", true, false, 403}, {"https://home:8788", true, true, 200}} {
		r := httptest.NewRequest("GET", "https://home:8788/api/state", nil)
		r.Header.Set("Origin", tc.origin)
		if tc.auth {
			r.SetBasicAuth("admin", "test-password")
		}
		if tc.header {
			r.Header.Set("X-HomerunDing", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("got %d want %d", w.Code, tc.want)
		}
	}
}
func TestStoreRollback(t *testing.T) {
	if os.Getenv("TEST_LOCAL_PG") != "1" {
		t.Skip("set TEST_LOCAL_PG=1 to test the configured database in a rolled back transaction")
	}
	var cfg struct{ Database string }
	read(".local/server.json", &cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, e := pgx.Connect(ctx, cfg.Database)
	if e != nil {
		t.Fatal("database connection failed")
	}
	defer c.Close(ctx)
	tx, e := c.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	testFeedArchive(t, ctx, tx)
	s := cloud.Snapshot{At: time.Now(), Families: []cloud.Family{{ID: "integration-test", Devices: []cloud.Device{{Plan: json.RawMessage(`[]`)}}}}}
	for i := 0; i < 2; i++ {
		if _, e = tx.Exec(ctx, saveSnapshot, s.At, s.Families, s); e != nil {
			t.Fatal(e)
		}
	}
	var got *cloud.Snapshot
	if e = tx.QueryRow(ctx, "select snapshot from ding.state where singleton").Scan(&got); e != nil || got == nil || got.Families[0].ID != "integration-test" {
		t.Fatal("snapshot round trip", e)
	}
	var count int
	if e = tx.QueryRow(ctx, "select count(*) from ding.history where observed_at=$1", s.At).Scan(&count); e != nil || count != 1 {
		t.Fatal("deduplication", count, e)
	}
	for i := 0; i < 2; i++ {
		tag, e := tx.Exec(ctx, reserveCommand, "ebc3d326-024e-4bf3-90d4-4a2b24f1bdc1", "test-device", "clean", 0)
		if e != nil || tag.RowsAffected() != int64(1-i) {
			t.Fatal("reservation", e)
		}
	}
	if _, e = tx.Exec(ctx, "insert into ding.reports(family,subject,metric,period,payload) values('test','test','test','test','[]')"); e != nil {
		t.Fatal(e)
	}
}

func TestCommandOutcome(t *testing.T) {
	for _, tc := range []struct {
		action string
		err    error
		want   string
	}{
		{"plan", nil, "verified"}, {"nightOff", nil, "verified"}, {"feed", nil, "accepted"},
		{"clean", cloud.ErrUncertain, "unknown"}, {"plan", cloud.ErrUncertain, "unknown"},
		{"plan", context.Canceled, "not_sent"},
	} {
		if got := commandOutcome(tc.action, tc.err); got != tc.want {
			t.Errorf("%s got %s", tc.action, got)
		}
	}
}
