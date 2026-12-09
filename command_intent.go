package main

import (
	"fmt"
	"strings"
	"time"
)

// Store only displayable requested values, never the request body or credentials.
// These describe intent even when a subsequent device check prevents a write.
func commandIntent(b input) []string {
	clock := func(s string) bool { t, err := time.Parse("15:04", s); return err == nil && t.Format("15:04") == s }
	switch b.Action {
	case "interval":
		return []string{fmt.Sprintf("清理间隔 %d 分钟", b.Interval.Minutes)}
	case "nightWindow":
		if clock(b.Night.Start) && clock(b.Night.End) {
			end := b.Night.End
			if end < b.Night.Start {
				end = "次日 " + end
			}
			return []string{b.Night.Start + " 至 " + end}
		}
	case "plan", "cleanPlan":
		if b.Action == "cleanPlan" && b.Clear && len(b.Meals) == 0 {
			return []string{"清空定时清理计划"}
		}
		if len(b.Meals) > 32 {
			return nil
		}
		var lines []string
		for _, m := range b.Meals {
			if !clock(m.Time) || m.Mask < 1 || m.Mask > 127 {
				return nil
			}
			var days []string
			for i, d := range []rune("一二三四五六日") {
				if m.Mask&(1<<i) != 0 {
					days = append(days, string(d))
				}
			}
			repeat := "周" + strings.Join(days, "、")
			if m.Mask == 127 {
				repeat = "每天"
			}
			line := m.Time + " · " + repeat
			if b.Action == "plan" {
				line += fmt.Sprintf(" · %d 份", m.Portions)
			}
			if !m.Enabled {
				line += " · 关闭"
			}
			lines = append(lines, line)
		}
		return lines
	}
	return nil
}
