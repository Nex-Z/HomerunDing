package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
)

func TestInterval(t *testing.T) {
	for _, name := range []string{"enabled", "disabled", "stale", "invalid", "unknown", "mismatch", "extra"} {
		t.Run(name, func(t *testing.T) {
			enabled := name != "disabled"
			d := Device{Product: "10", ModelID: "18", Serial: "box"}
			e := IntervalEdit{Previous: 30, Minutes: 60, Enabled: &enabled}
			if name == "invalid" {
				e.Minutes = 61
			}
			if name == "unknown" {
				d.ModelID = "other"
			}
			var writes atomic.Int32
			c := fixture(t, func(path string, p params) string {
				var h params
				if path != "/devices/control" || json.Unmarshal([]byte(str(p, "headers")), &h) != nil || h["propIdentifier"] != "AutoShovel" {
					t.Error("unexpected target")
				}
				if p["method"] == "PUT" {
					writes.Add(1)
					var v params
					if json.Unmarshal([]byte(str(p, "body")), &v) != nil || len(v) != 2 || v["Switch"] != enabled || v["time"] != float64(60) {
						t.Error("wrong payload")
					}
				}
				n := 30
				if name == "stale" || writes.Load() > 0 {
					n = 60
				}
				extra := ""
				if name == "extra" {
					extra = `,"other":true`
				}
				return fmt.Sprintf(`{"code":200,"data":{"meta":{"code":200},"data":{"Switch":%t,"time":%d%s}}}`, enabled != (name == "mismatch" && writes.Load() > 0), n, extra)
			})
			err := c.ChangeInterval(context.Background(), "t", d, e)
			success := name == "enabled" || name == "disabled"
			var count int32
			if success || name == "mismatch" {
				count = 1
			}
			if writes.Load() != count || (err == nil) != success || (err == ErrUncertain) != (name == "mismatch") {
				t.Fatalf("writes=%d err=%v", writes.Load(), err)
			}
		})
	}
}
