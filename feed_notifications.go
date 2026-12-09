package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"homerunding/internal/cloud"
)

// Kept inside the encrypted Bark configuration, under the same transaction lock
// as delivery. Event time, not insertion time, excludes historical backfills.
type feedCheckpoint struct {
	Since time.Time
	Seen  map[string]time.Time
}

func (b *barkState) configureFeed(next rules, now time.Time, changedDestination bool) {
	if !next.Enabled || !next.FeedIssues {
		b.FeedCheckpoint = feedCheckpoint{}
	} else if changedDestination || !b.Rules.Enabled || !b.Rules.FeedIssues || b.FeedCheckpoint.Since.IsZero() {
		b.FeedCheckpoint = feedCheckpoint{Since: now}
	}
}

func (b *barkState) feedMessages(ctx context.Context, tx pgx.Tx, s *cloud.Snapshot, now time.Time) ([]string, error) {
	if !b.Rules.FeedIssues {
		return nil, nil
	}
	if b.FeedCheckpoint.Since.IsZero() {
		b.FeedCheckpoint.Since = now
	}
	now = now.In(china)
	cutoff := now.Add(-24 * time.Hour)
	// Copy instead of mutating the saved checkpoint so failed pushes can retry.
	next := feedCheckpoint{Since: b.FeedCheckpoint.Since, Seen: map[string]time.Time{}}
	for key, at := range b.FeedCheckpoint.Seen {
		if !at.Before(cutoff) {
			next.Seen[key] = at
		}
	}
	var messages []string
	for _, f := range s.Families {
		for _, d := range f.Devices {
			if !d.IsFeeder() || d.Serial == "" {
				continue
			}
			rows, err := tx.Query(ctx, `select payload from ding.reports where family=$1 and subject=$2 and metric='events' and period in ($3,$4)`, f.ID, d.Serial, now.Format(time.DateOnly), cutoff.Format(time.DateOnly))
			if err != nil {
				return nil, err
			}
			var events []cloud.Event
			for rows.Next() {
				var part []cloud.Event
				if err := rows.Scan(&part); err != nil {
					rows.Close()
					return nil, err
				}
				events = append(events, part...)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			if msg := next.collect(f.ID, d, events, now); msg != "" {
				messages = append(messages, msg)
			}
		}
	}
	b.FeedCheckpoint = next
	return messages, nil
}

func (p *feedCheckpoint) collect(family string, d cloud.Device, events []cloud.Event, now time.Time) string {
	var latest time.Time
	var detail string
	count := 0
	for _, e := range events {
		if !e.FeedIssue || (e.Serial != "" && e.Serial != d.Serial) {
			continue
		}
		at, err := time.ParseInLocation(time.DateTime, e.Time, china)
		if err != nil || !at.After(p.Since) || at.Before(now.Add(-24*time.Hour)) || at.After(now) {
			continue
		}
		id := "id:" + e.ID
		if e.ID == "" {
			id = "event:" + e.Time + "/" + e.Title
		}
		key := family + "/" + d.Serial + "/" + at.Format(time.DateOnly) + "/" + id
		if _, ok := p.Seen[key]; ok {
			continue
		}
		p.Seen[key] = at
		count++
		if !at.Before(latest) {
			latest = at
			detail = e.Title
		}
	}
	if count == 0 {
		return ""
	}
	summary := ""
	if count > 1 {
		summary = fmt.Sprintf("新增 %d 条异常，最近一次 ", count)
	}
	return fmt.Sprintf("%s · %s%s %s", d.Name, summary, latest.Format("01-02 15:04"), detail)
}
