package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

type NightWindow struct {
	Start, End, Zone string
	Enabled          bool
}
type NightEdit struct {
	Base       NightWindow
	Start, End string
}

// DeviceNightModelActivity uses local seconds for this litter box and
// subtracts eight hours for this domestic feeder, including before midnight UTC.
func nightOffset(d Device, zone string) (int, bool) {
	if zone != "UTC+08:00" {
		return 0, false
	}
	switch {
	case d.Product == "10" && d.ModelID == "18":
		return 0, true
	case d.Product == "8" && d.ModelID == "3":
		return 28800, true
	}
	return 0, false
}

func nightWindow(d Device, zone, raw any) (NightWindow, bool) {
	z, _ := zone.(map[string]any)
	m, _ := raw.(map[string]any)
	w := NightWindow{Zone: str(z, "timeZone")}
	offset, ok := nightOffset(d, w.Zone)
	if !ok || len(m) != 3 {
		return w, false
	}
	w.Enabled, ok = m["Switch"].(bool)
	if !ok {
		return w, false
	}
	clock := func(k string) string {
		v, e := strconv.Atoi(str(m, k))
		if e != nil || v < -offset || v >= 86400 || v%60 != 0 {
			return ""
		}
		v = (v + offset) % 86400
		return fmt.Sprintf("%02d:%02d", v/3600, v/60%60)
	}
	w.Start = clock("StartTimeInt")
	w.End = clock("EndTimeInt")
	return w, w.Start != "" && w.End != ""
}

func (c *Client) readNight(ctx context.Context, t string, d Device) (NightWindow, error) {
	zone, e := c.prop(ctx, t, d, "TimeZoneCompose")
	if e != nil {
		return NightWindow{}, e
	}
	raw, e := c.prop(ctx, t, d, "NightMode")
	if e != nil {
		return NightWindow{}, e
	}
	w, ok := nightWindow(d, zone, raw)
	if !ok {
		return w, errors.New("无法核对设备时区或夜间时段")
	}
	return w, nil
}

func (c *Client) ChangeNight(ctx context.Context, t string, d Device, edit NightEdit) error {
	offset, ok := nightOffset(d, edit.Base.Zone)
	if !ok {
		return errors.New("暂不支持该设备或时区")
	}
	seconds := func(s string) (int, bool) {
		v, e := time.Parse("15:04", s)
		return v.Hour()*3600 + v.Minute()*60 - offset, e == nil && v.Format("15:04") == s
	}
	start, a := seconds(edit.Start)
	end, b := seconds(edit.End)
	if !a || !b || start == end {
		return errors.New("请选择两个不同的有效时间")
	}
	current, e := c.readNight(ctx, t, d)
	if e != nil {
		return e
	}
	if current != edit.Base {
		return errors.New("夜间设置已变化，未写入。请刷新后重新编辑")
	}
	want := current
	want.Start = edit.Start
	want.End = edit.End
	if current == want {
		return errors.New("夜间时段没有变化")
	}
	body, _ := json.Marshal(params{"Switch": current.Enabled, "StartTimeInt": start, "EndTimeInt": end})
	var result envelope
	if c.post(ctx, "devices/control", t, property(d, "NightMode", "PUT", string(body)), &result) != nil || !result.ok() {
		return ErrUncertain
	}
	got, e := c.readNight(ctx, t, d)
	if e != nil || got != want {
		return ErrUncertain
	}
	return nil
}
