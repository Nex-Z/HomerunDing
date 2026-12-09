package cloud

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
)

func TestSensorChanges(t *testing.T) {
	for _, name := range []string{"litter", "near", "waste", "stale", "off", "invalid", "unknown", "wrongModel", "mismatch", "failure"} {
		t.Run(name, func(t *testing.T) {
			d := Device{Product: "10", ModelID: "18", Serial: "test"}
			e := SensorEdit{"ThresholdAddLitter", "0", "-10"}
			switch name {
			case "near":
				e = SensorEdit{"DeviceMode", "0", "2"}
			case "waste":
				e = SensorEdit{"Language", "3", "1"}
			case "stale":
				e.Previous = "10"
			case "off":
				e = SensorEdit{"DeviceMode", "2", "0"}
			case "invalid":
				e.Value = "4"
			case "unknown":
				e.Key = "ChildLock"
			case "wrongModel":
				d.ModelID = "other"
			}
			var writes atomic.Int32
			c := fixture(t, func(path string, p params) string {
				var h params
				if path != "/devices/control" || json.Unmarshal([]byte(str(p, "headers")), &h) != nil || h["propIdentifier"] != e.Key || h["domainIdentifier"] != "customDomain" {
					t.Error("unexpected target")
				}
				v := "0"
				if e.Key == "Language" {
					v = "3"
				}
				if p["method"] == "PUT" {
					writes.Add(1)
					if p["body"] != e.Value {
						t.Error("unexpected body")
					}
					if name == "failure" {
						return "{}"
					}
				}
				if writes.Load() > 0 && name != "mismatch" {
					v = e.Value
				}
				return `{"code":200,"data":{"meta":{"code":200},"data":` + v + `}}`
			})
			err := c.ChangeSensor(context.Background(), "t", d, e)
			success := name == "litter" || name == "near" || name == "waste"
			unknown := name == "mismatch" || name == "failure"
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
func TestSensorLabels(t *testing.T) {
	d := Device{Product: "10", ModelID: "18", Settings: map[string]any{}}
	c := fixture(t, func(_ string, p params) string {
		var h params
		json.Unmarshal([]byte(str(p, "headers")), &h)
		v := map[string]string{"DeviceMode": "2", "ThresholdAddLitter": "0", "Language": "3"}[str(h, "propIdentifier")]
		return `{"code":200,"data":{"meta":{"code":200},"data":` + v + `}}`
	})
	if err := c.readSensors(context.Background(), "t", &d); err != nil {
		t.Fatal(err)
	}
	items := d.Settings["Sensors"].([]Sensor)
	if len(items) != 3 {
		t.Fatal(items)
	}
	for i, want := range []string{"默认", "默认", "多"} {
		if items[i].label(items[i].Current) != want {
			t.Fatal(items[i])
		}
	}
}
