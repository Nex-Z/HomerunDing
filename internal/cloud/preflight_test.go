package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPhysicalChecksAreReadOnly(t *testing.T) {
	var state, outlet atomic.Value
	outlet.Store("Normal")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/devices/box/properties" {
			t.Error("unexpected device request")
		}
		fmt.Fprint(w, state.Load())
	}))
	defer srv.Close()
	c := fixture(t, func(path string, p params) string {
		switch path {
		case "/devices/status":
			return `{"code":200,"data":{"status":"1"}}`
		case "/devicesExceptionStatus/list":
			return `{"code":200,"data":{"list":[]}}`
		case "/devices/control":
			if p["method"] != "GET" {
				t.Error("unexpected write")
			}
			var h params
			json.Unmarshal([]byte(p["headers"].(string)), &h)
			v := "false"
			if h["propIdentifier"] == "BlockSensorSwitch" {
				v = "true"
			}
			if h["propIdentifier"] == "OutPutSensorStatus" {
				v = fmt.Sprintf("%q", outlet.Load())
			}
			return `{"code":200,"data":{"meta":{"code":200},"data":` + v + "}}"
		}
		t.Error(path)
		return "{}"
	})
	c.deviceBase = srv.URL
	ctx := context.Background()
	feeder := Device{Serial: "feeder", Product: "8", ModelID: "3"}
	for _, v := range []string{"Block", "", "Normal"} {
		outlet.Store(v)
		if err := c.Preflight(ctx, "session", feeder, "feed", 1); (err == nil) != (v == "Normal") {
			t.Errorf("outlet %q: %v", v, err)
		}
	}
	box := Device{Serial: "box", Model: "CS106"}
	for _, tc := range []struct {
		field       string
		value       any
		clean, fill bool
	}{
		{"status", 0, true, true}, {"status", 1, false, false}, {"status", 2, false, false},
		{"cat_inside", true, false, false}, {"cat_nearby", true, false, false}, {"cat_inside", nil, false, false},
		{"online_status", false, false, false}, {"waste_bin_full_status", true, false, true}, {"refill_remain_status", false, true, false},
	} {
		m := params{"status": 0, "cat_inside": false, "cat_nearby": false, "online_status": true, "waste_bin_full_status": false, "refill_remain_status": true}
		m[tc.field] = tc.value
		raw, _ := json.Marshal(params{"data": m})
		state.Store(string(raw))
		for action, want := range map[string]bool{"clean": tc.clean, "fill": tc.fill} {
			n := 0
			if action == "fill" {
				n = 1
			}
			if err := c.Preflight(ctx, "session", box, action, n); (err == nil) != want {
				t.Errorf("%s %v: %v", action, tc, err)
			}
		}
	}
}

func TestSettingReadbackChecksPreservedInterval(t *testing.T) {
	for _, interval := range []int{10, 30} {
		var writes atomic.Int32
		c := fixture(t, func(path string, p params) string {
			if path != "/devices/control" {
				t.Error(path)
			}
			if p["method"] == "PUT" {
				writes.Add(1)
				return `{"code":200,"data":{"meta":{"code":200}}}`
			}
			delay := 30
			if writes.Load() > 0 {
				delay = interval
			}
			return fmt.Sprintf(`{"code":200,"data":{"meta":{"code":200},"data":{"Switch":%t,"time":%d}}}`, writes.Load() > 0, delay)
		})
		err := c.Act(context.Background(), "session", Device{Model: "CS106"}, "cleaningOn", 0)
		if writes.Load() != 1 || (interval == 30 && err != nil) || (interval != 30 && !errors.Is(err, ErrUncertain)) {
			t.Fatalf("interval=%d writes=%d err=%v", interval, writes.Load(), err)
		}
	}
}
