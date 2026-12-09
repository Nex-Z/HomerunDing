package main

import (
	"context"
	"fmt"
	"homerunding/internal/cloud"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testCommandGuard(t *testing.T, a *app) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now()
	const serial = "isolated-reservation"
	old := input{Action: "feed", RequestID: "30000000-0000-4000-8000-000000000001", Confirm: true, Portions: 1}
	if err := a.reserve(ctx, old, serial, "feed", now.Add(-time.Minute)); err == nil || !strings.Contains(err.Error(), "等待过久") {
		t.Fatal(err)
	}
	if err := commandConflict(ctx, a.db, serial, ""); err != nil {
		t.Fatal("expired request consumed cooldown", err)
	}
	// Competing tabs use different UUIDs. Exactly one may pass the send boundary.
	const n = 8
	ready := make(chan struct{})
	results := make(chan string, n)
	for i := range n {
		go func() {
			<-ready
			b := old
			b.RequestID = fmt.Sprintf("40000000-0000-4000-8000-%012d", i)
			if err := a.reserve(ctx, b, serial, "feed", now); err != nil {
				if !strings.Contains(err.Error(), "秒后") {
					t.Error(err)
				}
				results <- ""
				return
			}
			results <- b.RequestID
		}()
	}
	close(ready)
	var winner string
	for range n {
		if id := <-results; id != "" {
			if winner != "" {
				t.Error("multiple dispatches")
			}
			winner = id
		}
	}
	if winner == "" {
		t.Fatal("no reservation")
	}
	if err := commandConflict(ctx, a.db, serial, winner); err == nil || !strings.Contains(err.Error(), "结果未知") {
		t.Fatal(err)
	}
	// No cloud client is installed. Both HTTP paths must stop before preflight.
	a.token = "test"
	a.snapshot = &cloud.Snapshot{At: time.Now(), Families: []cloud.Family{{ID: "home", Devices: []cloud.Device{{Serial: serial, Status: "1"}}}}}
	for _, tc := range []struct{ path, id, want string }{
		{"check-action", "", "秒后可重新检查"},
		{"action", winner, "本次未重复下发"},
	} {
		body := fmt.Sprintf(`{"family":"home","subject":%q,"action":"feed","portions":1,"confirm":true,"requestID":%q}`, serial, tc.id)
		r := httptest.NewRequest("POST", "/api/"+tc.path, strings.NewReader(body))
		r.Header.Set("X-HomerunDing", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.api(w, r)
		if w.Code != 409 || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatal(tc.path, w.Code, w.Body.String())
		}
	}
	if err := commandConflict(ctx, a.db, "other", winner); err != nil {
		t.Fatal("cross-device disclosure", err)
	}
	if _, err := a.db.Exec(ctx, "update ding.commands set outcome='accepted',sent_at=now()-interval '2 minutes' where request_id=$1", winner); err != nil {
		t.Fatal(err)
	}
	if err := commandConflict(ctx, a.db, serial, winner); err == nil || !strings.Contains(err.Error(), "已受理") {
		t.Fatal(err)
	}
	if err := a.reserve(ctx, old, serial, "feed", now); err != nil {
		t.Fatal(err)
	}
	if err := a.finishCommand(ctx, old, timelyAction("feed", now.Add(-time.Minute))); err == nil {
		t.Fatal("expired commit")
	}
	if err := commandConflict(ctx, a.db, serial, ""); err != nil {
		t.Fatal("not_sent blocked new request", err)
	}
	if err := commandConflict(ctx, a.db, serial, old.RequestID); err == nil || !strings.Contains(err.Error(), "原操作未下发") {
		t.Fatal(err)
	}
}

func TestDelayedConfirmation(t *testing.T) {
	for _, action := range []string{"feed", "fill", "clean"} {
		a := &app{}
		if err := a.act(context.Background(), input{Action: action, Confirm: true, RequestID: "test"}, time.Now().Add(-time.Minute)); err == nil || !strings.Contains(err.Error(), "等待过久") {
			t.Fatal(action, err)
		}
	}
	if timelyAction("plan", time.Now().Add(-time.Minute)) != nil {
		t.Fatal("unexpected physical timeout for plan")
	}
}
