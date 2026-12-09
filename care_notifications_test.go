package main

import (
	"encoding/json"
	"homerunding/internal/cloud"
	"strings"
	"testing"
	"time"
)

func TestCareNotificationCycle(t *testing.T) {
	now := time.Date(2026, 1, 7, 1, 15, 0, 0, time.UTC)
	v := cloud.Care{Key: "message_toiletCleaning", Name: "清洗集便箱", Last: "2026-01-01", Days: "6", Interval: "7", MaxDays: 7}
	s := &cloud.Snapshot{Families: []cloud.Family{{Devices: []cloud.Device{{Serial: "box", Name: "猫砂盆", Care: []cloud.Care{v}}}}}}
	d := &s.Families[0].Devices[0]
	b := barkState{Rules: rules{CareDays: 1, CareHour: 9}, CareSent: map[string]string{"other": "old"}}
	check := func(at time.Time, want string) {
		t.Helper()
		got := b.careMessages(s, at)
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || !strings.Contains(got[0], want)) {
			t.Fatalf("got %v want %q", got, want)
		}
	}
	check(now, "")
	b.Rules.Care = true
	check(now.Add(-time.Hour), "")
	prior := b.CareSent
	check(now, "还有 1 天")
	b.CareSent = prior
	check(now, "还有 1 天")
	raw, _ := json.Marshal(b)
	b = barkState{}
	if json.Unmarshal(raw, &b) != nil {
		t.Fatal("restore")
	}
	check(now, "")
	d.Care = nil
	check(now, "")
	d.Care = []cloud.Care{v}
	d.Care[0].Days = "7"
	check(now.AddDate(0, 0, 1), "")
	d.Care[0].Last = "2026-01-08"
	d.Care[0].Days = "8"
	check(now.AddDate(0, 0, 9), "")
	d.Care[0].Days = "7"
	check(now.AddDate(0, 0, 8), "今天到期")
}
func TestCareNotificationSkipsAmbiguous(t *testing.T) {
	now := time.Date(2026, 1, 5, 9, 0, 0, 0, china)
	v := cloud.Care{Key: "a", Name: "擦拭", Last: "2026-01-01", Days: "4", Interval: "7", MaxDays: 7}
	b := barkState{Rules: rules{Care: true, CareDays: 3, CareHour: 9}}
	s := &cloud.Snapshot{Families: []cloud.Family{{Devices: []cloud.Device{{Serial: "box", Care: []cloud.Care{v, v}}}}}}
	if len(b.careMessages(s, now)) != 0 {
		t.Fatal("duplicate")
	}
	d := &s.Families[0].Devices[0]
	d.Care = []cloud.Care{v}
	for _, x := range []string{"", "-1", "0", "invalid", "3"} {
		d.Care[0].Days = x
		if len(b.careMessages(s, now)) != 0 {
			t.Fatal(x)
		}
	}
	d.Care[0].Days = "4"
	if len(b.careMessages(s, now)) != 1 {
		t.Fatal("expected reminder")
	}
}
