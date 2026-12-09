package cloud

import (
	"context"
	"encoding/json"
	"testing"
)

func TestOneTime(t *testing.T) {
	for _, tc := range []struct {
		name, rows string
		mask       int
		allow      bool
	}{
		{"empty", "[]", 1, true},
		{"missing", "null", 1, false},
		{"unknown", "[{}]", 1, false},
		{"same Monday", `[{"enable":1,"runDate":"2026-01-05","body":"{\"date\":\"08:30\",\"num\":2}"}]`, 1, false},
		{"different weekday", `[{"enable":1,"runDate":"2026-01-05","body":"{\"date\":\"08:30\",\"num\":2}"}]`, 2, true},
		{"unknown day", `[{"enable":1,"body":"{\"date\":\"08:30\",\"num\":2}"}]`, 2, false},
		{"disabled", `[{"enable":0,"body":"{\"date\":\"08:30\",\"num\":2}"}]`, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, func(path string, p params) string {
				if path != "/devices/controlCustom" || p["attribute"] != "MealPlan" || p["domainId"] != "global" {
					t.Error("unexpected request")
				}
				return `{"code":200,"data":{"list":` + tc.rows + `}}`
			})
			d := Device{Product: "8", ModelID: "3"}
			next := []Meal{{"08:30", true, tc.mask, 2}}
			if err := c.checkOneTime(context.Background(), "t", d, nil, next); (err == nil) != tc.allow {
				t.Fatal(err)
			}
			if err := c.checkOneTime(context.Background(), "t", d, next, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestSingleCleanLimit(t *testing.T) {
	c := fixture(t, func(path string, p params) string {
		if path != "/devices/controlCustom" || p["attribute"] != "ShovelPlan" || p["domainId"] != "customDomain" {
			t.Error("unexpected request")
		}
		return `{"code":200,"data":{"list":[{"enable":1,"body":"{\"date\":\"09:00\"}"}]}}`
	})
	d := Device{Product: "10", ModelID: "18"}
	if c.checkOneTime(context.Background(), "t", d, nil, make([]Meal, 8)) == nil {
		t.Fatal("over capacity")
	}
	if job, ok := parseOneTime(params{"enable": json.Number("1"), "body": `{"date":"09:00"}`}, false); !ok || job.Time != "09:00" || !job.Enabled {
		t.Fatal(job)
	}
}
