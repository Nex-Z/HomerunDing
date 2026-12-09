package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

type OnceEdit struct {
	Before *OneTime
	Next   *OnceSlot
	Delete bool
}
type OnceSlot struct {
	Time     string
	Portions int
	Enabled  *bool
}

func slotText(tm string, n int, on bool) string {
	if n > 0 {
		tm += fmt.Sprintf(" · %d 份", n)
	}
	if !on {
		return tm + " · 关闭"
	}
	return tm + " · 开启"
}
func (e OnceEdit) Label(d Device) (string, error) {
	invalid := errors.New("请重新核对单次计划")
	if _, err := onceTarget(d); err != nil {
		return "", err
	}
	if e.Delete != (e.Next == nil) || e.Before == nil && e.Delete {
		return "", invalid
	}
	title := "单次喂食"
	if domesticCS106(d) {
		title = "单次清理"
	}
	old := ""
	if b := e.Before; b != nil {
		tm, err := time.Parse("15:04", b.Time)
		if err != nil || tm.Format("15:04") != b.Time {
			return "", invalid
		}
		if b.Date != "" {
			if _, err := time.Parse(time.DateOnly, b.Date); err != nil {
				return "", invalid
			}
		}
		id, err := strconv.ParseInt(b.ID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != b.ID {
			return "", invalid
		}
		old = slotText(b.Time, b.Portions, b.Enabled)
		if b.Date != "" {
			old = b.Date + " " + old
		}
		if e.Delete {
			return "删除" + title + " · " + old, nil
		}
	}
	n := e.Next
	tm, err := time.Parse("15:04", n.Time)
	if err != nil || tm.Format("15:04") != n.Time || n.Enabled == nil {
		return "", invalid
	}
	if domesticCS106(d) && n.Portions != 0 || !domesticCS106(d) && (n.Portions < 1 || n.Portions > 8) {
		return "", invalid
	}
	next := slotText(n.Time, n.Portions, *n.Enabled)
	if e.Before == nil {
		if !*n.Enabled {
			return "", invalid
		}
		return "新增" + title + " · " + next, nil
	}
	if n.matches(*e.Before) {
		return "", errors.New("单次计划没有变化")
	}
	return title + " · " + old + " → " + next, nil
}
func (n OnceSlot) matches(j OneTime) bool {
	return j.Time == n.Time && j.Portions == n.Portions && j.Enabled == *n.Enabled
}

func (j OneTimeList) index() (map[string]OneTime, error) {
	byID := map[string]OneTime{}
	for _, row := range j.Rows {
		if _, ok := byID[row.ID]; ok || row.ID == "" {
			return nil, errors.New("单次计划编号或内容无法确认，请在霍曼 App 核对")
		}
		byID[row.ID] = row
	}
	if j.Unrecognized != 0 {
		return nil, errors.New("部分单次计划无法解析，请在霍曼 App 核对")
	}
	return byID, nil
}

// A clock time has no user-selected calendar date. Check every enabled
// recurring day at that time, since the cloud chooses the execution date.
func (c *Client) onceSchedule(ctx context.Context, t string, d Device) ([]Meal, error) {
	bad := errors.New("周期计划无法完整核对，请刷新后重试")
	if !d.PlanEditable {
		return nil, bad
	}
	if domesticCS106(d) {
		raw, err := c.prop(ctx, t, d, "ShovelPlan")
		rows, ok := decodeClean(raw)
		if err != nil || !ok {
			return nil, bad
		}
		return rows, nil
	}
	raw, err := c.prop(ctx, t, d, "MealPlan")
	if err != nil {
		return nil, err
	}
	var rows []Meal
	decodeMeals(raw, &rows)
	encoded, err := encodePlan(rows)
	if err != nil || !matchesPlan(raw, encoded) {
		return nil, bad
	}
	return rows, nil
}

func (c *Client) checkOnce(ctx context.Context, t string, d Device, e OnceEdit) (map[string]OneTime, error) {
	if _, err := e.Label(d); err != nil {
		return nil, err
	}
	if n := e.Next; n != nil && *n.Enabled {
		action, portions := "feed", n.Portions
		if domesticCS106(d) {
			action = "clean"
		}
		if err := c.Preflight(ctx, t, d, action, portions); err != nil {
			return nil, err
		}
	}
	jobs, err := c.oneTime(ctx, t, d)
	if err != nil {
		return nil, err
	}
	old, err := jobs.index()
	if err != nil {
		return nil, err
	}
	if b := e.Before; b != nil && old[b.ID] != *b {
		return nil, errors.New("单次安排已经变化，请刷新后重新核对")
	}
	if e.Delete || !*e.Next.Enabled {
		return old, nil
	}
	rows, err := c.onceSchedule(ctx, t, d)
	if err != nil {
		return nil, err
	}
	limit := 16
	if domesticCS106(d) {
		limit = 8
	}
	if e.Before == nil && len(rows)+len(old) >= limit {
		return nil, errors.New("计划数量已达面板支持的上限")
	}
	conflict := errors.New("该时刻已有开启的计划，无法确认是否同日，请换一个时间")
	for _, m := range rows {
		if m.Enabled && m.Time == e.Next.Time {
			return nil, conflict
		}
	}
	for id, j := range old {
		if (e.Before == nil || id != e.Before.ID) && j.Enabled && j.Time == e.Next.Time {
			return nil, conflict
		}
	}
	return old, nil
}
func (c *Client) CheckOnce(ctx context.Context, t string, d Device, e OnceEdit) error {
	_, err := c.checkOnce(ctx, t, d, e)
	return err
}
func (c *Client) ChangeOnce(ctx context.Context, t string, d Device, e OnceEdit) error {
	old, err := c.checkOnce(ctx, t, d, e)
	if err != nil {
		return err
	}
	payload, _ := onceTarget(d)
	method := "Add"
	if e.Before != nil {
		method = "Update"
		payload["id"] = json.Number(e.Before.ID)
	}
	if e.Delete {
		method = "Del"
		payload = params{"id": json.Number(e.Before.ID)}
	} else {
		n := e.Next
		body := params{"date": n.Time}
		if !domesticCS106(d) {
			body["num"] = n.Portions
		}
		raw, _ := json.Marshal(body)
		payload["body"] = string(raw)
		payload["enable"] = 0
		if *n.Enabled {
			payload["enable"] = 1
		}
	}
	if c.post(ctx, "devices/controlCustom"+method, t, payload, nil) != nil {
		return ErrUncertain
	}
	jobs, err := c.oneTime(ctx, t, d)
	if err != nil {
		return ErrUncertain
	}
	now, err := jobs.index()
	if err != nil {
		return ErrUncertain
	}
	if e.Before != nil {
		j, ok := now[e.Before.ID]
		if e.Delete && !ok || !e.Delete && ok && e.Next.matches(j) {
			return nil
		}
		return ErrUncertain
	}
	matches := 0
	for id, j := range now {
		if _, existed := old[id]; !existed && e.Next.matches(j) {
			matches++
		}
	}
	if matches != 1 {
		return ErrUncertain
	}
	return nil
}
