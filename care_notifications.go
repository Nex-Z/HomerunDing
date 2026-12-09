package main

import (
	"fmt"
	"homerunding/internal/cloud"
	"maps"
	"strconv"
	"time"
)

// Never advance the persisted checkpoint when the combined Bark delivery fails.
func (b *barkState) careMessages(s *cloud.Snapshot, now time.Time) []string {
	r := b.Rules
	if !r.Care || r.CareDays < 1 || r.CareDays > 7 || now.In(china).Hour() != r.CareHour {
		return nil
	}
	sent := maps.Clone(b.CareSent)
	if sent == nil {
		sent = map[string]string{}
	}
	var out []string
	for _, f := range s.Families {
		for _, d := range f.Devices {
			if d.Serial == "" {
				continue
			}
			counts := map[string]int{}
			for _, v := range d.Care {
				counts[v.Key]++
			}
			for _, v := range d.Care {
				if counts[v.Key] != 1 || v.Key == "" || v.MaxDays == 0 {
					continue
				}
				last, err := time.ParseInLocation(time.DateOnly, v.Last, china)
				if err != nil || !last.Before(now) {
					continue
				}
				used, e1 := strconv.Atoi(v.Days)
				interval, e2 := strconv.Atoi(v.Interval)
				if e1 != nil || e2 != nil || used <= 0 || interval < 1 || interval > v.MaxDays {
					continue
				}
				left := interval - used
				if left < 0 || left > r.CareDays {
					continue
				}
				key := d.Serial + "/" + v.Key
				if sent[key] == v.Last {
					continue
				}
				when := fmt.Sprintf("还有 %d 天到期", left)
				if left == 0 {
					when = "今天到期"
				}
				out = append(out, fmt.Sprintf("%s · %s%s（上次 %s）", d.Name, v.Name, when, v.Last))
				sent[key] = v.Last
			}
		}
	}
	b.CareSent = sent
	return out
}
