package main

import (
	"context"
	"encoding/json"
	"homerunding/internal/cloud"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBarkChanges(t *testing.T) {
	b := barkState{Rules: rules{Alerts: true, Offline: true, Recovery: true, Feeding: true}}
	s := &cloud.Snapshot{Families: []cloud.Family{{ID: "home", Devices: []cloud.Device{{Serial: "a", Status: "1", Feed: map[string]string{"timer": "1"}}}}}}
	now := time.Now()
	check := func(n int) {
		t.Helper()
		if got := b.changes(s, now); len(got) != n {
			t.Fatalf("want %d got %v", n, got)
		}
	}
	check(0)
	d := &s.Families[0].Devices[0]
	d.Status = "0"
	d.Alerts = []string{"low"}
	check(2)
	check(0)
	d.Status = "1"
	d.Alerts = nil
	check(2)
	d.Feed["timer"] = "2"
	check(1)
	check(0)
	b.Rules.Summary = true
	b.Rules.Hour = now.In(china).Hour()
	check(1)
	check(0)
}
func TestBarkDelivery(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]string
		if r.Method != "POST" || r.URL.Path != "/push" || json.NewDecoder(r.Body).Decode(&p) != nil || p["device_key"] != "test-key" || p["body"] != "body" {
			t.Error("invalid Bark request")
		}
		w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()
	t.Setenv("HOMERUN_BARK_SERVER", srv.URL)
	old := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = old }()
	base, k, e := destination(srv.URL+"/test-key/sample", barkBase())
	if e != nil || push(context.Background(), base, k, "test", "body") != nil {
		t.Fatal("delivery failed")
	}
	if _, _, e = destination("http://other.example/test-key", barkBase()); e == nil {
		t.Fatal("unexpected host")
	}
}
func TestLAN(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.42.0/24")
	h := localAccess(n, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	for ip, want := range map[string]int{"192.168.42.20:1": 200, "10.1.1.1:2": 401} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = ip
		r.Header.Set("X-Forwarded-For", "192.168.42.20")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(ip)
		}
	}
}
func TestBarkPartialRead(t *testing.T) {
	b := barkState{Rules: rules{Alerts: true, Recovery: true, Feeding: true}}
	low, ok := false, true
	d := cloud.Device{Serial: "a", Margin: map[string]*bool{"Drum": &low}, Feed: map[string]string{"timer": "1"}}
	now := time.Now()
	check := func(n int, devices ...cloud.Device) {
		t.Helper()
		got := b.changes(&cloud.Snapshot{Families: []cloud.Family{{ID: "f", Devices: devices}}}, now)
		if len(got) != n {
			t.Fatalf("want %d, got %v", n, got)
		}
	}
	check(0, d)
	check(0)
	check(0, cloud.Device{Serial: "a", Margin: map[string]*bool{"Drum": nil}})
	check(0, d)
	d.Margin["Drum"] = &ok
	d.Feed["timer"] = "2"
	check(2, d)
	check(0, d)
}

func TestOutletWatch(t *testing.T) {
	b := barkState{Rules: rules{Outlet: true, Recovery: true}}
	s := &cloud.Snapshot{Families: []cloud.Family{{ID: "home", Devices: []cloud.Device{{Serial: "f", Product: "8", ModelID: "3", Name: "feeder"}}}}}
	start := time.Now()
	check := func(min int, status string, value any, want int) {
		t.Helper()
		d := &s.Families[0].Devices[0]
		d.Status = status
		d.Settings = map[string]any{"OutPutSensorStatus": value}
		s.At = start.Add(time.Duration(min) * time.Minute)
		if got := b.outletMessages(s); len(got) != want {
			t.Fatalf("minute %d: %v", min, got)
		}
	}
	check(0, "1", "Block", 0)
	check(4, "1", "Block", 0)
	check(5, "1", nil, 0)
	check(6, "1", "Block", 0)
	check(15, "1", "Block", 0)
	check(20, "1", "Block", 0)
	prior := b.Outlets
	check(25, "1", "Block", 1)
	b.retryOutlets(prior)
	check(26, "1", "Block", 1)
	raw, _ := json.Marshal(b)
	b = barkState{}
	if json.Unmarshal(raw, &b) != nil {
		t.Fatal("restart")
	}
	check(27, "0", "Normal", 0)
	check(28, "1", nil, 0)
	check(29, "1", "Block", 0)
	prior = b.Outlets
	check(30, "1", "Normal", 1)
	b.retryOutlets(prior)
	check(31, "1", "Normal", 1)
	check(32, "1", "Normal", 0)
	b.Rules.Outlet = false
	check(32, "1", "Block", 0)
	if b.Outlets != nil {
		t.Fatal("disabled watch retained")
	}
}
