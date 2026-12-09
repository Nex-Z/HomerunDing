package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

// Only known protocols are eligible for writes. A user-editable name never grants a capability.
func (d Device) Actions() []string {
	if d.IsBox() {
		return []string{"clean", "fill"}
	}
	if d.Product == "8" && d.ModelID == "3" {
		return []string{"feed"}
	}
	return nil
}
func command(d Device, action string, n int) (params, error) {
	invalid := errors.New("设备或份数不支持此操作")
	allowed := false
	for _, x := range d.Actions() {
		if x == action {
			allowed = true
		}
	}
	if !allowed {
		return nil, invalid
	}
	domain, resource, id, body := "customDomain", "global", "", strconv.Itoa(n)
	switch action {
	case "clean":
		if n != 0 {
			return nil, invalid
		}
		id = "ManualShovel"
		body = `{"value":null}`
	case "fill":
		if n < 1 || n > 3 {
			return nil, invalid
		}
		id = "AutomaticSand"
	case "feed":
		if n < 1 || n > 8 {
			return nil, invalid
		}
		domain = "global"
		resource = "PetFeederRes"
		id = "ManualFeed"
	default:
		return nil, invalid
	}
	h, _ := json.Marshal(params{"Content-Type": "application/json", "deviceSerial": d.Serial, "localIndex": 0, "resourceCategory": resource, "domainIdentifier": domain, "actionIdentifier": id})
	return params{"headers": string(h), "method": "PUT", "body": body, "url": "/api/v3/device/otap/action"}, nil
}
func (c *Client) Preflight(ctx context.Context, t string, d Device, action string, n int) error {
	setting := settingName(d, action)
	if action == "plan" {
		if !d.PlanEditable || n != 0 {
			return errors.New("该设备不支持修改计划")
		}
	} else if _, e := command(d, action, n); e != nil && (setting == "" || n != 0) {
		return e
	}
	var status params
	if e := c.post(ctx, "devices/status", t, params{"deviceSerial": d.Serial}, &status); e != nil {
		return e
	}
	if str(status, "status") != "1" {
		return errors.New("设备未确认在线")
	}
	if d.IsBox() && (setting == "" || action == "cleaningOn" || action == "sandOn" || action == "nightOff") {
		v, e := c.prop(ctx, t, d, "KittenProtection")
		if e != nil || v != false {
			return errors.New("幼猫保护已开启或状态未知")
		}
	}
	if action == "feed" {
		jam, e := c.prop(ctx, t, d, "DeviceJamStatus")
		if e != nil || jam != false {
			return errors.New("出粮通道堵塞或状态未知，请先检查喂食器")
		}
	}
	var alerts struct{ List []params }
	if e := c.post(ctx, "devicesExceptionStatus/list", t, params{"deviceSerial": d.Serial}, &alerts); e != nil {
		return e
	}
	if alerts.List == nil {
		return errors.New("无法确认设备异常状态")
	}
	for _, a := range alerts.List {
		key := str(a, "detailsTopKey")
		if maintenance(key) {
			continue
		}
		return errors.New("设备存在异常，请先在官方 App 检查处理")
	}
	return nil
}
func (c *Client) Act(ctx context.Context, t string, d Device, action string, n int) error {
	if settingName(d, action) != "" {
		return c.changeSetting(ctx, t, d, action)
	}
	p, e := command(d, action, n)
	if e != nil {
		return e
	}
	var r envelope
	if e = c.post(ctx, "devices/control", t, p, &r); e != nil {
		return e
	}
	if !r.ok() {
		return errors.New("设备未返回明确的受理状态")
	}
	return nil
}
