package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Round-trip every slot before replacing the device's entire recurring schedule.
// Cloud-only one-shot plans are separate and are never rewritten here.
func encodePlan(meals []Meal) ([]string, error) {
	if len(meals) == 0 || len(meals) > 16 {
		return nil, errors.New("请保留 1 至 16 条计划，可关闭不需要的餐次")
	}
	slots := map[string]int{}
	out := make([]string, 0, len(meals))
	for _, m := range meals {
		tm, e := time.Parse("15:04", m.Time)
		if e != nil || tm.Format("15:04") != m.Time || m.Mask < 1 || m.Mask > 127 || m.Portions < 1 || m.Portions > 8 {
			return nil, errors.New("请检查时间、重复日期和份数（1 至 8 份）")
		}
		if slots[m.Time]&m.Mask != 0 {
			return nil, errors.New("同一天不能有重复的喂食时间")
		}
		slots[m.Time] |= m.Mask
		enabled := 0
		if m.Enabled {
			enabled = 1
		}
		out = append(out, fmt.Sprintf("%d%02x%s0000global_ManualFeed_%d", enabled, m.Mask, tm.Format("1504"), m.Portions))
	}
	slices.Sort(out)
	return out, nil
}
func matchesPlan(raw any, want []string) bool {
	list, ok := raw.([]any)
	if !ok || len(list) != len(want) {
		return false
	}
	got := make([]string, len(list))
	for i, v := range list {
		got[i], ok = v.(string)
		if !ok {
			return false
		}
	}
	slices.Sort(got)
	return slices.Equal(got, want)
}
func (c *Client) ReplacePlan(ctx context.Context, t string, d Device, base, next []Meal) error {
	if d.Product != "8" || d.ModelID != "3" || !d.PlanEditable {
		return errors.New("此设备计划暂不支持编辑")
	}
	before, e := encodePlan(base)
	if e != nil {
		return e
	}
	after, e := encodePlan(next)
	if e != nil {
		return e
	}
	if slices.Equal(before, after) {
		return errors.New("计划没有变化")
	}
	if err := c.checkOneTime(ctx, t, d, base, next); err != nil {
		return err
	}
	raw, e := c.prop(ctx, t, d, "MealPlan")
	if e != nil || !matchesPlan(raw, before) {
		return errors.New("设备计划已变化或无法核对，未写入，请同步后重新编辑")
	}
	// Keep time order even when disabled entries sort before enabled ones.
	slices.SortFunc(after, func(a, b string) int { return strings.Compare(a[3:7], b[3:7]) })
	body, _ := json.Marshal(after)
	var result envelope
	e = c.post(ctx, "devices/control", t, property(d, "MealPlan", "PUT", string(body)), &result)
	uncertain := ErrUncertain
	if e != nil || !result.ok() {
		return uncertain
	}
	raw, e = c.prop(ctx, t, d, "MealPlan")
	slices.Sort(after)
	if e != nil || !matchesPlan(raw, after) {
		return uncertain
	}
	return nil
}
