package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExpiryDelivery(t *testing.T) {
	now := time.Now()
	b := barkState{Key: "test", Rules: rules{Enabled: true, SessionExpired: true}, Expiry: expiryNotice{Revision: 7, At: now, Pending: true}}
	calls := 0
	send := func(_ context.Context, _, _, _, body string) error {
		calls++
		if body != expiryText {
			t.Fatal("unexpected body")
		}
		if calls == 1 {
			return errors.New("offline")
		}
		return nil
	}
	check := func(rev int64, at time.Time, want bool) {
		t.Helper()
		if b.deliverExpiry(context.Background(), rev, at, send) != want {
			t.Fatal("unexpected delivery")
		}
	}
	check(8, now, false)
	check(7, now.Add(24*time.Hour), false)
	b.Rules.SessionExpired = false
	check(7, now, false)
	b.Rules.SessionExpired = true
	check(7, now, true)
	raw, _ := json.Marshal(b)
	b = barkState{}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	check(7, now.Add(14*time.Minute), false)
	check(7, now.Add(15*time.Minute), true)
	check(7, now.Add(time.Hour), false)
	if calls != 2 || b.Expiry.Pending {
		t.Fatal("retry or deduplication failed")
	}
}

// Only an explicitly supplied empty disposable database is accepted.
func TestIsolatedExpiryStore(t *testing.T) {
	dsn := os.Getenv("TEST_EMPTY_PG")
	if dsn == "" {
		t.Skip("requires an empty disposable PostgreSQL database")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("database unavailable")
	}
	defer db.Close()
	var empty bool
	if db.QueryRow(ctx, "select to_regnamespace('ding') is null").Scan(&empty) != nil || !empty {
		t.Fatal("refusing an existing ding schema")
	}
	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(schema)); err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(make([]byte, 32))
	box, _ := cipher.NewGCMWithRandomNonce(block)
	a := &app{db: db, box: box}
	t.Run("sync notices", func(t *testing.T) { testSyncStore(t, &app{db: db, box: box}) })
	t.Run("shared visits", func(t *testing.T) { testSharedVisits(t, &app{db: db}) })
	t.Run("calendar archive", func(t *testing.T) { testCalendarStore(t, &app{db: db, box: box}) })
	t.Run("device observations", func(t *testing.T) { testHistoryStore(t, &app{db: db, box: box}) })
	t.Run("command reservations", func(t *testing.T) { testCommandGuard(t, &app{db: db, box: box}) })
	t.Run("local reports", func(t *testing.T) { testLocalReport(t, &app{db: db}) })
	t.Run("command flow", func(t *testing.T) { testCommandFlow(t, &app{db: db, box: box}) })
	t.Run("command reviews", func(t *testing.T) { testReviewStore(t, &app{db: db, box: box}) })
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	b := barkState{Key: "local-test", Rules: rules{Enabled: true, SessionExpired: true}}
	if err = a.saveBark(ctx, tx, b); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = a.session(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if err = a.expireSession(); err != nil {
		t.Fatal(err)
	}
	calls := 0
	send := func(context.Context, string, string, string, string) error { calls++; return nil }
	for range 2 {
		restart := &app{db: db, box: box, checkExpiry: true}
		restart.checkSessionNotice(send)
		if !strings.Contains(restart.problem, expiryText) || restart.checkExpiry {
			t.Fatal("missing or pending expiry after delivery")
		}
	}
	if calls != 1 {
		t.Fatal("duplicate or missing reminder")
	}
	if err = a.session(ctx, "second"); err != nil {
		t.Fatal(err)
	}
	if err = a.expireSession(); err != nil {
		t.Fatal(err)
	}
	if err = a.session(ctx, "third"); err != nil {
		t.Fatal(err)
	}
	if err = a.session(ctx, ""); err != nil {
		t.Fatal(err)
	}
	restart := &app{db: db, box: box, checkExpiry: true}
	restart.checkSessionNotice(send)
	if calls != 1 || restart.problem != "" || restart.checkExpiry {
		t.Fatal("voluntary logout replayed stale notice")
	}
}
