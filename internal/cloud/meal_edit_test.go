package cloud

import (
	"context"
	"encoding/json"
	"testing"
)

func TestReplacePlan(t *testing.T) {
	base := []Meal{{"00:00", true, 127, 8}, {"04:00", true, 127, 5}}
	next := []Meal{{"00:00", false, 127, 8}, {"04:30", true, 31, 4}}
	const before = `["17f00000000global_ManualFeed_8","17f04000000global_ManualFeed_5"]`
	const after = `["07f00000000global_ManualFeed_8","11f04300000global_ManualFeed_4"]`
	for _, tc := range []struct {
		name, read, verify string
		writes             int
		ok                 bool
	}{
		{"success", before, after, 1, true}, {"external change", after, after, 0, false}, {"unknown slot", `["17f00000000global_ManualFeed_8","unknown"]`, after, 0, false}, {"readback mismatch", before, before, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			c := fixture(t, func(path string, p params) string {
				if path == "/devices/controlCustom" {
					return `{"code":200,"data":{"list":[]}}`
				}
				var h params
				if path != "/devices/control" || json.Unmarshal([]byte(p["headers"].(string)), &h) != nil || h["propIdentifier"] != "MealPlan" || h["resourceCategory"] != "PetFeederRes" {
					t.Error("wrong target")
				}
				data := tc.read
				if p["method"] == "PUT" {
					writes++
					if p["body"] != after {
						t.Errorf("wrong payload %v", p["body"])
					}
				}
				if writes > 0 {
					data = tc.verify
				}
				return `{"code":200,"data":{"meta":{"code":200},"data":` + data + `}}`
			})
			d := Device{Serial: "s", Product: "8", ModelID: "3", Category: "feed", PlanEditable: true}
			e := c.ReplacePlan(context.Background(), "session", d, base, next)
			if (e == nil) != tc.ok || writes != tc.writes {
				t.Fatalf("writes=%d err=%v", writes, e)
			}
		})
	}
}
func TestRejectUnsafeMeals(t *testing.T) {
	for _, m := range [][]Meal{nil, {{"24:00", true, 127, 1}}, {{"12:00", true, 0, 1}}, {{"12:00", true, 127, 0}}, {{"12:00", true, 127, 9}}, {{"12:00", true, 1, 1}, {"12:00", true, 3, 1}}} {
		if _, e := encodePlan(m); e == nil {
			t.Fatalf("accepted %v", m)
		}
	}
}
