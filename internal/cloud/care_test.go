package cloud

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCareAndPetReports(t *testing.T) {
	c := fixture(t, func(path string, p params) string {
		switch path {
		case "/devicesWeightTolerance/info":
			return `{"code":200,"data":{"weight":200}}`
		case "/devices/catLitterInfo":
			return `{"code":200,"data":{"name":"膨润土猫砂"}}`
		case "/devicesMaintenance/list":
			return `{"code":200,"data":{"list":[{"eventKey":"message_toiletCleaning","resetDate":"2026-06-15","days":7,"useDays":30}]}}`
		case "/v2/petDynamic/list":
			if p["petId"] != float64(7) {
				t.Error("numeric pet ID required")
			}
			return `{"code":200,"data":{"total":1,"list":[{"deviceSerial":"box","time":"2026-07-15 10:15:00","body":{"eventUUID":"u","title":"catLitterBox_text_ToiletData","data":{"x":12,"y":4217}}}]}}`
		case "/petToiletData/dateList":
			return `{"code":200,"data":{"list":[{"doDate":"2026-07-15","avgTimes":40,"count":5}]}}`
		}
		t.Errorf("unexpected path %s", path)
		return "{}"
	})
	d := Device{Model: "CS106", Settings: map[string]any{}}
	ctx := context.Background()
	if e := c.care(ctx, "t", &d); e != nil || d.Settings["WeightTolerance"] != 200 || d.Settings["LitterType"] != "膨润土猫砂" || len(d.Care) != 1 || d.Care[0].Days != "30" {
		t.Fatal("care", e)
	}
	events, e := c.PetEvents(ctx, "t", "7", "2026-07-15")
	if e != nil || len(events) != 1 || events[0].UUID != "u" || events[0].Title != "如厕 · 12 秒 · 4.217 kg" {
		t.Fatal("events", e)
	}
	rows, e := c.Trend(ctx, "t", "7", "toilet", "day")
	if e != nil || len(rows) != 1 || rows[0].Seconds == nil || *rows[0].Seconds != 40 {
		t.Fatal("duration", e)
	}
}
func TestJamPreflight(t *testing.T) {
	for _, v := range []string{"true", "null", "false"} {
		c := fixture(t, func(path string, p params) string {
			switch path {
			case "/devices/status":
				return `{"code":200,"data":{"status":"1"}}`
			case "/devices/control":
				var h params
				if json.Unmarshal([]byte(p["headers"].(string)), &h) != nil || p["method"] != "GET" {
					t.Error("unexpected request")
				}
				if h["propIdentifier"] == "BlockSensorSwitch" {
					return `{"code":200,"data":{"meta":{"code":200},"data":true}}`
				}
				if h["propIdentifier"] == "OutPutSensorStatus" {
					return `{"code":200,"data":{"meta":{"code":200},"data":"Normal"}}`
				}
				return `{"code":200,"data":{"meta":{"code":200},"data":` + v + `}}`
			case "/devicesExceptionStatus/list":
				return `{"code":200,"data":{"list":[]}}`
			}
			t.Error("unexpected route")
			return "{}"
		})
		e := c.Preflight(context.Background(), "t", Device{Serial: "GDA", Product: "8", ModelID: "3"}, "feed", 1)
		if (e == nil) != (v == "false") {
			t.Fatal(v, e)
		}
	}
}
func TestCareWriteGuardAndReadback(t *testing.T) {
	for _, scenario := range []string{"cycle", "done", "changed", "unknown", "tooLong", "wrongDevice", "duplicate", "unchanged", "badDate", "timeout", "partial", "resetAlsoChangedDate"} {
		t.Run(scenario, func(t *testing.T) {
			const key = "message_toiletCleaning"
			d := Device{Serial: "box", Model: "CS106"}
			edit := CareEdit{Key: key, Last: "2020-01-01", Interval: "7", Days: 5}
			action := "careDays"
			writes := 0
			want := 1
			switch scenario {
			case "done", "badDate":
				action = "careDone"
				edit.Days = 0
				edit.Date = Today()
				if scenario == "badDate" {
					edit.Date = "2020-01-02"
					want = 0
				}
			case "changed":
				edit.Last = "2020-01-02"
				want = 0
			case "unknown":
				edit.Key = "other"
				want = 0
			case "tooLong":
				edit.Days = 8
				want = 0
			case "unchanged":
				edit.Days = 7
				want = 0
			case "wrongDevice":
				d = Device{Serial: "other"}
				want = 0
			case "duplicate":
				want = 0
			}
			c := fixture(t, func(path string, p params) string {
				if path == "/devicesMaintenance/list" {
					last, days, used := "2020-01-01", "7", "40"
					if writes > 0 && scenario != "partial" {
						if action == "careDays" {
							days = "5"
						}
						if action == "careDone" || scenario == "resetAlsoChangedDate" {
							last = Today()
							used = "0"
						}
					}
					row := `{"eventKey":"message_toiletCleaning","sysDays":7,"days":` + days + `,"useDays":` + used + `,"resetDate":"` + last + `"}`
					if scenario == "duplicate" {
						row += "," + row
					}
					return `{"code":200,"data":{"list":[` + row + `]}}`
				}
				writes++
				if p["deviceSerial"] != "box" || p["eventKey"] != key {
					t.Error("wrong target")
				}
				if action == "careDone" {
					if path != "/devicesMaintenance/rest" || p["days"] != nil {
						t.Error("unexpected reset")
					}
				} else if path != "/devicesMaintenance/restDays" || p["days"] != float64(5) {
					t.Error("unexpected interval")
				}
				if scenario == "timeout" {
					return "invalid"
				}
				return `{"code":200}`
			})
			err := c.ChangeCare(context.Background(), "t", d, action, edit)
			uncertain := scenario == "timeout" || scenario == "partial" || scenario == "resetAlsoChangedDate"
			if writes != want || (err == nil) != (want == 1 && !uncertain) || (err == ErrUncertain) != uncertain {
				t.Fatalf("writes=%d err=%v", writes, err)
			}
		})
	}
}
