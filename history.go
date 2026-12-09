package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"homerunding/internal/cloud"
	"slices"
	"strings"
	"time"
)

type reading struct{ Name, Value string }
type observation struct {
	Time, Title       string
	Changes, Readings []reading
}

func observedFields(d cloud.Device) []reading {
	status := map[string]string{"1": "在线", "0": "离线"}[d.Status]
	if status == "" {
		status = "未知"
	}
	fields := []reading{{"连接", status}}
	add := func(name string, v any) {
		if v != nil {
			fields = append(fields, reading{name, fmt.Sprint(v)})
		}
	}
	flag := func(name string, v any, on, off string) {
		if b, ok := v.(bool); ok {
			if b {
				add(name, on)
			} else {
				add(name, off)
			}
		}
	}
	if d.Feed != nil {
		for _, p := range [][2]string{{"timer", "计划已出粮"}, {"total", "计划总量"}, {"manual", "手动出粮"}} {
			if n := countValue(d.Feed[p[0]]); n != nil {
				add(p[1], fmt.Sprint(n)+" 份")
			}
		}
	}
	s := d.Settings
	if today, ok := s["Today"].(map[string]any); ok {
		add("如厕次数", metricCount(today["num"]))
	}
	for _, p := range [][2]string{{"Drum", "砂仓"}, {"SandBucket", "补砂桶"}, {"Dustbin", "集便箱空间"}} {
		if v := d.Margin[p[0]]; v != nil {
			flag(p[1], *v, "充足", "不足")
		}
	}
	flag("幼猫保护", s["KittenProtection"], "开启", "关闭")
	if clean, ok := s["AutoShovel"].(map[string]any); ok {
		flag("自动清理", clean["Switch"], "开启", "关闭")
	}
	flag("自动补砂", s["AutomaticSandAddingSwitch"], "开启", "关闭")
	flag("余粮", s["LackFood"], "不足", "充足")
	flag("卡粮", s["DeviceJamStatus"], "已上报", "未上报")
	switch s["OutPutSensorStatus"] {
	case "Block":
		add("出粮口", "遮挡")
	case "Normal":
		add("出粮口", "正常")
	}
	flag("外接电源", s["PowerConnected"], "已连接", "未连接")
	flag("备用电池", s["BatteryPresent"], "已安装", "未安装")
	if dry, ok := s["Desiccant"].(map[string]any); ok {
		if n := metricCount(dry["RemainingDays"]); n != nil {
			add("干燥剂剩余", fmt.Sprint(n)+" 天")
		}
	}
	if len(d.Alerts) > 0 {
		add("设备提醒", strings.Join(d.Alerts, "\n\n"))
	}
	if len(d.Warnings) > 0 {
		add("读取提示", historyLabels.Replace(strings.Join(d.Warnings, "\n\n")))
	}
	return fields
}

var historyLabels = strings.NewReplacer(
	"AutomaticSandAddingSwitch", "自动补砂", "AutoShovel", "自动清理", "KittenProtection", "幼猫保护",
	"ChildLock", "童锁", "NightMode", "夜间模式", "ShovelPlan", "清理计划", "TimeZoneCompose", "时区",
	"NextMealInfo", "下一餐", "Desiccant", "干燥剂", "KeyLockStatus", "童锁", "OutPutSensorStatus", "出粮口",
	"LackFood", "余粮", "OutputSensorSwitch", "出粮检测", "BlockSensorSwitch", "堵粮感应", "DeviceJamStatus", "卡粮状态",
)

func changedFields(before, after []reading) []reading {
	old := map[string]string{}
	for _, r := range before {
		old[r.Name] = r.Value
	}
	changes := []reading{}
	for _, r := range after {
		v, ok := old[r.Name]
		if !ok {
			v = "未记录"
		}
		if v != r.Value {
			changes = append(changes, reading{r.Name, v + " → " + r.Value})
		}
		delete(old, r.Name)
	}
	for _, r := range before {
		if _, ok := old[r.Name]; ok {
			changes = append(changes, reading{r.Name, r.Value + " → 未记录"})
		}
	}
	return changes
}

// Compare in capture order so unrelated later household changes cannot move
// the first observation of a device change forward in time.
func (a *app) history(ctx context.Context, b input) (report, error) {
	day, e := time.ParseInLocation(time.DateOnly, b.Period, china)
	if e != nil {
		return report{}, errors.New("日期无效")
	}
	rows, e := a.db.Query(ctx, `select observed_at,d from ding.history h
 cross join lateral jsonb_array_elements(h.families) f
 cross join lateral jsonb_array_elements(case when jsonb_typeof(f->'Devices')='array' then f->'Devices' else '[]'::jsonb end) d
 where observed_at >= $1 and observed_at < $2 and f->>'ID'=$3 and d->>'Serial'=$4 order by observed_at,h.id`, day, day.AddDate(0, 0, 1), b.Family, b.Subject)
	if e != nil {
		return report{}, errors.New("无法读取历史快照")
	}
	defer rows.Close()
	out := []observation{}
	var previous []reading
	for rows.Next() {
		var at time.Time
		var d cloud.Device
		if rows.Scan(&at, &d) != nil {
			return report{}, errors.New("历史快照格式异常")
		}
		current := observedFields(d)
		row := observation{Time: at.In(china).Format(time.DateTime), Title: "当天首次记录", Readings: current, Changes: []reading{}}
		if previous != nil {
			row.Changes = changedFields(previous, current)
			if len(row.Changes) == 0 {
				continue
			}
			row.Title = fmt.Sprintf("%d 项变化", len(row.Changes))
		}
		previous = current
		out = append(out, row)
	}
	if rows.Err() != nil {
		return report{}, errors.New("历史查询中断")
	}
	slices.Reverse(out)
	raw, e := json.Marshal(out)
	return report{At: time.Now(), Rows: raw}, e
}
