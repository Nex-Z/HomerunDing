package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestOnceWrites(t *testing.T) {
	for _, tc := range []string{"feed", "clean", "pause", "delete", "resume", "stale", "collision", "unknown", "lost", "wrong", "duplicate", "malformed", "badTime", "badModel", "badCount"} {
		t.Run(tc, func(t *testing.T) {
			box := tc == "clean"
			d := Device{Serial: "dev", Product: "8", ModelID: "3", PlanEditable: true}
			enabled := true
			n := &OnceSlot{Time: "09:12", Portions: 2, Enabled: &enabled}
			e := OnceEdit{Next: n}
			old := &OneTime{ID: "41", Time: "10:00", Portions: 2, Enabled: true}
			wantPath := "/devices/controlCustomAdd"
			switch tc {
			case "clean":
				d.Product = "10"
				d.ModelID = "18"
				d.Model = "CS106"
				n.Portions = 0
			case "pause", "stale":
				e.Before = old
				enabled = false
				n.Time = old.Time
				wantPath = "/devices/controlCustomUpdate"
			case "resume":
				e.Before = old
				old.Enabled = false
				wantPath = "/devices/controlCustomUpdate"
			case "delete":
				e = OnceEdit{Before: old, Delete: true}
				wantPath = "/devices/controlCustomDel"
			case "collision":
				n.Time = "00:00"
			case "badTime":
				n.Time = "24:00"
			case "badModel":
				d.ModelID = "0"
			case "badCount":
				n.Portions = 9
			}
			var writes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Error("device write")
				}
				fmt.Fprint(w, `{"data":{"online_status":true,"cat_inside":false,"cat_nearby":false,"status":0,"waste_bin_full_status":false}}`)
			}))
			defer srv.Close()
			c := fixture(t, func(path string, p params) string {
				switch path {
				case "/devices/status":
					return `{"code":200,"data":{"status":1}}`
				case "/devicesExceptionStatus/list":
					return `{"code":200,"data":{"list":[]}}`
				case "/devices/control":
					if p["method"] != "GET" {
						t.Error("unexpected control")
					}
					var h params
					json.Unmarshal([]byte(p["headers"].(string)), &h)
					v := "false"
					switch h["propIdentifier"] {
					case "BlockSensorSwitch":
						v = "true"
					case "OutPutSensorStatus":
						v = `"Normal"`
					case "MealPlan":
						v = `["17f00000000global_ManualFeed_2"]`
					case "ShovelPlan":
						v = `[""]`
					}
					return `{"code":200,"data":{"meta":{"code":200},"data":` + v + "}}"
				case "/devices/controlCustom":
					rows := "[]"
					item := func(id int, tm string, on bool) string {
						flag := 0
						if on {
							flag = 1
						}
						body := params{"date": tm}
						if !box {
							body["num"] = 2
						}
						b, _ := json.Marshal(body)
						raw, _ := json.Marshal(params{"id": id, "enable": flag, "body": string(b)})
						return string(raw)
					}
					if e.Before != nil {
						rows = "[" + item(41, old.Time, old.Enabled) + "]"
					}
					switch tc {
					case "stale":
						rows = "[]"
					case "malformed":
						rows = "[{}]"
					case "unknown":
						rows = `[{"id":41,"enable":1,"body":"{\"date\":\"01:00\",\"num\":2,\"extra\":true}"}]`
					case "duplicate":
						rows = "[" + item(41, "10:00", true) + "," + item(41, "11:00", true) + "]"
					}
					if writes.Load() > 0 && tc != "wrong" {
						rows = "[]"
						if !e.Delete {
							rows = "[" + item(41, n.Time, enabled) + "]"
						}
					}
					return `{"code":200,"data":{"list":` + rows + "}}"
				}
				writes.Add(1)
				if path != wantPath {
					t.Errorf("path %s", path)
				}
				if e.Before != nil && p["id"] != float64(41) {
					t.Error("id")
				}
				if e.Delete {
					if len(p) != 1 {
						t.Error("delete fields")
					}
				} else {
					attr, domain := "MealPlan", "global"
					if box {
						attr, domain = "ShovelPlan", "customDomain"
					}
					flag := float64(0)
					if enabled {
						flag = 1
					}
					if p["deviceSerial"] != "dev" || p["attribute"] != attr || p["domainId"] != domain || p["enable"] != flag {
						t.Error("target or switch")
					}
					var body params
					json.Unmarshal([]byte(p["body"].(string)), &body)
					if body["date"] != n.Time || box && len(body) != 1 || !box && body["num"] != float64(2) {
						t.Error("body")
					}
				}
				if tc == "lost" {
					return "{}"
				}
				return `{"code":200}`
			})
			c.deviceBase = srv.URL
			err := c.ChangeOnce(context.Background(), "t", d, e)
			success := tc == "feed" || box || tc == "pause" || tc == "resume" || tc == "delete"
			uncertain := tc == "wrong" || tc == "lost"
			var count int32
			if success || uncertain {
				count = 1
			}
			if writes.Load() != count || (err == nil) != success || (err == ErrUncertain) != uncertain {
				t.Fatalf("writes=%d err=%v", writes.Load(), err)
			}
		})
	}
}
func TestOnceLargeID(t *testing.T) {
	j, ok := parseOneTime(params{"id": json.Number("9223372036854775806"), "enable": 1, "body": `{"date":"01:02"}`}, false)
	if !ok || j.ID != "9223372036854775806" {
		t.Fatal("lost id precision")
	}
}
