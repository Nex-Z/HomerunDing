package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"homerunding/internal/cloud"
)

func TestFeedRuleLifecycle(t *testing.T) {
	now := time.Date(2025, 1, 2, 0, 4, 0, 0, china)
	on := rules{Enabled: true, FeedIssues: true}
	b := barkState{}
	b.configureFeed(on, now, false)
	b.Rules = on
	b.configureFeed(on, now.Add(time.Minute), false)
	if !b.FeedCheckpoint.Since.Equal(now) {
		t.Fatal("unrelated edit lost checkpoint")
	}
	b.configureFeed(on, now.Add(time.Minute), true)
	if !b.FeedCheckpoint.Since.After(now) {
		t.Fatal("new destination needs fresh checkpoint")
	}
	b.configureFeed(rules{}, now, false)
	if !b.FeedCheckpoint.Since.IsZero() {
		t.Fatal("disabled rule retained checkpoint")
	}
}

func testFeedArchive(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()
	now := time.Date(2025, 1, 2, 0, 4, 0, 0, china)
	d := cloud.Device{Serial: "test-feed", Category: "feeder", Name: "厨房"}
	s := &cloud.Snapshot{Families: []cloud.Family{{ID: "test-feed-family", Devices: []cloud.Device{d}}}}
	put := func(family, day string, events []cloud.Event) {
		raw, _ := json.Marshal(events)
		_, err := tx.Exec(ctx, `insert into ding.reports(family,subject,metric,period,payload) values($1,$2,'events',$3,$4)`, family, d.Serial, day, raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	put("test-feed-family", "2025-01-01", []cloud.Event{
		{ID: "old", Time: "2025-01-01 18:00:00", FeedIssue: true},
		{ID: "a", Time: "2025-01-01 23:59:00", FeedIssue: true},
	})
	today := []cloud.Event{
		{ID: "ok", Time: "2025-01-02 00:01:00"},
		{ID: "b", Time: "2025-01-02 00:02:00", FeedIssue: true, Title: "未出"},
		{ID: "b", Time: "2025-01-02 00:02:00", FeedIssue: true, Title: "未出"},
		{ID: "future", Time: "2025-01-02 01:02:00", FeedIssue: true},
		{ID: "bad", Time: "invalid", FeedIssue: true},
	}
	put("test-feed-family", "2025-01-02", today)
	put("another-family", "2025-01-02", today)
	b := barkState{Rules: rules{Enabled: true, FeedIssues: true}, FeedCheckpoint: feedCheckpoint{Since: now.Add(-10 * time.Minute)}}
	original := b.FeedCheckpoint
	check := func(want int) {
		t.Helper()
		got, err := b.feedMessages(ctx, tx, s, now)
		if err != nil || len(got) != want || want == 1 && (!strings.Contains(got[0], "2 条") || !strings.Contains(got[0], "未出")) {
			t.Fatalf("messages %v err %v", got, err)
		}
	}
	check(1)
	b.FeedCheckpoint = original // failed delivery
	check(1)
	raw, _ := json.Marshal(b)
	b = barkState{}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	check(0)
	now = now.Add(48 * time.Hour)
	check(0)
	if len(b.FeedCheckpoint.Seen) != 0 {
		t.Fatal("expired keys retained")
	}
}
