package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

func settingName(d Device, action string) string {
	if !strings.HasSuffix(action, "On") && !strings.HasSuffix(action, "Off") {
		return ""
	}
	key := strings.TrimSuffix(strings.TrimSuffix(action, "Off"), "On")
	if d.IsBox() {
		return map[string]string{"lock": "ChildLock", "sand": "AutomaticSandAddingSwitch", "cleaning": "AutoShovel", "night": "NightMode"}[key]
	}
	if d.Product == "8" && d.ModelID == "3" {
		return map[string]string{"lock": "KeyLockStatus", "night": "NightMode", "blockSensor": "BlockSensorSwitch", "outputSensor": "OutputSensorSwitch"}[key]
	}
	return ""
}
func switchValue(v any) (bool, bool) {
	if m, ok := v.(map[string]any); ok {
		v = m["Switch"]
	}
	b, ok := v.(bool)
	return b, ok
}

// Preserve the device's current schedule and interval when toggling a switch.
func settingBody(name string, old any, on bool) (string, error) {
	invalid := errors.New("设备未提供完整的当前设置")
	if _, ok := switchValue(old); !ok {
		return "", invalid
	}
	var body any = on
	if name == "NightMode" || name == "AutoShovel" {
		m, ok := old.(map[string]any)
		if !ok {
			return "", invalid
		}
		p := params{"Switch": on}
		fields := []string{"time"}
		if name == "NightMode" {
			fields = []string{"StartTimeInt", "EndTimeInt"}
		}
		for _, k := range fields {
			if m[k] == nil {
				return "", invalid
			}
			p[k] = m[k]
		}
		body = p
	}
	b, e := json.Marshal(body)
	return string(b), e
}
func (c *Client) changeSetting(ctx context.Context, t string, d Device, action string) error {
	name := settingName(d, action)
	on := strings.HasSuffix(action, "On")
	if name == "" {
		return errors.New("不支持该设置")
	}
	old, e := c.prop(ctx, t, d, name)
	if e != nil {
		return e
	}
	body, e := settingBody(name, old, on)
	if e != nil {
		return e
	}
	if current, _ := switchValue(old); current == on {
		return nil
	}
	var r envelope
	if e = c.post(ctx, "devices/control", t, property(d, name, "PUT", body), &r); e != nil || !r.ok() {
		return ErrUncertain
	}
	v, e := c.prop(ctx, t, d, name)
	got, ok := switchValue(v)
	actual, shapeErr := settingBody(name, v, got)
	if e != nil || !ok || shapeErr != nil || actual != body {
		return ErrUncertain
	}
	return nil
}
