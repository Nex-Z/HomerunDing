package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type envelope struct {
	Data any
	Meta struct{ Code json.RawMessage }
	Code json.RawMessage
}

func (r envelope) ok() bool {
	code := r.Meta.Code
	if len(code) == 0 {
		code = r.Code
	}
	return strings.Trim(string(code), "\"") == "200"
}
func property(d Device, name, method, body string) params {
	domain, resource := "customDomain", "global"
	if d.IsFeeder() {
		domain, resource = "global", "PetFeederRes"
	}
	if name == "TimeZoneCompose" {
		domain, resource = "TimeMgr", "global"
	}
	h, _ := json.Marshal(params{"deviceSerial": d.Serial, "domainIdentifier": domain, "resourceCategory": resource, "localIndex": 0, "propIdentifier": name, "Content-Type": "application/json"})
	return params{"headers": string(h), "method": method, "body": body, "url": "/api/v3/device/otap/prop"}
}
func (c *Client) prop(ctx context.Context, t string, d Device, name string) (any, error) {
	var result any
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(700 * time.Millisecond):
			}
		}
		result, err = c.readProperty(ctx, t, d, name)
		if err == nil || errors.Is(err, ErrSession) {
			return result, err
		}
	}
	return nil, err
}
func (c *Client) readProperty(ctx context.Context, t string, d Device, name string) (any, error) {
	var r envelope
	if e := c.post(ctx, "devices/control", t, property(d, name, "GET", "{}"), &r); e != nil {
		return nil, e
	}
	if !r.ok() {
		return nil, errors.New("设备属性读取失败")
	}
	return r.Data, nil
}
func (c *Client) metrics(ctx context.Context, t string, d *Device) error {
	d.Settings = map[string]any{}
	var names []string
	if d.IsBox() {
		names = []string{"AutoShovel", "AutomaticSandAddingSwitch", "KittenProtection", "ChildLock", "NightMode", "ShovelPlan", "TimeZoneCompose"}
		var day params
		e := c.post(ctx, "devicesToiletData/doData", t, params{"deviceSerial": d.Serial, "doDate": Today()}, &day)
		if errors.Is(e, ErrSession) {
			return e
		}
		if e == nil {
			d.Settings["Today"] = map[string]any(day)
		}
	} else if d.IsFeeder() {
		names = []string{"NextMealInfo", "Desiccant", "KeyLockStatus", "NightMode", "OutPutSensorStatus", "LackFood", "OutputSensorSwitch", "BlockSensorSwitch", "DeviceJamStatus", "TimeZoneCompose"}
	}
	for _, n := range names {
		v, e := c.prop(ctx, t, *d, n)
		if errors.Is(e, ErrSession) {
			return e
		}
		if e == nil {
			d.Settings[n] = v
		} else {
			d.Warnings = append(d.Warnings, n+" 暂不可用")
		}
	}
	if w, ok := nightWindow(*d, d.Settings["TimeZoneCompose"], d.Settings["NightMode"]); ok {
		d.Settings["NightWindow"] = w
	}
	loadCleanPlan(d)
	return c.readSensors(ctx, t, d)
}
func maintenance(k string) bool {
	switch k {
	case "petFeeder_input_suggestCleaningAfterXDays", "petFeeder_text_itHasBeenUsedForXDaysAndUrgentlyNeedsToWipeTheInfraredLens", "petFeeder_text_dryingHasExpired", "catLitterBox_text_sandSiloCleaning", "catLitterBox_text_toiletCleaning", "catLitterBox_text_RecommendedWipeAndMonitorInfraredLensProlongedUseCauseDust":
		return true
	}
	return false
}
func eventTitle(key string, data params) string {
	switch key {
	case "catLitterBox_text_ToiletData":
		title := "如厕"
		if x := str(data, "x"); x != "" {
			title += " · " + x + " 秒"
		}
		if g, e := strconv.Atoi(str(data, "y")); e == nil && g > 0 {
			title += fmt.Sprintf(" · %.3f kg", float64(g)/1000)
		}
		return title
	case "catLitterBox_text_autoShovelNotifySuccess":
		return "自动清理成功"
	case "catLitterBox_text_equipmentSandReplenishmentSuccessful":
		return "补砂成功"
	case "catLitterBox_text_buttonCleaningSuccessful":
		return "按键清理成功"
	case "catLitterBox_text_autoAddLitterNotifyReset":
		return "补砂已终止"
	}
	return key
}

// The domestic app reports either a completed portion count or delivered-planned.
// Multiple attempts may belong to one meal, so never sum these as a daily total.
func parseFeed(raw string) (string, bool) {
	left, right, partial := strings.Cut(raw, "-")
	done, err := strconv.Atoi(left)
	const unknown = "计划出粮 · 结果待核对"
	if err != nil || done < 0 {
		return unknown, false
	}
	if !partial {
		if done == 0 {
			return unknown, false
		}
		return fmt.Sprintf("计划出粮成功 · %d 份", done), false
	}
	total, err := strconv.Atoi(right)
	if err != nil || total <= done {
		return unknown, false
	}
	if done == 0 {
		return fmt.Sprintf("计划出粮失败 · %d 份未出", total), true
	}
	return fmt.Sprintf("部分出粮 · 已出 %d 份，剩余 %d 份未出", done, total-done), true
}
