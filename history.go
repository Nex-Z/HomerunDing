package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"homerunding/internal/cloud"
	"strings"
	"time"
)

// Return only the requested device, even when several families share the database.
func (a *app) history(ctx context.Context, b input) (report, error) {
	day, e := time.ParseInLocation(time.DateOnly, b.Period, china)
	if e != nil {
		return report{}, errors.New("日期无效")
	}
	rows, e := a.db.Query(ctx, `select observed_at,d from ding.history h
 cross join lateral jsonb_array_elements(h.families) f
 cross join lateral jsonb_array_elements(case when jsonb_typeof(f->'Devices')='array' then f->'Devices' else '[]'::jsonb end) d
 where observed_at >= $1 and observed_at < $2 and f->>'ID'=$3 and d->>'Serial'=$4 order by observed_at desc`, day, day.AddDate(0, 0, 1), b.Family, b.Subject)
	if e != nil {
		return report{}, errors.New("无法读取历史快照")
	}
	defer rows.Close()
	out := []cloud.Event{}
	previous := ""
	for rows.Next() {
		var at time.Time
		var d cloud.Device
		if rows.Scan(&at, &d) != nil {
			return report{}, errors.New("历史快照格式异常")
		}
		status := map[string]string{"1": "在线", "0": "离线"}[d.Status]
		if status == "" {
			status = "状态未知"
		}
		parts := []string{status}
		if d.Feed != nil {
			parts = append(parts, "计划出粮 "+d.Feed["timer"]+"/"+d.Feed["total"]+" 份", "手动 "+d.Feed["manual"]+" 份")
		}
		if today, ok := d.Settings["Today"].(map[string]any); ok && today["num"] != nil {
			parts = append(parts, fmt.Sprintf("如厕 %v 次", today["num"]))
		}
		for _, k := range []string{"Drum", "SandBucket", "Dustbin"} {
			if v := d.Margin[k]; v != nil && !*v {
				parts = append(parts, map[string]string{"Drum": "砂仓不足", "SandBucket": "补砂桶不足", "Dustbin": "集便箱空间不足"}[k])
			}
		}
		parts = append(parts, d.Alerts...)
		parts = append(parts, d.Warnings...)
		title := strings.Join(parts, " · ")
		if title == previous {
			continue
		}
		previous = title
		out = append(out, cloud.Event{Time: at.In(china).Format(time.DateTime), Title: title})
	}
	if rows.Err() != nil {
		return report{}, errors.New("历史查询中断")
	}
	raw, e := json.Marshal(out)
	return report{At: time.Now(), Rows: raw}, e
}
