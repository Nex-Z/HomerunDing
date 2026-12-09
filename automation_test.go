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
