package cloud

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"
)

func TestCleanCodec(t *testing.T) {
	raw := []any{"10108051440customDomain_ManualShovel_true", "04023001440customDomain_ManualShovel_true"}
	rows, ok := decodeClean(raw)
	if !ok || !slices.Equal(rows, []Meal{{"08:05", true, 1, 0}, {"23:00", false, 64, 0}}) {
		t.Fatal(rows)
	}
	for _, bad := range []any{nil, "", []any{nil}, []any{"", raw[0]}, []any{raw[0], raw[0]}, []any{"17f2400" + cleanSuffix}, []any{"1001200" + cleanSuffix}, []any{"17f12000000global_ManualFeed_1"}, []any{"unknown"}} {
		if _, ok := decodeClean(bad); ok {
			t.Fatal("accepted unknown or conflicting schedule")
		}
	}
	for _, bad := range [][]Meal{nil, {{"10:00", true, 1, 1}}, {{"10:00", true, 3, 0}, {"10:00", false, 2, 0}}, make([]Meal, 9)} {
		if _, e := encodeClean(bad); e == nil {
			t.Fatal("accepted invalid schedule")
		}
	}
}
func TestReplaceClean(t *testing.T) {
	const plan = `["17f08301440customDomain_ManualShovel_true"]`
	for _, name := range []string{"create", "clear", "missingConfirm", "missingList", "stale", "unknown", "mismatch", "differentModel"} {
		t.Run(name, func(t *testing.T) {
			d := Device{Product: "10", ModelID: "18", Settings: map[string]any{"ShovelPlan": []any{}}}
			loadCleanPlan(&d)
			if !d.PlanEditable || string(d.Plan) != "[]" {
				t.Fatal("empty plan must be editable")
			}
			base, next := []Meal{}, []Meal{{"08:30", true, 127, 0}}
			before, after, body := "[]", plan, plan
			clear := false
			switch name {
			case "clear", "missingConfirm", "missingList":
				base, next = next, base
				before, after, body = plan, "[]", `[""]`
				clear = name != "missingConfirm"
				if name == "missingList" {
					next = nil
				}
			case "stale":
				before = plan
			case "unknown":
				before = `["foreign"]`
			case "mismatch":
				after = "[]"
			case "differentModel":
				d.ModelID = "other"
			}
			var writes atomic.Int32
			c := fixture(t, func(path string, p params) string {
				if path == "/devices/controlCustom" {
					return `{"code":200,"data":{"list":[]}}`
				}
				var h params
				if path != "/devices/control" || json.Unmarshal([]byte(str(p, "headers")), &h) != nil || h["propIdentifier"] != "ShovelPlan" {
					t.Error("wrong property")
				}
				if p["method"] == "PUT" {
					writes.Add(1)
					if p["body"] != body {
						t.Error("wrong schedule")
					}
				}
				v := before
				if writes.Load() > 0 {
					v = after
				}
				return `{"code":200,"data":{"meta":{"code":200},"data":` + v + `}}`
			})
			err := c.ReplaceCleanPlan(context.Background(), "t", d, base, next, clear)
			success := name == "create" || name == "clear"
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
