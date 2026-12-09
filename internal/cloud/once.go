package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// Cloud jobs are separate from the recurring array stored on the device.
type OneTime struct {
	ID         string
	Date, Time string
	Enabled    bool
	Portions   int
}
type OneTimeList struct {
	Rows         []OneTime
	Unrecognized int
}

func parseOneTime(x params, feed bool) (OneTime, bool) {
	var job OneTime
	var body struct {
		Date string
		Num  json.Number
	}
	if json.Unmarshal([]byte(str(x, "body")), &body) != nil {
		return job, false
	}
	tm, err := time.Parse("15:04", body.Date)
	if err != nil || tm.Format("15:04") != body.Date {
		return job, false
	}
	job.Time = body.Date
	if id, err := strconv.ParseInt(str(x, "id"), 10, 64); err == nil && id > 0 && strconv.FormatInt(id, 10) == str(x, "id") {
		job.ID = strconv.FormatInt(id, 10)
	}
	// Do not replace a body with fields this client cannot preserve.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal([]byte(str(x, "body")), &fields)
	if fields["date"] == nil || (!feed && len(fields) != 1) || (feed && (len(fields) != 2 || fields["num"] == nil)) {
		job.ID = ""
	}
	switch str(x, "enable") {
	case "1":
		job.Enabled = true
	case "0":
	default:
		return job, false
	}
	if feed {
		n, err := strconv.Atoi(string(body.Num))
		if err != nil || n < 1 {
			return job, false
		}
		job.Portions = n
	}
	date := str(x, "runDate")
	for _, format := range []string{time.DateOnly, time.DateTime, "2006-01-02 15:04", time.RFC3339} {
		if v, e := time.Parse(format, date); e == nil {
			if format == time.RFC3339 {
				v = v.In(time.FixedZone("CST", 8*3600))
			}
			job.Date = v.Format(time.DateOnly)
			break
		}
	}
	return job, true
}

func onceTarget(d Device) (params, error) {
	attr, domain := "MealPlan", "global"
	if domesticCS106(d) {
		attr, domain = "ShovelPlan", "customDomain"
	} else if d.Product != "8" || d.ModelID != "3" {
		return nil, errors.New("不支持此型号的单次计划")
	}
	return params{"deviceSerial": d.Serial, "attribute": attr, "domainId": domain}, nil
}
func (c *Client) oneTime(ctx context.Context, t string, d Device) (OneTimeList, error) {
	var out OneTimeList
	target, err := onceTarget(d)
	if err != nil {
		return out, err
	}
	var r struct{ List []params }
	if err := c.post(ctx, "devices/controlCustom", t, target, &r); err != nil {
		return out, err
	}
	if r.List == nil {
		return out, errors.New("未返回单次计划列表")
	}
	out.Rows = []OneTime{}
	for _, x := range r.List {
		job, ok := parseOneTime(x, target["attribute"] == "MealPlan")
		for _, key := range []string{"deviceSerial", "attribute", "domainId"} {
			if _, present := x[key]; present && str(x, key) != str(target, key) {
				ok = false
			}
		}
		if !ok {
			out.Unrecognized++
			continue
		}
		out.Rows = append(out.Rows, job)
	}
	return out, nil
}

// Removing or pausing a schedule must remain possible during a cloud job outage.
func (c *Client) checkOneTime(ctx context.Context, t string, d Device, base, next []Meal) error {
	previous := map[string]int{}
	for _, m := range base {
		if m.Enabled {
			previous[m.Time] |= m.Mask
		}
	}
	added := map[string]int{}
	for _, m := range next {
		if m.Enabled {
			if mask := m.Mask &^ previous[m.Time]; mask != 0 {
				added[m.Time] |= mask
			}
		}
	}
	if len(added) == 0 && len(next) <= len(base) {
		return nil
	}
	jobs, err := c.oneTime(ctx, t, d)
	if err != nil || jobs.Unrecognized > 0 {
		return errors.New("无法核对单次计划，请先在官方 App 检查并刷新")
	}
	if domesticCS106(d) && len(next) > len(base) && len(next)+len(jobs.Rows) > 8 {
		return errors.New("单次和周期清理计划合计不能超过八条")
	}
	for _, j := range jobs.Rows {
		mask := added[j.Time]
		if !j.Enabled || mask == 0 {
			continue
		}
		if day, e := time.Parse(time.DateOnly, j.Date); e == nil && mask&(1<<((int(day.Weekday())+6)%7)) == 0 {
			continue
		}
		return errors.New(j.Time + " 已有单次安排，请核对日期或改用其他时间")
	}
	return nil
}
