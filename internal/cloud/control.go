package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

var ErrUncertain = errors.New("执行结果未知，请先核对设备和时间线，勿重复操作")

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
	if action == "interval" || action == "sensor" {
		if !domesticCS106(d) || n != 0 {
			return errors.New("该设备不支持此设置")
		}
	} else if action == "nightWindow" {
		if _, ok := nightOffset(d, "UTC+08:00"); !ok || n != 0 {
			return errors.New("不支持修改夜间时段")
		}
	} else if action == "cleanPlan" {
		if !domesticCS106(d) || !d.PlanEditable || n != 0 {
			return errors.New("清理计划暂不可编辑")
		}
	} else if action == "plan" {
		if !d.IsFeeder() || !d.PlanEditable || n != 0 {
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
	if setting != "" && (action == "blockSensorOn" || action == "outputSensorOn") {
		return nil
	}
	if action == "feed" {
		if d.Product == "8" && d.ModelID == "3" {
			enabled, e := c.prop(ctx, t, d, "BlockSensorSwitch")
			if e != nil || enabled != true {
				return errors.New("堵粮感应未开启或状态未知，请先在设备设置中核对")
			}
		}
		jam, e := c.prop(ctx, t, d, "DeviceJamStatus")
		if e != nil || jam != false {
			return errors.New("出粮通道堵塞或状态未知，请先检查喂食器")
		}
		outlet, e := c.prop(ctx, t, d, "OutPutSensorStatus")
		if e == nil && outlet == "Block" {
			return errors.New("出粮口传感器检测到遮挡，请检查食盆和出粮口")
		}
		if e != nil || outlet != "Normal" {
			return errors.New("无法确认出粮口畅通，请检查喂食器")
		}
		low, e := c.prop(ctx, t, d, "LackFood")
		if e != nil || low != false {
			return errors.New("余粮不足或状态未知，请检查粮桶")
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
	if action == "clean" || action == "fill" || action == "sensor" || action == "cleanPlan" {
		var state struct {
			Online *bool `json:"online_status"`
			Inside *bool `json:"cat_inside"`
			Nearby *bool `json:"cat_nearby"`
			Status *int  `json:"status"`
			Full   *bool `json:"waste_bin_full_status"`
			Refill *bool `json:"refill_remain_status"`
		}
		// Cloud properties are last reported values. Never infer physical clearance.
		if !c.deviceRead(ctx, t, d.Serial, "properties", &state) || state.Online == nil || !*state.Online || state.Inside == nil || state.Nearby == nil || state.Status == nil {
			return errors.New("无法核对猫咪感应和设备状态，请稍后重试")
		}
		if *state.Inside || *state.Nearby {
			return errors.New("设备上报猫咪在盆内或附近，请等猫咪离开后再检查")
		}
		if *state.Status != 0 {
			return errors.New("猫砂盆未处于空闲状态，请先查看设备")
		}
		if action == "clean" && (state.Full == nil || *state.Full) {
			return errors.New("请检查集便箱余量")
		}
		if action == "fill" && (state.Refill == nil || !*state.Refill) {
			return errors.New("请检查补砂桶余量")
		}
	}
	return nil
}
func (c *Client) Act(ctx context.Context, t string, d Device, action string, n int) error {
	if settingName(d, action) != "" {
		if n != 0 {
			return errors.New("设置不接受份数")
		}
		return c.changeSetting(ctx, t, d, action)
	}
	p, e := command(d, action, n)
	if e != nil {
		return e
	}
	var r envelope
	if e = c.post(ctx, "devices/control", t, p, &r); e != nil || !r.ok() {
		return ErrUncertain
	}
	return nil
}
