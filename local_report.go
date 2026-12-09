package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"homerunding/internal/cloud"
	"time"
)

// Only consult the last published household. Cloud refresh and commands hold
// app.mu during network I/O, so local reads must not touch mutable session fields.
func (a *app) localView(b input) (*app, <-chan struct{}) {
	raw, changed := a.updates.current()
	var state struct {
		Connected bool
		Snapshot  *cloud.Snapshot
	}
	if json.Unmarshal(raw, &state) != nil || !state.Connected {
		return nil, changed
	}
	if _, ok := lookupSnapshot(state.Snapshot, b); !ok {
		return nil, changed
	}
	return &app{db: a.db, snapshot: state.Snapshot}, changed
}

func (a *app) localReport(ctx context.Context, b input) (*report, error) {
	invalid := errors.New("请重新选择家庭和记录")
	switch b.Metric {
	case "history", "events", "petEvents":
		if _, err := time.Parse(time.DateOnly, b.Period); err != nil {
			return nil, invalid
		}
	case "weight", "toilet", "device":
		if b.Period != "day" && b.Period != "week" && b.Period != "month" {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	view, changed := a.localView(b)
	if view == nil {
		return nil, invalid
	}
	var r report
	var err error
	if b.Metric == "history" {
		r, err = view.history(ctx, b)
	} else {
		r, err = view.savedReport(ctx, b)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, errors.New("无法读取本地记录")
	}
	view.enrichTimeline(ctx, b, &r)
	view.markRecordedDays(ctx, b, &r)
	select {
	case <-changed:
		if current, _ := a.localView(b); current == nil {
			return nil, invalid
		}
	default:
	}
	return &r, nil
}
