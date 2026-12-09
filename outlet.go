package main

import (
	"homerunding/internal/cloud"
	"time"
)

// A blocked optical sensor can simply mean food is piled up in the bowl.
// Only alert after repeated online observations. An unknown reading cannot
// establish recovery, and breaks an unconfirmed run of blocked readings.
type outletWatch struct {
	First, Last time.Time
	Sent        bool
}

// Delivery failed, but the sensor observation is still valid. Keep its
// timestamp and retry the transition only if the next reading supports it.
func (b *barkState) retryOutlets(prior map[string]outletWatch) {
	if !b.Rules.Outlet {
		return
	}
	for k, v := range b.Outlets {
		v.Sent = prior[k].Sent
		b.Outlets[k] = v
	}
	for k, v := range prior {
		if v.Sent {
			b.Outlets[k] = v
		}
	}
}

func (b *barkState) outletMessages(s *cloud.Snapshot) []string {
	if !b.Rules.Outlet {
		b.Outlets = nil
		return nil
	}
	now := s.At
	next := map[string]outletWatch{}
	for k, v := range b.Outlets {
		if v.Sent {
			next[k] = v
		}
	}
	var messages []string
	for _, f := range s.Families {
		for _, d := range f.Devices {
			if d.Product != "8" || d.ModelID != "3" || d.Status != "1" {
				continue
			}
			key := f.ID + "/" + d.Serial
			v := b.Outlets[key]
			switch d.Settings["OutPutSensorStatus"] {
			case "Normal":
				if v.Sent && b.Rules.Recovery {
					messages = append(messages, d.Name+" · 出粮口传感器已恢复正常")
				}
				delete(next, key)
			case "Block":
				if v.Sent {
					continue
				}
				if v.First.IsZero() || now.Before(v.Last) || now.Sub(v.Last) > 5*time.Minute {
					v.First = now
				}
				v.Last = now
				if now.Sub(v.First) >= 10*time.Minute {
					messages = append(messages, d.Name+" · 出粮口连续 10 分钟上报遮挡，请检查食盆积粮和出粮口。")
					v.Sent = true
				}
				next[key] = v
			}
		}
	}
	b.Outlets = next
	return messages
}
