package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The official recurring schedule uses Monday as bit zero, device-local HHmm
// and a fixed daily period. One-time cloud jobs use a separate API.
const cleanSuffix = "1440customDomain_ManualShovel_true"

func encodeClean(rows []Meal) ([]string, error) {
	invalid := errors.New("请核对清理时间和重复日期，最多八条，同一天不能重复")
	if rows == nil || len(rows) > 8 {
		return nil, invalid
	}
	slots := map[string]int{}
	out := make([]string, 0, len(rows))
	for _, m := range rows {
		tm, err := time.Parse("15:04", m.Time)
		if err != nil || tm.Format("15:04") != m.Time || m.Mask < 1 || m.Mask > 127 || m.Portions != 0 || slots[m.Time]&m.Mask != 0 {
			return nil, invalid
		}
		slots[m.Time] |= m.Mask
		enabled := 0
		if m.Enabled {
			enabled = 1
		}
		out = append(out, fmt.Sprintf("%d%02x%s%s", enabled, m.Mask, tm.Format("1504"), cleanSuffix))
	}
	slices.Sort(out)
	return out, nil
}
func decodeClean(raw any) ([]Meal, bool) {
	list, ok := raw.([]any)
	if !ok || len(list) > 8 {
		return nil, false
	}
	if len(list) == 1 && list[0] == "" {
		list = []any{}
	}
	rows := make([]Meal, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || len(s) != 7+len(cleanSuffix) || s[7:] != cleanSuffix || s[0] != '0' && s[0] != '1' {
			return nil, false
		}
		mask, err := strconv.ParseUint(s[1:3], 16, 7)
		if err != nil {
			return nil, false
		}
		rows = append(rows, Meal{Enabled: s[0] == '1', Mask: int(mask), Time: s[3:5] + ":" + s[5:7]})
	}
	encoded, err := encodeClean(rows)
	if err != nil || !matchesPlan(list, encoded) {
		return nil, false
	}
	slices.SortStableFunc(rows, func(a, b Meal) int { return strings.Compare(a.Time, b.Time) })
	return rows, true
}
func loadCleanPlan(d *Device) {
	if !domesticCS106(*d) {
		return
	}
	rows, ok := decodeClean(d.Settings["ShovelPlan"])
	if !ok {
		return
	}
	d.Plan, _ = json.Marshal(rows)
	d.PlanEditable = true
}
func (c *Client) ReplaceCleanPlan(ctx context.Context, t string, d Device, base, next []Meal, clear bool) error {
	if !domesticCS106(d) || !d.PlanEditable || clear != (len(next) == 0) {
		return errors.New("请重新核对定时清理计划")
	}
	before, err := encodeClean(base)
	if err != nil {
		return err
	}
	after, err := encodeClean(next)
	if err != nil {
		return err
	}
	if slices.Equal(before, after) {
		return errors.New("清理计划没有变化")
	}
	matches := func(want []string) bool {
		raw, e := c.prop(ctx, t, d, "ShovelPlan")
		if e != nil {
			return false
		}
		rows, ok := decodeClean(raw)
		if !ok {
			return false
		}
		got, e := encodeClean(rows)
		return e == nil && slices.Equal(got, want)
	}
	if err := c.checkOneTime(ctx, t, d, base, next); err != nil {
		return err
	}
	if !matches(before) {
		return errors.New("清理计划已变化或无法核对，未写入，请刷新")
	}
	slices.SortStableFunc(after, func(a, b string) int { return strings.Compare(a[3:7], b[3:7]) })
	payload := after
	if clear {
		payload = []string{""}
	}
	body, _ := json.Marshal(payload)
	var r envelope
	if c.post(ctx, "devices/control", t, property(d, "ShovelPlan", "PUT", string(body)), &r) != nil || !r.ok() || !matches(after) {
		return ErrUncertain
	}
	return nil
}
