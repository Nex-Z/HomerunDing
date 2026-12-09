package main

import (
	"context"
	"encoding/json"
	"homerunding/internal/cloud"
	"slices"
	"sort"
)

// Device and pet record IDs differ. A timestamp fallback must be unique:
// never assign a pet to the first of two indistinguishable device events.
func matchEvent(events []cloud.Event, e cloud.Event, serial string) int {
	exact, legacy := -1, -1
	add := func(prev, i int) int {
		if prev != -1 {
			return -2
		}
		return i
	}
	for i, x := range events {
		if x.Serial != "" && x.Serial != serial {
			continue
		}
		if x.UUID != "" && e.UUID != "" {
			if x.UUID == e.UUID {
				exact = add(exact, i)
			}
			continue
		}
		if e.Time != "" && x.Time == e.Time && x.Title == e.Title {
			legacy = add(legacy, i)
		}
	}
	if exact != -1 {
		return exact
	}
	return legacy
}

func supplement(device []cloud.Event, personal map[string][]cloud.Event, serial string) []cloud.Event {
	out := append([]cloud.Event{}, device...)
	names := make([]string, 0, len(personal))
	for name := range personal {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		events := personal[name]
		for _, e := range events {
			if e.Serial != serial || e.Time == "" {
				continue
			}
			idx := matchEvent(out, e, serial)
			if idx == -2 {
				continue
			}
			if idx < 0 {
				out = append(out, e)
				idx = len(out) - 1
			}
			// An explicit device association supersedes older cached pet names.
			if idx < len(device) && len(device[idx].Pets) > 0 {
				continue
			}
			if name != "" && !slices.Contains(out[idx].Pets, name) {
				out[idx].Pets = append(out[idx].Pets, name)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}
func (a *app) enrichTimeline(ctx context.Context, b input, r *report) {
	if b.Metric == "petEvents" && a.snapshot != nil {
		a.enrichPetTimeline(ctx, b, r)
		return
	}
	if b.Metric != "events" || a.snapshot == nil {
		return
	}
	var events []cloud.Event
	if json.Unmarshal(r.Rows, &events) != nil {
		return
	}
	names := map[string]string{}
	for _, f := range a.snapshot.Families {
		if f.ID == b.Family {
			for i, id := range f.PetIDs {
				if i < len(f.Pets) {
					names[id] = f.Pets[i]
				}
			}
		}
	}
	rows, e := a.db.Query(ctx, "select subject,payload from ding.reports where family=$1 and period=$2 and metric='petEvents'", b.Family, b.Period)
	if e != nil {
		return
	}
	defer rows.Close()
	personal := map[string][]cloud.Event{}
	for rows.Next() {
		var id string
		var list []cloud.Event
		if rows.Scan(&id, &list) != nil {
			return
		}
		if name, ok := names[id]; ok {
			personal[name] = append(personal[name], list...)
		}
	}
	if rows.Err() != nil {
		return
	}
	if raw, err := json.Marshal(supplement(events, personal, b.Subject)); err == nil {
		r.Rows = raw
	}
}

// Annotate only the response. Pet totals remain the vendor's own series.
// Never use a name or a weight as a cross-device identity.
func (a *app) enrichPetTimeline(ctx context.Context, b input, r *report) {
	var events []cloud.Event
	if json.Unmarshal(r.Rows, &events) != nil || len(events) == 0 {
		return
	}
	allowed := map[string]bool{}
	for _, f := range a.snapshot.Families {
		if f.ID == b.Family {
			for _, d := range f.Devices {
				if d.Serial != "" {
					allowed[d.Serial] = true
				}
			}
		}
	}
	rows, err := a.db.Query(ctx, "select subject,payload from ding.reports where family=$1 and period=$2 and metric='events'", b.Family, b.Period)
	if err != nil {
		return
	}
	defer rows.Close()
	devices := map[string][]cloud.Event{}
	for rows.Next() {
		var serial string
		var list []cloud.Event
		if rows.Scan(&serial, &list) != nil {
			return
		}
		if allowed[serial] {
			devices[serial] = list
		}
	}
	if rows.Err() != nil {
		return
	}
	for i, e := range events {
		list := devices[e.Serial]
		if j := matchEvent(list, e, e.Serial); j >= 0 && len(list[j].Pets) > 1 {
			events[i].Pets = list[j].Pets
		}
	}
	if raw, err := json.Marshal(events); err == nil {
		r.Rows = raw
	}
}
