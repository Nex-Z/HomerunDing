package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"homerunding/internal/cloud"
)

var errReportChanged = errors.New("面板状态已更新，请重新查询")

type report struct {
	RecordedDays []string `json:",omitempty"`
	At           time.Time
	Rows         json.RawMessage
	Warning      string
}

func (a *app) fetchReport(ctx context.Context, token string, d cloud.Device, b input) (any, error) {
	switch b.Metric {
	case "petEvents":
		return a.c.PetEvents(ctx, token, b.Subject, b.Period)
	case "events":
		return a.c.Events(ctx, token, d.Serial, b.Period)
	case "weight", "toilet", "device":
		return a.c.Trend(ctx, token, b.Subject, b.Metric, b.Period)
	default:
		return nil, errors.New("不支持的统计项目")
	}
}

// Caller holds reportMu and mu. Only release mu while fetching the rows.
func (a *app) report(ctx context.Context, b input) (report, error) {
	d, ok := a.lookup(b)
	if !ok {
		return report{}, errors.New("请先同步家庭")
	}
	if b.Metric == "history" {
		return a.history(ctx, b)
	}
	token, generation := a.token, a.generation
	rows, err := readUnlocked(a, func() (any, error) {
		return a.fetchReport(ctx, token, d, b)
	})
	if _, ok := a.lookup(b); !ok || generation != a.generation || token != a.token {
		return report{}, errReportChanged
	}
	if errors.Is(err, cloud.ErrSession) {
		return report{}, err
	}
	var r report
	if err != nil {
		cached, e := a.savedReport(ctx, b)
		r = cached
		if e != nil {
			return report{}, err
		}
		r.Warning = "云端查询失败，显示上次保存的数据"
		return r, nil
	}
	if events, ok := rows.([]cloud.Event); ok {
		var prior []cloud.Event
		e := a.db.QueryRow(ctx, "select payload from ding.reports where family=$1 and subject=$2 and metric=$3 and period=$4", b.Family, b.Subject, b.Metric, b.Period).Scan(&prior)
		if e == nil {
			rows = mergeEvents(events, prior)
		}
	}
	r.At = time.Now().UTC()
	r.Rows, err = json.Marshal(rows)
	if err != nil {
		return report{}, err
	}
	_, err = a.db.Exec(ctx, `insert into ding.reports(family,subject,metric,period,fetched_at,payload) values($1,$2,$3,$4,$5,$6)
 on conflict(family,subject,metric,period) do update set fetched_at=excluded.fetched_at,payload=excluded.payload`, b.Family, b.Subject, b.Metric, b.Period, r.At, r.Rows)
	if err != nil {
		r.Warning = "数据已获取，但未能保存历史副本"
	}
	return r, nil
}

// Keep today's device cadence while filling older gaps one cloud query at a time.
func (a *app) archive() {
	if a.snapshot == nil || a.problem != "" {
		return
	}
	today := time.Now().In(time.FixedZone("CST", 8*3600))
	var jobs, live []input
	for _, f := range a.snapshot.Families {
		for _, d := range f.Devices {
			if d.Serial == "" {
				continue
			}
			live = append(live, input{Family: f.ID, Subject: d.Serial, Metric: "events", Period: today.Format(time.DateOnly)})
			jobs = append(jobs, input{Family: f.ID, Subject: d.Serial, Metric: "events", Period: today.AddDate(0, 0, -1).Format(time.DateOnly)})
		}
		for _, p := range f.PetIDs {
			for _, day := range []int{0, -1} {
				jobs = append(jobs, input{Family: f.ID, Subject: p, Metric: "petEvents", Period: today.AddDate(0, 0, day).Format(time.DateOnly)})
			}
			for _, metric := range []string{"weight", "toilet"} {
				jobs = append(jobs, input{Family: f.ID, Subject: p, Metric: metric, Period: "day"})
			}
		}
	}
	if len(jobs) == 0 {
		return
	}
	// Give current device timelines every other slot so a growing pet list
	// does not displace today's events from the short cloud window.
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	var b input
	if len(live) > 0 && a.cursor%2 == 0 {
		b = live[(a.cursor/2)%len(live)]
	} else {
		if a.cursor%4 == 3 {
			b = a.nextMissingDay(ctx, today)
		}
		if b.Metric == "" {
			b = jobs[a.regularCursor%len(jobs)]
			a.regularCursor++
		}
	}
	a.cursor++
	result, err := a.report(ctx, b)
	if err != nil || result.Warning != "" {
		log.Print("历史同步未完成 ", b.Metric)
	}
}
