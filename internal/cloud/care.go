package cloud

import (
	"context"
	"errors"
	"strconv"
	"time"
)

type Care struct {
	Key, Name, Last, Days, Interval, Recommended string
	MaxDays                                      int
}

func (c *Client) care(ctx context.Context, t string, d *Device) error {
	if !d.IsBox() && !d.IsFeeder() {
		return nil
	}
	if d.IsBox() {
		var litter params
		err := c.post(ctx, "devices/catLitterInfo", t, params{"deviceSerial": d.Serial}, &litter)
		if errors.Is(err, ErrSession) {
			return err
		}
		d.Settings["LitterType"] = str(litter, "name")
		var tolerance params
		err = c.post(ctx, "devicesWeightTolerance/info", t, params{"deviceSerial": d.Serial}, &tolerance)
		if errors.Is(err, ErrSession) {
			return err
		}
		if grams, e := strconv.Atoi(str(tolerance, "weight")); err == nil && e == nil && grams >= 0 {
			d.Settings["WeightTolerance"] = grams
		}
	}

	items, err := c.readCare(ctx, t, *d)
	if errors.Is(err, ErrSession) {
		return err
	}
	if err != nil {
		d.Warnings = append(d.Warnings, "维护记录暂不可用")
		return nil
	}
	d.Care = items
	return nil
}

var careKinds = map[string]struct {
	name string
	max  int
	box  bool
}{
	"message_grainBucketCleaning":         {"清洗粮桶", 60, false},
	"message_InfraredWipingOfGrainOutlet": {"擦拭出粮口镜片", 60, false},
	"message_sandSiloCleaning":            {"清洗砂仓", 60, true},
	"message_toiletCleaning":              {"清洗集便箱", 7, true},
	"message_infraredWiping":              {"擦拭监测镜片", 30, true},
}

func (c *Client) readCare(ctx context.Context, t string, d Device) ([]Care, error) {
	var r struct{ List []params }
	if err := c.post(ctx, "devicesMaintenance/list", t, params{"deviceSerial": d.Serial, "devicesProductId": d.Product}, &r); err != nil {
		return nil, err
	}
	if r.List == nil {
		return nil, errors.New("无法读取维护记录")
	}
	var items []Care
	for _, x := range r.List {
		key := str(x, "eventKey")
		k := careKinds[key]
		if k.name == "" {
			k.name = "设备维护"
		}
		last := str(x, "resetDate")
		interval := str(x, "days")
		_, err := time.Parse(time.DateOnly, last)
		n, _ := strconv.Atoi(interval)
		if err != nil || n < 1 || n > k.max || k.box && !d.IsBox() || !k.box && !d.IsFeeder() {
			k.max = 0
		}
		items = append(items, Care{Key: key, Name: k.name, Last: last, Days: str(x, "useDays"), Interval: interval, Recommended: str(x, "sysDays"), MaxDays: k.max})
	}
	return items, nil
}

type CareEdit struct {
	Key, Last, Interval, Date string
	Days                      int
}

func (e CareEdit) label(action string) string {
	if action == "careDone" {
		return "登记维护 · " + careKinds[e.Key].name + " · " + e.Date
	}
	return "调整提醒 · " + careKinds[e.Key].name + " · " + strconv.Itoa(e.Days) + " 天"
}
func findCare(items []Care, key string) (Care, bool) {
	var found Care
	for _, v := range items {
		if v.Key == key {
			if found.Key != "" {
				return Care{}, false
			}
			found = v
		}
	}
	return found, found.MaxDays > 0
}
func (e CareEdit) Validate(d Device, action string) (string, error) {
	v, ok := findCare(d.Care, e.Key)
	if !ok || v.Last != e.Last || v.Interval != e.Interval {
		return "", errors.New("维护记录已变化或不可编辑，请刷新后核对")
	}
	switch action {
	case "careDone":
		if e.Date != Today() || e.Date <= v.Last || e.Days != 0 {
			return "", errors.New("请核对今天的日期和上次维护日期")
		}
	case "careDays":
		if e.Date != "" || e.Days < 1 || e.Days > v.MaxDays || strconv.Itoa(e.Days) == v.Interval {
			return "", errors.New("请选择范围内的新提醒周期")
		}
	default:
		return "", errors.New("未知维护操作")
	}
	return e.label(action), nil
}
func (c *Client) ChangeCare(ctx context.Context, t string, d Device, action string, e CareEdit) error {
	items, err := c.readCare(ctx, t, d)
	if err != nil {
		return err
	}
	d.Care = items
	if _, err = e.Validate(d, action); err != nil {
		return err
	}
	path := "devicesMaintenance/rest"
	body := params{"deviceSerial": d.Serial, "eventKey": e.Key}
	last, interval := e.Date, e.Interval
	if action == "careDays" {
		path += "Days"
		body["days"] = e.Days
		last = e.Last
		interval = strconv.Itoa(e.Days)
	}
	if c.post(ctx, path, t, body, nil) != nil {
		return ErrUncertain
	}
	items, err = c.readCare(ctx, t, d)
	v, ok := findCare(items, e.Key)
	if err != nil || !ok || v.Last != last || v.Interval != interval || action == "careDone" && v.Days != "0" {
		return ErrUncertain
	}
	return nil
}
