package main

import (
	"context"
	"encoding/json"
	"errors"
	"homerunding/internal/cloud"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSyncNotice(t *testing.T) {
	start := time.Now()
	for _, tc := range []struct {
		name           string
		recovery, fail bool
		want           int
	}{
		{"only interruption", false, false, 1}, {"both", true, false, 2}, {"offline until recovery", false, true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := barkState{Key: "test", Rules: rules{Enabled: true, SyncInterrupted: true, Recovery: tc.recovery}}
			var titles []string
			failed := tc.fail
			send := func(_ context.Context, _, _, title, body string) error {
				titles = append(titles, title)
				if failed {
					return errors.New("network")
				}
				if strings.Contains(title, "已恢复") && !strings.Contains(body, "26 分钟") {
					t.Fatal(body)
				}
				return nil
			}
			poll := func(min int, ok bool) {
				b.observeSync(context.Background(), [32]byte{1}, start.Add(time.Duration(min)*time.Minute), ok, send)
			}
			poll(-5, false)
			poll(-1, true)
			poll(0, false)
			poll(9, false)
			if len(titles) != 0 {
				t.Fatal("short outage")
			}
			poll(10, false)
			poll(24, false)
			if len(titles) != 1 {
				t.Fatal("retry too early")
			}
			poll(25, false)
			failed = false
			poll(26, true)
			poll(27, true)
			if len(titles) != tc.want || b.Outage != (syncNotice{}) {
				t.Fatal(titles)
			}
		})
	}
}

func TestSyncRecoveryRetry(t *testing.T) {
	b := barkState{Key: "test", Rules: rules{Enabled: true, SyncInterrupted: true}}
	start := time.Now()
	calls := 0
	send := func(context.Context, string, string, string, string) error { calls++; return errors.New("offline") }
	for _, min := range []int{0, 10, 11, 25, 26, 1451} {
		b.observeSync(context.Background(), [32]byte{1}, start.Add(time.Duration(min)*time.Minute), min > 10, send)
	}
	if calls != 3 || b.Outage != (syncNotice{}) {
		t.Fatal(calls, b.Outage)
	}
}

func testSyncStore(t *testing.T, a *app) {
	ctx := context.Background()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	b := barkState{Key: "test", Rules: rules{Enabled: true, SyncInterrupted: true, Recovery: true}}
	if err = a.saveBark(ctx, tx, b); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = a.session(ctx, "same"); err != nil {
		t.Fatal(err)
	}
	calls := 0
	send := func(context.Context, string, string, string, string) error { calls++; return nil }
	now := time.Now()
	a.checkSyncNotice(false, now, send)
	restart := &app{db: a.db, box: a.box, token: "same"}
	restart.checkSyncNotice(false, now.Add(10*time.Minute), send)
	restart.checkSyncNotice(false, now.Add(11*time.Minute), send)
	if calls != 1 {
		t.Fatal("restart lost or duplicated interruption")
	}
	if err = a.session(ctx, "same"); err != nil {
		t.Fatal(err)
	}
	a.checkSyncNotice(true, now.Add(12*time.Minute), send)
	if calls != 1 {
		t.Fatal("new login replayed recovery")
	}

	// Exercise the normal successful sync notification path, including row lock
	// release and the HTTPS Bark response. Never contact a real push endpoint.
	var received atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if json.NewDecoder(r.Body).Decode(&payload) != nil || !strings.Contains(payload["title"], "同步已恢复") {
			t.Error("unexpected recovery payload")
		}
		received.Add(1)
		w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()
	t.Setenv("HOMERUN_BARK_SERVER", srv.URL)
	old := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = old }()
	a.checkSyncNotice(false, now.Add(20*time.Minute), send)
	a.checkSyncNotice(false, now.Add(30*time.Minute), send)
	a.snapshot = &cloud.Snapshot{At: now.Add(31 * time.Minute)}
	a.notify()
	a.snapshot.At = now.Add(32 * time.Minute)
	a.notify()
	if received.Load() != 1 || a.problem != "" {
		t.Fatal("recovery delivery", received.Load(), a.problem)
	}
}
