package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

func Today() string { return time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly) }
func (d Device) IsBox() bool {
	return d.Product == "10" && (d.ModelID == "36" || d.ModelID == "18") || strings.EqualFold(d.Model, "CS106")
}
func (d Device) IsFeeder() bool {
	return d.Product == "8" && d.ModelID == "3" || strings.Contains(strings.ToLower(d.Category), "feed") || strings.Contains(d.Name, "喂食") || strings.HasPrefix(strings.ToUpper(d.Serial), "GDA")
}
func (c *Client) live(ctx context.Context, t string, d *Device) error {
	var status params
	e := c.post(ctx, "devices/status", t, params{"deviceSerial": d.Serial}, &status)
	if errors.Is(e, ErrSession) {
		return e
	}
	if e == nil && str(status, "status") != "" {
		d.Status = str(status, "status")
	}
	if e := c.metrics(ctx, t, d); e != nil {
		return e
	}
	if !d.IsFeeder() {
		return nil
	}
	if err := c.mealPlan(ctx, t, d); errors.Is(err, ErrSession) {
		return err
	} else if err != nil {
		d.Warnings = append(d.Warnings, "设备喂食计划暂不可用")
	}
	var feed params
	e = c.post(ctx, "devicesDynamic/doDataFeed", t, params{"deviceSerial": d.Serial, "doDate": Today()}, &feed)
	if errors.Is(e, ErrSession) {
		return e
	}
	if e != nil || feed == nil {
		d.Warnings = append(d.Warnings, "今日喂食统计暂不可用")
		return nil
	}
	d.Feed = map[string]string{"manual": str(feed, "manualNum"), "timer": str(feed, "timerNum"), "total": str(feed, "timerTotalNum")}
	return nil
}

type Event struct {
	FeedIssue       bool `json:",omitempty"`
	Serial, UUID    string
	ID, Time, Title string
	Pets            []string
}

func (c *Client) Events(ctx context.Context, t, serial, date string) ([]Event, error) {
	return c.timeline(ctx, t, "devicesDynamic/list", params{"deviceSerial": serial, "doDate": date}, date)
}
func (c *Client) PetEvents(ctx context.Context, t, id, date string) ([]Event, error) {
	if _, e := strconv.ParseUint(id, 10, 64); e != nil {
		return nil, errors.New("宠物标识无效")
	}
	return c.timeline(ctx, t, "petDynamic/list", params{"petId": json.Number(id), "doDate": date}, date)
}
func (c *Client) timeline(ctx context.Context, t, path string, p params, date string) ([]Event, error) {
	if _, e := time.Parse(time.DateOnly, date); e != nil {
		return nil, errors.New("日期格式错误")
	}
	rows, e := c.list(ctx, t, path, p)
	if e != nil {
		return nil, e
	}
	out := []Event{}
	for _, r := range rows {
		body, _ := r["body"].(map[string]any)
		data, _ := body["data"].(map[string]any)
		ev := Event{Serial: str(r, "deviceSerial"), UUID: str(body, "eventUUID"), ID: str(r, "id"), Time: str(r, "time")}
		key := str(body, "title")
		if key == "petFeeder_text_successfullyProducedXPortionsOfGrainTimer" {
			ev.Title, ev.FeedIssue = parseFeed(str(data, "x"))
		} else {
			ev.Title = eventTitle(key, data)
		}
		if ev.Title == "" {
			ev.Title = str(r, "general")
		}
		pets, _ := r["petList"].([]any)
		for _, v := range pets {
			p, _ := v.(map[string]any)
			if n := str(p, "nikename"); n != "" {
				ev.Pets = append(ev.Pets, n)
			}
		}
		out = append(out, ev)
	}
	return out, nil
}

type Point struct {
	Seconds *float64
	Label   string
	Value   *float64
}

func (c *Client) Trend(ctx context.Context, t, id, metric, period string) ([]Point, error) {
	route := map[string]string{"day": "dateList", "week": "weekList", "month": "monthList"}[period]
	if route == "" {
		return nil, errors.New("周期无效")
	}
	group, key := "petToiletData", "count"
	p := params{"petId": id}
	if metric == "device" {
		group = "devicesToiletData"
		p = params{"deviceSerial": id}
	} else if metric == "weight" {
		group = "petWeight"
		key = "weight"
	} else if metric != "toilet" {
		return nil, errors.New("指标无效")
	}
	if metric != "device" {
		if _, e := strconv.ParseInt(id, 10, 64); e == nil {
			p["petId"] = json.Number(id)
		}
	}
	var r struct{ List []params }
	if e := c.post(ctx, group+"/"+route, t, p, &r); e != nil {
		return nil, e
	}
	if r.List == nil {
		return nil, errors.New("统计数据缺少列表")
	}
	out := []Point{}
	for _, row := range r.List {
		point := Point{}
		if n, e := strconv.ParseFloat(str(row, "avgTimes"), 64); e == nil && n >= 0 && n < 1e9 {
			point.Seconds = &n
		}
		for _, k := range []string{"doDate", "doMonth", "weeek", "week", "doWeek", "date"} {
			if point.Label = str(row, k); point.Label != "" {
				break
			}
		}
		if n, e := strconv.ParseFloat(str(row, key), 64); e == nil && n >= 0 && n < 1e9 && (metric != "weight" || n > 0) {
			if metric == "weight" {
				n /= 1000
			}
			point.Value = &n
		}
		out = append(out, point)
	}
	return out, nil
}

type Meal struct {
	Time           string
	Enabled        bool
	Mask, Portions int
}

func decodeMeals(v any, meals *[]Meal) {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			decodeMeals(item, meals)
		}
	case map[string]any:
		for _, item := range x {
			decodeMeals(item, meals)
		}
	case string:
		if len(x) < 9 || (x[0] != '0' && x[0] != '1') {
			return
		}
		mask, e := strconv.ParseUint(x[1:3], 16, 8)
		if e != nil {
			return
		}
		tm, e := time.Parse("1504", x[3:7])
		if e != nil {
			return
		}
		i := strings.LastIndexByte(x, '_')
		if i < 7 {
			return
		}
		n, e := strconv.Atoi(x[i+1:])
		if e != nil || n < 1 {
			return
		}
		*meals = append(*meals, Meal{tm.Format("15:04"), x[0] == '1', int(mask), n})
	}
}
func (c *Client) mealPlan(ctx context.Context, t string, d *Device) error {
	v, e := c.prop(ctx, t, *d, "MealPlan")
	if e != nil {
		return e
	}
	var meals []Meal
	decodeMeals(v, &meals)
	if len(meals) == 0 {
		return errors.New("暂无可解析计划")
	}
	sort.Slice(meals, func(i, j int) bool { return meals[i].Time < meals[j].Time })
	d.Plan, _ = json.Marshal(meals)
	encoded, err := encodePlan(meals)
	d.PlanEditable = d.Product == "8" && d.ModelID == "3" && err == nil && matchesPlan(v, encoded)
	return nil
}
