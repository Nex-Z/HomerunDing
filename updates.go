package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// Publish immutable JSON so slow cloud calls never stall readers.
type updates struct {
	mu      sync.Mutex
	data    []byte
	changed chan struct{}
}

func (a *app) publish() {
	b, err := json.Marshal(map[string]any{"connected": a.token != "", "snapshot": a.snapshot, "problem": a.problem, "nextSMS": a.nextSMS})
	if err != nil {
		return
	}
	u := &a.updates
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.changed != nil {
		close(u.changed)
	}
	u.changed = make(chan struct{})
	u.data = b
}
func (u *updates) current() ([]byte, <-chan struct{}) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.data, u.changed
}
func (a *app) stream(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.Header.Get("Accept") != "text/event-stream" {
		http.Error(w, "invalid stream", 400)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		data, ch := a.updates.current()
		if _, e := fmt.Fprintf(w, "data: %s\n\n", data); e != nil {
			return
		}
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ch:
		case <-tick.C:
		}
	}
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
