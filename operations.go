package main

import (
	"context"
	"encoding/json"
	"errors"
	"homerunding/internal/cloud"
	"net/http"
	"sort"
	"time"
)

type input struct {
	BeforeID                                                                      string
	Version                                                                       int
	Once                                                                          cloud.OnceEdit
	Litter                                                                        cloud.LitterEdit
	Tolerance                                                                     cloud.ToleranceEdit
	Clear                                                                         bool
	Sensor                                                                        cloud.SensorEdit
	Interval                                                                      cloud.IntervalEdit
	Care                                                                          cloud.CareEdit
	Night                                                                         cloud.NightEdit
	Base, Meals                                                                   []cloud.Meal
	Rules                                                                         rules
	Email, Phone, Mode, Value, Family, Subject, Metric, Period, Action, RequestID string
	Portions                                                                      int
	Confirm                                                                       bool
}

func (a *app) lookup(b input) (cloud.Device, bool) {
	if a.token == "" {
		return cloud.Device{}, false
	}
	return lookupSnapshot(a.snapshot, b)
}
func lookupSnapshot(snapshot *cloud.Snapshot, b input) (cloud.Device, bool) {
	if snapshot == nil || b.Subject == "" {
		return cloud.Device{}, false
	}
	for _, f := range snapshot.Families {
		if f.ID != b.Family {
			continue
		}
		if b.Metric == "weight" || b.Metric == "toilet" || b.Metric == "petEvents" {
			for _, id := range f.PetIDs {
				if id == b.Subject {
					return cloud.Device{}, true
				}
			}
			continue
		}
		for _, d := range f.Devices {
			if d.Serial == b.Subject {
				return d, true
			}
		}
	}
	return cloud.Device{}, false
}

type report struct {
	RecordedDays []string `json:",omitempty"`
	At           time.Time
	Rows         json.RawMessage
	Warning      string
}

