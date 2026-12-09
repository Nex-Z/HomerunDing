package main

import (
	"context"
	"time"
)

type eventDay struct{ Family, Subject, Metric, Period string }

// Yesterday is refreshed by the regular rotation. For older days, an empty
// list fetched after midnight is a valid report; a partial same-day copy is not.
func (a *app) nextMissingDay(ctx context.Context, now time.Time) input {
	now = now.In(china)
	rows, err := a.db.Query(ctx, `select family,subject,metric,period,fetched_at from ding.reports
 where metric in ('events','petEvents') and period between $1 and $2`, now.AddDate(0, 0, -6).Format(time.DateOnly), now.AddDate(0, 0, -2).Format(time.DateOnly))
	if err != nil {
		return input{}
	}
	defer rows.Close()
	done := map[eventDay]bool{}
	for rows.Next() {
		var k eventDay
		var at time.Time
		if rows.Scan(&k.Family, &k.Subject, &k.Metric, &k.Period, &at) != nil {
			return input{}
		}
		done[k] = at.In(china).Format(time.DateOnly) > k.Period
	}
	if rows.Err() != nil {
		return input{}
	}
	var pending []input
	add := func(f, id, metric, period string) {
		if id != "" && !done[eventDay{f, id, metric, period}] {
			pending = append(pending, input{Family: f, Subject: id, Metric: metric, Period: period})
		}
	}
	for offset := 6; offset >= 2; offset-- {
		period := now.AddDate(0, 0, -offset).Format(time.DateOnly)
		for _, f := range a.snapshot.Families {
			for _, d := range f.Devices {
				add(f.ID, d.Serial, "events", period)
			}
			for _, id := range f.PetIDs {
				add(f.ID, id, "petEvents", period)
			}
		}
	}
	if len(pending) == 0 {
		return input{}
	}
	// Rotate past a failing cloud record so it cannot starve the remaining days.
	next := pending[a.backfillCursor%len(pending)]
	a.backfillCursor++
	return next
}

func (a *app) markRecordedDays(ctx context.Context, b input, r *report) {
	if b.Metric == "history" {
		day, err := time.ParseInLocation(time.DateOnly, b.Period, china)
		if err != nil {
			return
		}
		rows, err := a.db.Query(ctx, `select distinct to_char(observed_at at time zone 'Asia/Shanghai','YYYY-MM-DD') as day
		from ding.history where observed_at >= $1 and observed_at < $2
		and families @> jsonb_build_array(jsonb_build_object('ID',$3::text,'Devices',
		 jsonb_build_array(jsonb_build_object('Serial',$4::text)))) order by day`,
			day.AddDate(0, 0, -6), day.AddDate(0, 0, 7), b.Family, b.Subject)
		if err != nil {
			return
		}
		defer rows.Close()
		var dates []string
		for rows.Next() {
			var date string
			if rows.Scan(&date) != nil {
				return
			}
			dates = append(dates, date)
		}
		if rows.Err() == nil {
			r.RecordedDays = dates
		}
		return
	}
	if b.Metric != "events" && b.Metric != "petEvents" {
		return
	}
	day, err := time.Parse(time.DateOnly, b.Period)
	if err != nil {
		return
	}
	// The calendar can show six dates on either side of its selected date.
	rows, err := a.db.Query(ctx, `select period from ding.reports where family=$1 and subject=$2 and metric=$3
 and period between $4 and $5 and jsonb_typeof(payload)='array' and payload<>'[]'::jsonb order by period`,
		b.Family, b.Subject, b.Metric, day.AddDate(0, 0, -6).Format(time.DateOnly), day.AddDate(0, 0, 6).Format(time.DateOnly))
	if err != nil {
		return
	}
	defer rows.Close()
	var dates []string
	for rows.Next() {
		var date string
		if rows.Scan(&date) != nil {
			return
		}
		dates = append(dates, date)
	}
	if rows.Err() == nil {
		r.RecordedDays = dates
	}
}
