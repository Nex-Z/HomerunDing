package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

type IntervalEdit struct {
	Previous, Minutes int
	Enabled           *bool
}

func intervalDevice(d Device) bool { return d.Product == "10" && d.ModelID == "18" && !d.IsFeeder() }
func (c *Client) ChangeInterval(ctx context.Context, t string, d Device, e IntervalEdit) error {
	if !intervalDevice(d) || e.Enabled == nil || e.Previous < 1 || e.Previous > 60 || e.Minutes < 1 || e.Minutes > 60 || e.Minutes == e.Previous {
		return errors.New("请为支持的猫砂盆选择新的清理间隔（1 至 60 分钟）")
	}
	read := func(minutes int) error {
		v, err := c.prop(ctx, t, d, "AutoShovel")
		if err != nil {
			return err
		}
		m, ok := v.(map[string]any)
		if !ok || len(m) != 2 || m["Switch"] != *e.Enabled || m["time"] != json.Number(strconv.Itoa(minutes)) {
			return errors.New("自动清理设置已变化或格式未知，请刷新后核对")
		}
		return nil
	}
	if err := read(e.Previous); err != nil {
		return err
	}
	body, _ := json.Marshal(params{"Switch": *e.Enabled, "time": e.Minutes})
	var r envelope
	if c.post(ctx, "devices/control", t, property(d, "AutoShovel", "PUT", string(body)), &r) != nil || !r.ok() || read(e.Minutes) != nil {
		return ErrUncertain
	}
	return nil
}