func (a *app) report(ctx context.Context, b input) (report, error) {
	d, ok := a.lookup(b)
	if !ok {
		return report{}, errors.New("请先同步家庭")
	}
	var rows any
	var err error
	switch b.Metric {
	case "history":
		return a.history(ctx, b)
	case "petEvents":
		rows, err = a.c.PetEvents(ctx, a.token, b.Subject, b.Period)
	case "events":
		rows, err = a.c.Events(ctx, a.token, d.Serial, b.Period)
	case "weight", "toilet", "device":
		rows, err = a.c.Trend(ctx, a.token, b.Subject, b.Metric, b.Period)
	default:
		return report{}, errors.New("不支持的统计项目")
	}
	if errors.Is(err, cloud.ErrSession) {
		return report{}, err
	}
	var r report
	if err != nil {
		cached, e := a.savedReport(ctx, b)
		r = cached
		if e != nil {
			return report{}, err
		}
		r.Warning = "云端查询失败，显示上次保存的数据"
		return r, nil
	}
	if events, ok := rows.([]cloud.Event); ok {
		var prior []cloud.Event
		e := a.db.QueryRow(ctx, "select payload from ding.reports where family=$1 and subject=$2 and metric=$3 and period=$4", b.Family, b.Subject, b.Metric, b.Period).Scan(&prior)
		if e == nil {
			rows = mergeEvents(events, prior)
		}
	}
	r.At = time.Now().UTC()
	r.Rows, err = json.Marshal(rows)
	if err != nil {
		return report{}, err
	}
	_, err = a.db.Exec(ctx, `insert into ding.reports(family,subject,metric,period,fetched_at,payload) values($1,$2,$3,$4,$5,$6)
 on conflict(family,subject,metric,period) do update set fetched_at=excluded.fetched_at,payload=excluded.payload`, b.Family, b.Subject, b.Metric, b.Period, r.At, r.Rows)
	if err != nil {
		r.Warning = "数据已获取，但未能保存历史副本"
	}
	return r, nil
}
func (a *app) checkAction(ctx context.Context, b input) (cloud.Device, error) {
	d, ok := a.lookup(b)
	if !ok || d.Serial == "" || b.Metric != "" {
		return d, errors.New("请重新选择设备并确认操作")
	}
	if err := commandConflict(ctx, a.db, d.Serial, b.RequestID); err != nil {
		return d, err
	}
	if age := time.Since(a.snapshot.At); age < 0 || age > 2*time.Minute || a.problem != "" {
		return d, errors.New("请先刷新设备状态")
	}
	if b.Action == "once" {
		_, err := b.Once.Label(d)
		return d, err
	}
	if b.Action == "litter" {
		_, err := b.Litter.Label(d)
		return d, err
	}
	if b.Action == "tolerance" {
		_, err := b.Tolerance.Label(d)
		return d, err
	}
	if b.Action == "careDone" || b.Action == "careDays" {
		_, err := b.Care.Validate(d, b.Action)
		return d, err
	}
	if b.Action == "sensor" {
		if _, err := b.Sensor.Label(d); err != nil {
			return d, err
		}
	}
	return d, a.c.Preflight(ctx, a.token, d, b.Action, b.Portions)
}
func (a *app) act(ctx context.Context, b input, received time.Time) error {
	if err := timelyAction(b.Action, received); err != nil {
		return err
	}
	if !b.Confirm || b.RequestID == "" {
		return errors.New("请重新选择设备并确认操作")
	}
	d, e := a.checkAction(ctx, b)
	if e != nil {
		return e
	}
	label := b.Action
	if b.Action == "once" {
		label, e = b.Once.Label(d)
		if e != nil {
			return e
		}
		b.Portions = 0
	}
	if b.Action == "litter" {
		label, e = b.Litter.Label(d)
		if e != nil {
			return e
		}
		b.Portions = 0
	}
	care := label == "careDone" || label == "careDays"
	if care {
		label, e = b.Care.Validate(d, b.Action)
		if e != nil {
			return e
		}
		b.Portions = 0
	}
	if b.Action == "sensor" {
		label, e = b.Sensor.Label(d)
		if e != nil {
			return e
		}
	}
	if b.Action == "tolerance" {
		label, e = b.Tolerance.Label(d)
		if e != nil {
			return e
		}
		b.Portions = 0
	}
	if e = a.reserve(ctx, b, d.Serial, label, received); e != nil {
		return e
	}
	if e = timelyAction(b.Action, received); e != nil {
		// A delayed commit can outlive the confirmation. Log this as not sent.
		return a.finishCommand(ctx, b, e)
	}
	if care {
		e = a.c.ChangeCare(ctx, a.token, d, b.Action, b.Care)
	} else if b.Action == "once" {
		e = a.c.ChangeOnce(ctx, a.token, d, b.Once)
	} else if b.Action == "litter" {
		e = a.c.ChangeLitter(ctx, a.token, d, b.Litter)
	} else if b.Action == "sensor" {
		e = a.c.ChangeSensor(ctx, a.token, d, b.Sensor)
	} else if b.Action == "tolerance" {
		e = a.c.ChangeTolerance(ctx, a.token, d, b.Tolerance)
	} else if b.Action == "interval" {
		e = a.c.ChangeInterval(ctx, a.token, d, b.Interval)
	} else if b.Action == "nightWindow" {
		e = a.c.ChangeNight(ctx, a.token, d, b.Night)
	} else if b.Action == "cleanPlan" {
		e = a.c.ReplaceCleanPlan(ctx, a.token, d, b.Base, b.Meals, b.Clear)
	} else if b.Action == "plan" {
		e = a.c.ReplacePlan(ctx, a.token, d, b.Base, b.Meals)
	} else {
		e = a.c.Act(ctx, a.token, d, b.Action, b.Portions)
	}
	return a.finishCommand(ctx, b, e)
}
func (a *app) finishCommand(ctx context.Context, b input, e error) error {
	outcome := commandOutcome(b.Action, e)
	if outcome == "unknown" {
		return e
	}
	// A browser disconnect must not prevent recording an already known result.
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if _, err := a.db.Exec(save, "update ding.commands set outcome=$2 where request_id=$1", b.RequestID, outcome); err != nil {
		return errors.New("操作日志更新失败，请先核对设备，勿重复操作")
	}
	return e
}
func commandOutcome(action string, err error) string {
	if errors.Is(err, cloud.ErrUncertain) {
		return "unknown"
	}
	if err != nil {
		return "not_sent"
	}
	switch action {
	case "clean", "fill", "feed":
		return "accepted"
	}
	return "verified"
}
func (a *app) commands(ctx context.Context, b input, w http.ResponseWriter) error {
	view, changed := a.localView(b)
	if view == nil || b.Metric != "" {
		return errors.New("设备不可用")
	}
	rows, e := a.db.Query(ctx, `select c.request_id::text,c.sent_at,c.action,c.portions,c.outcome,coalesce(r.payload,'{}'::jsonb),coalesce(v.payload,'[]'::jsonb)
	from ding.commands c left join ding.reports r on r.family=$2 and r.subject=c.device
	and r.metric='commandReview' and r.period=c.request_id::text
	left join ding.reports v on v.family=$2 and v.subject=c.device and v.metric='commandIntent' and v.period=c.request_id::text
 where c.device=$1 and ($3::text='' or (c.sent_at,c.request_id)<(
 select sent_at,request_id from ding.commands where device=$1 and request_id=nullif($3::text,'')::uuid))
 order by c.sent_at desc,c.request_id desc limit 31`, b.Subject, b.Family, b.BeforeID)
	if e != nil {
		return errors.New("查询失败")
	}
	defer rows.Close()
	type item struct {
		Intent   []string `json:",omitempty"`
		HasMore  bool     `json:",omitempty"`
		ID       string
		Review   commandReview
		At       time.Time
		Action   string
		Portions int
		Outcome  string
	}
	out := []item{}
	for rows.Next() {
		var i item
		if rows.Scan(&i.ID, &i.At, &i.Action, &i.Portions, &i.Outcome, &i.Review, &i.Intent) != nil {
			return errors.New("无法读取操作")
		}
		out = append(out, i)
	}
	if rows.Err() != nil {
		return errors.New("操作记录不完整")
	}
	if len(out) > 30 {
		out = out[:30]
		out[29].HasMore = true
	}
	select {
	case <-changed:
		if current, _ := a.localView(b); current == nil {
			return errors.New("家庭已变更，请重新打开日志")
		}
	default:
	}
	return json.NewEncoder(w).Encode(out)
}

const reserveCommand = `insert into ding.commands(request_id,device,action,portions,sent_at)
   select $1,$2,$3,$4,statement_timestamp() where not exists(select 1 from ding.commands where device=$2 and outcome<>'not_sent' and sent_at>statement_timestamp()-interval '60 seconds') on conflict do nothing`

func mergeEvents(current, previous []cloud.Event) []cloud.Event {
	seen := map[string]bool{}
	out := []cloud.Event{}
	for _, e := range append(current, previous...) {
		key := e.ID
		if key == "" {
			key = e.Time + "|" + e.Title
		}
		if !seen[key] {
			out = append(out, e)
			seen[key] = true
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func (a *app) savedReport(ctx context.Context, b input) (report, error) {
	var r report
	err := a.db.QueryRow(ctx, "select fetched_at,payload from ding.reports where family=$1 and subject=$2 and metric=$3 and period=$4", b.Family, b.Subject, b.Metric, b.Period).Scan(&r.At, &r.Rows)
	return r, err
}
