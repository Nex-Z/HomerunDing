package main

import (
	"context"
	"encoding/json"
	"homerunding/internal/cloud"
	"slices"
	"sort"
)

// Device and pet timelines use unrelated database IDs. Match the physical
// event by UUID, and use the time + description only for legacy rows.
func supplement(device []cloud.Event, personal map[string][]cloud.Event, serial string) []cloud.Event {
	out := append([]cloud.Event{}, device...)
	for name, events := range personal {
		for _, e := range events {
			if e.Serial != serial || e.Time == "" {
				continue
			}
			idx := slices.IndexFunc(out, func(x cloud.Event) bool {
				if x.UUID != "" && e.UUID != "" {
					return x.UUID == e.UUID
				}
				return x.Time == e.Time && x.Title == e.Title
			})
			if idx < 0 {
				out = append(out, e)
				idx = len(out) - 1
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
