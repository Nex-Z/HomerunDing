package main

import (
	"context"
	"encoding/json"
	"errors"
	"homerunding/internal/cloud"
	"sort"
	"time"
)

// A household observation is a separate local report keyed by command UUID.
// It must never change the transport outcome or release the deduplication lock.
type commandReview struct {
	Result  string
	Version int
	At      time.Time
}
type nearbyEvent struct{ Time, Title string }
type commandEvidence struct {
	Events     []nearbyEvent
	Incomplete bool
	Pending    bool
}

func (a *app) reviewTarget(ctx context.Context, b input, physicalOnly bool) (time.Time, error) {
	d, ok := a.lookup(b)
	invalid := errors.New("找不到可核对的本机操作，请重新打开日志")
	if !ok || d.Serial == "" || b.Metric != "" {
		return time.Time{}, invalid
	}
	var at time.Time
	err := a.db.QueryRow(ctx, `select sent_at from ding.commands where request_id::text=$1 and device=$2
 and ((action in ('feed','clean','fill') and outcome in ('accepted','unknown')) or (not $3::boolean and outcome='unknown'))`, b.RequestID, d.Serial, physicalOnly).Scan(&at)
	if err != nil {
		return time.Time{}, invalid
	}
	return at.In(china).Truncate(time.Second), nil
}
func (a *app) saveReview(ctx context.Context, b input) (commandReview, error) {
	var empty commandReview
	if !b.Confirm || b.Version < 0 || b.Version > 1000000 || (b.Value != "done" && b.Value != "failed" && b.Value != "unclear") {
		return empty, errors.New("请选择现场核对结果")
	}
	if _, err := a.reviewTarget(ctx, b, false); err != nil {
		return empty, err
	}
	next := commandReview{Result: b.Value, Version: b.Version + 1, At: time.Now().UTC()}
	raw, _ := json.Marshal(next)
	q := `insert into ding.reports(family,subject,metric,period,payload,fetched_at)
 values($1,$2,'commandReview',$3,$4,now()) on conflict do nothing`
	args := []any{b.Family, b.Subject, b.RequestID, raw}
	if b.Version != 0 {
		q = `update ding.reports set payload=$4,fetched_at=now() where family=$1 and subject=$2 and metric='commandReview' and period=$3 and (payload->>'Version')::int=$5`
		args = append(args, b.Version)
	}
	tag, err := a.db.Exec(ctx, q, args...)
	if err != nil {
		return empty, errors.New("本地核对记录保存失败")
	}
	if tag.RowsAffected() != 1 {
		return empty, errors.New("其他页面已更新核对结果，请收起日志再打开")
	}
	return next, nil
}
func collectNearby(events []cloud.Event, serial string, start, end time.Time) []nearbyEvent {
	var out []nearbyEvent
	for _, ev := range events {
		if ev.Serial != "" && ev.Serial != serial {
			continue
		}
		at, err := time.ParseInLocation(time.DateTime, ev.Time, china)
		if err != nil || at.Before(start) || at.After(end) || ev.Title == "" {
			continue
		}
		out = append(out, nearbyEvent{ev.Time, ev.Title})
	}
	return out
}
func (a *app) evidence(ctx context.Context, b input) (commandEvidence, error) {
	start, err := a.reviewTarget(ctx, b, true)
	if err != nil {
		return commandEvidence{}, err
	}
	// A window can span midnight. Never combine reports across sessions.
	generation, token := a.generation, a.token
	read := func(ctx context.Context, query input) (report, error) {
		if generation != a.generation || token != a.token {
			return report{}, errReportChanged
		}
		return a.report(ctx, query)
	}
	result := evidenceWindow(ctx, b, start, time.Now(), read)
	if generation != a.generation || token != a.token {
		return commandEvidence{}, errReportChanged
	}
	return result, nil
}
func evidenceWindow(ctx context.Context, b input, start, now time.Time, read func(context.Context, input) (report, error)) commandEvidence {
	out := commandEvidence{Events: []nearbyEvent{}}
	start = start.In(china)
	now = now.In(china)
	end := start.Add(15 * time.Minute)
	if now.Before(end) {
		out.Pending = true
		end = now
	}
	// Read both days for a late-night command. The normal report path merges
	// locally archived events and falls back to them if the cloud is unavailable.
	for day := start; day.Format(time.DateOnly) <= end.Format(time.DateOnly); day = day.AddDate(0, 0, 1) {
		r, err := read(ctx, input{Family: b.Family, Subject: b.Subject, Metric: "events", Period: day.Format(time.DateOnly)})
		var events []cloud.Event
		if err != nil || json.Unmarshal(r.Rows, &events) != nil {
			out.Incomplete = true
			continue
		}
		if r.Warning != "" {
			out.Incomplete = true
		}
		out.Events = append(out.Events, collectNearby(events, b.Subject, start, end)...)
	}
	sort.SliceStable(out.Events, func(i, j int) bool { return out.Events[i].Time < out.Events[j].Time })
	return out
}
