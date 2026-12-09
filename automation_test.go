package main

import (
	"homerunding/internal/cloud"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadOnlyAutomation(t *testing.T) {
	a := &app{maxAge: time.Minute, token: "secret", snapshot: &cloud.Snapshot{At: time.Now(), Families: []cloud.Family{{Pets: []string{"private-pet"}, Devices: []cloud.Device{{Name: "喂食器", Serial: "secret-serial", Status: "1", Feed: map[string]string{"timer": "8"}}}}}}}
	a.publish()
	h := a.withAutomation("panel", "key", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(299) }))
	for _, tc := range []struct {
		method, path, auth string
		want               int
	}{{"GET", automationPath, "", 401}, {"GET", automationPath, "bad", 401}, {"POST", automationPath, "key", 405}, {"POST", "/api/action", "key", 403}, {"GET", automationPath, "key", 200}} {
		r := httptest.NewRequest(tc.method, "https://panel"+tc.path, nil)
		r.Header.Set("Authorization", "Bearer "+tc.auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%v got %d", tc, w.Code)
		}
		if tc.want == 200 {
			body := w.Body.String()
			if strings.Contains(body, "secret") || strings.Contains(body, "private-pet") || !strings.Contains(body, `"scheduled_portions":8`) {
				t.Fatal("bad projection")
			}
		}
	}
	data, _ := a.updates.current()
	if automationState(data, time.Now().Add(time.Hour), time.Minute)["available"] != false {
		t.Fatal("stale data marked available")
	}
}
func TestSupplement(t *testing.T) {
	d := []cloud.Event{{UUID: "a", Time: "12", Title: "visit"}, {Time: "10", Title: "legacy"}}
	p := map[string][]cloud.Event{"cat": {{Serial: "box", UUID: "a", Time: "12"}, {Serial: "box", UUID: "b", Time: "11"}, {Serial: "box", Time: "10", Title: "legacy"}, {Serial: "other", Time: "09"}}}
	out := supplement(d, p, "box")
	if len(out) != 3 || out[1].Time != "11" || len(out[0].Pets) != 1 || len(out[2].Pets) != 1 {
		t.Fatal(out)
	}
}
func TestAutomationCare(t *testing.T) {
	items := []cloud.Care{
		{Key: "message_grainBucketCleaning", Days: "31", Interval: "30"},
		{Key: "message_toiletCleaning", Days: "7", Interval: "7"},
		{Key: "message_sandSiloCleaning", Days: "0", Interval: "15"},
		{Key: "message_infraredWiping", Days: "", Interval: "0"},
		{Key: "message_InfraredWipingOfGrainOutlet", Days: "1", Interval: "30"},
		{Key: "message_InfraredWipingOfGrainOutlet", Days: "2", Interval: "30"},
		{Key: "private-unknown", Days: "2", Interval: "30"},
	}
	m := automationCare(items)
	if len(m) != 5 || m["sensor_lens"] != nil || m["outlet_lens"] != nil {
		t.Fatal(m)
	}
	for k, n := range map[string]int{"hopper": -1, "waste_bin": 0, "litter_drum": 15} {
		v := m[k].(map[string]any)
		if v["remaining_days"] != n || v["due"] != (n <= 0) {
			t.Fatal(v)
		}
	}
}

func TestAutomationFreshness(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		connected       bool
		problem, online string
		age             time.Duration
		status          string
		usable          bool
	}{
		{false, "", "1", 0, "disconnected", false},
		{true, "private failure", "1", 0, "sync_error", false},
		{true, "", "1", -time.Second, "invalid_time", false},
		{true, "", "1", time.Minute + 1, "stale", false},
		{true, "", "0", 0, "ok", false},
		{true, "", "?", 0, "ok", false},
		{true, "", "1", time.Minute, "ok", true},
	} {
		a := &app{problem: tc.problem, snapshot: &cloud.Snapshot{At: now.Add(-tc.age), Families: []cloud.Family{{Devices: []cloud.Device{
			{Serial: "private-feed", Product: "8", ModelID: "3", Status: tc.online, Settings: map[string]any{"OutPutSensorStatus": "Block", "DeviceJamStatus": false, "PowerConnected": true, "BatteryPresent": false, "Desiccant": map[string]any{"RemainingDays": 0}, "LackFood": map[string]any{"private": "secret"}}},
			{Serial: "private-box", Product: "10", ModelID: "18", Status: tc.online, Settings: map[string]any{"Today": map[string]any{"num": 0}, "KittenProtection": false, "AutoShovel": map[string]any{"Switch": true}}},
		}}}}}
		if tc.connected {
			a.token = "secret"
		}
		a.publish()
		data, _ := a.updates.current()
		out := automationState(data, now, time.Minute)
		if out["status"] != tc.status || out["available"] != (tc.status == "ok") {
			t.Fatal(tc.status)
		}
		devices := out["devices"].(map[string]any)
		if !tc.connected {
			if len(devices) != 0 {
				t.Fatal("disconnected data")
			}
			continue
		}
		if len(devices) != 2 {
			t.Fatal("missing devices")
		}
		for _, v := range devices {
			d := v.(map[string]any)
			if d["available"] != tc.usable {
				t.Fatal(tc)
			}
			switch d["kind"] {
			case "feeder":
				if d["outlet_blocked"] != true || d["jammed"] != false || d["desiccant_days"] != 0 || d["food_low"] != nil || d["power_connected"] != true || d["battery_present"] != false {
					t.Fatal(d)
				}
			case "litter_box":
				if d["visits"] != 0 || d["kitten_protection"] != false || d["auto_clean"] != true {
					t.Fatal(d)
				}
			default:
				t.Fatal("kind")
			}
		}
	}
}

func TestAutomationUnknown(t *testing.T) {
	if metricCount(-1.0) != nil || metricCount(2.5) != nil || metricCount("3") != 3 || metricBool("false") != nil {
		t.Fatal("invalid metric conversion")
	}
	for _, raw := range []string{"", "null-invalid", `{"connected":true}`} {
		if automationState([]byte(raw), time.Now(), time.Minute)["status"] != "starting" {
			t.Fatal("startup")
		}
	}
}

func TestAutomationMixedHousehold(t *testing.T) {
	now := time.Now()
	devices := []cloud.Device{
		{Serial: "one", Status: "1", Product: "8", ModelID: "3", Settings: map[string]any{"OutPutSensorStatus": "Normal"}},
		{Serial: "two", Status: "0", Product: "8", ModelID: "3", Settings: map[string]any{"OutPutSensorStatus": "unexpected"}},
	}
	a := &app{token: "test", snapshot: &cloud.Snapshot{At: now, Families: []cloud.Family{{Devices: devices}}}}
	a.publish()
	raw, _ := a.updates.current()
	out := automationState(raw, now, time.Minute)
	items := out["devices"].(map[string]any)
	if out["available"] != true || len(items) != 2 {
		t.Fatal("mixed household unavailable")
	}
	for _, v := range items {
		d := v.(map[string]any)
		if d["available"] != d["online"] {
			t.Fatal("availability must be per device")
		}
		if d["online"] == true && d["outlet_blocked"] != false {
			t.Fatal("normal outlet")
		}
		if d["online"] == false && d["outlet_blocked"] != nil {
			t.Fatal("unknown outlet")
		}
	}
}
