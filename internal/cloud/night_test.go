package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
)

func TestNightEdit(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		box, conflict, mismatch bool
	}{
		{"feeder", false, false, false}, {"box", true, false, false}, {"stale", true, true, false}, {"unconfirmed", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Device{Serial: "test", Product: "8", ModelID: "3", Category: "feed"}
			offset := 28800
			if tc.box {
				d.Product = "10"
				d.ModelID = "18"
				d.Category = "CatLitterBox"
				offset = 0
			}
			var writes atomic.Int32
			c := fixture(t, func(path string, p params) string {
				var h params
				if path != "/devices/control" || json.Unmarshal([]byte(str(p, "headers")), &h) != nil {
					t.Error("bad route")
				}
				data := "null"
				if h["propIdentifier"] == "TimeZoneCompose" {
					if p["method"] != "GET" || h["domainIdentifier"] != "TimeMgr" {
						t.Error("unexpected timezone request")
					}
					data = `{"timeZone":"UTC+08:00"}`
				} else if h["propIdentifier"] == "NightMode" {
					if p["method"] == "PUT" {
						writes.Add(1)
						var v struct {
							Switch                   *bool
							StartTimeInt, EndTimeInt int
						}
						if json.Unmarshal([]byte(str(p, "body")), &v) != nil || v.Switch == nil || *v.Switch || v.StartTimeInt != 21*3600-offset || v.EndTimeInt != 6*3600-offset {
							t.Error("wrong time or switch changed")
						}
					} else {
						start, end := 22, 8
						if writes.Load() > 0 && !tc.mismatch {
							start, end = 21, 6
						}
						data = fmt.Sprintf(`{"Switch":%t,"StartTimeInt":%d,"EndTimeInt":%d}`, tc.conflict, start*3600-offset, (end*3600-offset+86400)%86400)
					}
				} else {
					t.Error("unexpected property")
				}
				return `{"code":200,"data":{"meta":{"code":200},"data":` + data + "}}"
			})
			edit := NightEdit{Base: NightWindow{Start: "22:00", End: "08:00", Zone: "UTC+08:00"}, Start: "21:00", End: "06:00"}
			err := c.ChangeNight(context.Background(), "session", d, edit)
			if tc.conflict {
				if writes.Load() != 0 || err == nil || errors.Is(err, ErrUncertain) {
					t.Fatal("conflict must stop before write")
				}
			} else if writes.Load() != 1 || errors.Is(err, ErrUncertain) != tc.mismatch || (err != nil) != tc.mismatch {
				t.Fatal(writes.Load(), err)
			}
		})
	}
}
func TestNightInvalid(t *testing.T) {
	d := Device{Product: "8", ModelID: "3"}
	for _, end := range []string{"24:00", "7:15", "22:00", "", "07:00:00"} {
		edit := NightEdit{Base: NightWindow{Zone: "UTC+08:00"}, Start: "22:00", End: end}
		if (*Client)(nil).ChangeNight(context.Background(), "", d, edit) == nil {
			t.Fatal(end)
		}
	}
	for _, raw := range []map[string]any{{"Switch": false, "StartTimeInt": 1, "EndTimeInt": 0}, {"Switch": false, "StartTimeInt": 0}, {"Switch": false, "StartTimeInt": 0, "EndTimeInt": 60, "unknown": true}} {
		if _, ok := nightWindow(d, map[string]any{"timeZone": "UTC+08:00"}, raw); ok {
			t.Fatal("unsafe shape")
		}
	}
}
