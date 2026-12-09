package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTolerance(t *testing.T) {
	for _, name := range []string{"zero", "max", "badStep", "missing", "stale", "unknown", "mismatch", "failure"} {
		t.Run(name, func(t *testing.T) {
			old, next := 200, 0
			edit := ToleranceEdit{&old, &next}
			d := Device{Serial: "test", Product: "10", ModelID: "18"}
			switch name {
			case "max":
				next = 500
			case "badStep":
				next = 201
			case "missing":
				edit.Grams = nil
			case "stale":
				old = 195
			case "unknown":
				d.ModelID = "other"
			}
			var writes atomic.Int32
			c := fixture(t, func(path string, p params) string {
				if p["deviceSerial"] != d.Serial {
					t.Error("target")
				}
				switch path {
				case "/devicesWeightTolerance/info":
					n := 200
					if writes.Load() > 0 && name != "mismatch" {
						n = next
					}
					return fmt.Sprintf(`{"code":200,"data":{"weight":%d}}`, n)
				case "/devicesWeightTolerance/update":
					writes.Add(1)
					if p["weight"] != float64(next) {
						t.Error("grams")
					}
					if name == "failure" {
						return "{}"
					}
					return `{"code":200}`
				}
				t.Error(path)
				return "{}"
			})
			err := c.ChangeTolerance(context.Background(), "t", d, edit)
			success := name == "zero" || name == "max"
			unknown := name == "failure" || name == "mismatch"
			var count int32
			if success || unknown {
				count = 1
			}
			if writes.Load() != count || (err == nil) != success || (err == ErrUncertain) != unknown {
				t.Fatalf("writes=%d err=%v", writes.Load(), err)
			}
		})
	}
}
func TestFeederSensors(t *testing.T) {
	for action, prop := range map[string]string{"blockSensorOn": "BlockSensorSwitch", "outputSensorOff": "OutputSensorSwitch"} {
		d := Device{Serial: "test", Product: "8", ModelID: "3"}
		on := strings.HasSuffix(action, "On")
		var writes atomic.Int32
		c := fixture(t, func(path string, p params) string {
			var h params
			if path != "/devices/control" || json.Unmarshal([]byte(str(p, "headers")), &h) != nil || h["propIdentifier"] != prop || h["resourceCategory"] != "PetFeederRes" || h["domainIdentifier"] != "global" {
				t.Error("target")
			}
			if p["method"] == "PUT" {
				writes.Add(1)
				if p["body"] != fmt.Sprint(on) {
					t.Error("value")
				}
			}
			return fmt.Sprintf(`{"code":200,"data":{"meta":{"code":200},"data":%t}}`, (writes.Load() > 0) == on)
		})
		if err := c.Act(context.Background(), "t", d, action, 0); err != nil || writes.Load() != 1 {
			t.Fatal(action, err)
		}
		if settingName(Device{Product: "8", ModelID: "unknown"}, action) != "" {
			t.Error("unsupported model")
		}
	}
}
func TestFeedWithDetectionDisabled(t *testing.T) {
	c := fixture(t, func(path string, p params) string {
		if path == "/devices/status" {
			return `{"code":200,"data":{"status":"1"}}`
		}
		if path != "/devices/control" || p["method"] != "GET" || !strings.Contains(str(p, "headers"), "BlockSensorSwitch") {
			t.Error("unexpected request")
		}
		return `{"code":200,"data":{"meta":{"code":200},"data":false}}`
	})
	d := Device{Product: "8", ModelID: "3", Serial: "test"}
	if c.Preflight(context.Background(), "t", d, "feed", 1) == nil {
		t.Fatal("feed allowed")
	}
	if err := c.Preflight(context.Background(), "t", d, "blockSensorOn", 0); err != nil {
		t.Fatal(err)
	}
}
