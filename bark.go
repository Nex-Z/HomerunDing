package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"homerunding/internal/cloud"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type rules struct {
	SyncInterrupted                                              bool
	Outlet                                                       bool
	SessionExpired                                               bool
	Care                                                         bool
	CareDays, CareHour                                           int
	FeedIssues                                                   bool
	Enabled, Alerts, Offline, Recovery, Feeding, Toilet, Summary bool
	Hour                                                         int
}
type barkView struct {
	Rules      rules
	Configured bool
	Server     string
	History    []string
}
type barkState struct {
	Outage         syncNotice
	Outlets        map[string]outletWatch
	Expiry         expiryNotice
	CareSent       map[string]string
	FeedCheckpoint feedCheckpoint
	Observed       time.Time
	Server         string
	Rules          rules
	Key            string
	Previous       map[string]string
	LastDay        string
	History        []string
}

func barkBase() string {
	if v := os.Getenv("HOMERUN_BARK_SERVER"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://api.day.app"
}
func (b barkState) base() string {
	if b.Server != "" {
		return b.Server
	}
	return barkBase()
}
func validServer(u *url.URL) bool {
	return u != nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsPrivate())
}
func destination(raw, base string) (string, string, error) {
	invalid := errors.New("请输入 Bark Key 或 https://服务器/Key 推送地址，内网 IP 也支持 HTTP")
	key := strings.TrimSpace(raw)
	if strings.Contains(key, "://") {
		u, e := url.Parse(key)
		if e != nil || !validServer(u) {
			return "", "", invalid
		}
		base = u.Scheme + "://" + u.Host
		key = strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 2)[0]
		if k := u.Query().Get("device_key"); k != "" {
			key = k
		}
	}
	if !regexp.MustCompile("^[A-Za-z0-9_-]{6,160}$").MatchString(key) {
		return "", "", invalid
	}
	return base, key, nil
}
func push(ctx context.Context, base, key, title, body string) error {
	u, e := url.Parse(base)
	if e != nil || !validServer(u) || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("Bark 服务地址无效")
	}
	b, _ := json.Marshal(map[string]string{"device_key": key, "title": title, "body": body, "group": "HomerunDing"})
	req, e := http.NewRequestWithContext(ctx, "POST", base+"/push", bytes.NewReader(b))
	if e != nil {
		return errors.New("Bark 地址错误")
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("Bark 连接失败")
	}
	defer res.Body.Close()
	var r struct{ Code int }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&r) != nil || r.Code != 200 {
		return fmt.Errorf("Bark 未确认接收（HTTP %d，业务码 %d）", res.StatusCode, r.Code)
	}
	return nil
}
func (a *app) loadBark(ctx context.Context, tx pgx.Tx) (barkState, error) {
	b := barkState{Rules: rules{Alerts: true, Offline: true, Recovery: true, Hour: 21, CareDays: 1, CareHour: 9}}
	var sealed []byte
	if e := tx.QueryRow(ctx, "select config from ding.notifications where singleton for update").Scan(&sealed); e != nil {
		return b, errors.New("无法读取通知配置")
	}
	if len(sealed) > 0 {
		raw, e := a.box.Open(nil, nil, sealed, []byte("bark"))
		if e != nil || json.Unmarshal(raw, &b) != nil {
			return b, errors.New("通知配置解密失败")
		}
	}
	return b, nil
}
func (a *app) saveBark(ctx context.Context, tx pgx.Tx, b barkState) error {
	raw, e := json.Marshal(b)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "update ding.notifications set config=$1 where singleton", a.box.Seal(nil, nil, raw, []byte("bark")))
	if e != nil {
		return errors.New("通知设置保存失败")
	}
	return nil
}
func (b *barkState) record(text string) {
	b.History = append([]string{time.Now().In(china).Format("01-02 15:04") + " · " + text}, b.History...)
	if len(b.History) > 20 {
		b.History = b.History[:20]
	}
}

var china = time.FixedZone("CST", 28800)

func (a *app) barkAPI(ctx context.Context, in input, w http.ResponseWriter) error {
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return errors.New("通知数据库不可用")
	}
	defer tx.Rollback(context.Background())
	b, e := a.loadBark(ctx, tx)
	if e != nil {
		return e
	}
	switch in.Action {
	case "read":
	case "clear":
		b = barkState{Rules: rules{Hour: 21, CareDays: 1, CareHour: 9, Alerts: true, Offline: true, Recovery: true}}
	case "save":
		if in.Value != "" {
			b.Server, b.Key, e = destination(in.Value, b.base())
			if e != nil {
				return e
			}
		}
		if in.Rules.Enabled && b.Key == "" {
			return errors.New("请先填写 Bark Key")
		}
		if in.Rules.Hour < 0 || in.Rules.Hour > 23 {
			return errors.New("摘要时间无效")
		}
		if in.Rules.Care && (in.Rules.CareDays < 1 || in.Rules.CareDays > 7 || in.Rules.CareHour < 0 || in.Rules.CareHour > 23) {
			return errors.New("请选择提前 1 至 7 天和有效的提醒时间")
		}
		if in.Rules.CareDays == 0 {
			in.Rules.CareDays = 1
			in.Rules.CareHour = 9
		}
		b.configureFeed(in.Rules, time.Now(), in.Value != "")
		if !in.Rules.Enabled || !in.Rules.Outlet || !b.Rules.Outlet || in.Value != "" {
			b.Outlets = nil
		}
		if !in.Rules.Enabled || !in.Rules.SyncInterrupted || in.Value != "" {
			b.Outage = syncNotice{}
		}
		b.Rules = in.Rules
		b.Previous = nil
	case "test":
		if b.Key == "" {
			return errors.New("请先保存 Key")
		}
		e = push(ctx, b.base(), b.Key, "HomerunDing", "测试通知 · 家庭设备面板已连接 Bark")
		if e != nil {
			b.record(e.Error())
			if a.saveBark(ctx, tx, b) == nil {
				_ = tx.Commit(ctx)
			}
			return e
		}
		b.record("测试通知已受理")
	default:
		return errors.New("未知通知操作")
	}
	if in.Action != "read" {
		if e = a.saveBark(ctx, tx, b); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return errors.New("通知事务提交失败")
	}
	return json.NewEncoder(w).Encode(barkView{b.Rules, b.Key != "", b.base(), b.History})
}
func (b *barkState) changes(s *cloud.Snapshot, now time.Time) []string {
	old := b.Previous
	next := map[string]string{}
	observed := map[string]bool{}
	var messages, summary []string
	day := now.In(china).Format(time.DateOnly)
	for _, f := range s.Families {
		for _, d := range f.Devices {
			prefix := f.ID + "/" + d.Serial + "/"
			observed[prefix] = true
			name := d.Name
			if b.Rules.Offline {
				k := prefix + "offline"
				if d.Status == "0" {
					next[k] = name + " 离线"
				} else if d.Status != "1" && old[k] != "" {
					next[k] = old[k]
				}
			}
			if b.Rules.Alerts {
				for i, msg := range d.Alerts {
					key := msg
					if i < len(d.AlertKeys) && d.AlertKeys[i] != "" {
						key = d.AlertKeys[i]
					}
					next[prefix+"alert/"+key] = name + " · " + msg
				}
				for k, v := range d.Margin {
					if v != nil && !*v {
						next[prefix+"margin/"+k] = name + " · " + map[string]string{"Drum": "砂仓余量不足", "SandBucket": "补砂桶余量不足", "Dustbin": "集便箱空间不足"}[k]
					}
				}
				for k, v := range old {
					if strings.HasPrefix(k, prefix+"alert/") && containsWarning(d.Warnings, "异常列表暂不可用") || strings.HasPrefix(k, prefix+"margin/") && d.Margin[strings.TrimPrefix(k, prefix+"margin/")] == nil {
						next[k] = v
					}
				}
			}
			activity := func(kind, text string, on bool) {
				summary = append(summary, text)
				if !on {
					return
				}
				k := prefix + "daily/" + kind
				next[k] = day + " " + text
				if strings.HasPrefix(old[k], day+" ") && old[k] != next[k] {
					messages = append(messages, text)
				}
			}
			if d.Feed["timer"] != "" {
				activity("feed", fmt.Sprintf("%s · 今日计划 %s/%s 份，手动 %s 份", name, d.Feed["timer"], d.Feed["total"], d.Feed["manual"]), b.Rules.Feeding)
			}
			if v, ok := d.Settings["Today"].(map[string]any); ok && v["num"] != nil {
				activity("toilet", fmt.Sprintf("%s · 今日如厕 %v 次", name, v["num"]), b.Rules.Toilet)
			}
		}
	}
	// Missing devices and partial daily readings provide no evidence of recovery.
	for k, v := range old {
		parts := strings.SplitN(k, "/", 3)
		if len(parts) != 3 {
			continue
		}
		if !observed[parts[0]+"/"+parts[1]+"/"] || strings.HasPrefix(parts[2], "daily/") && next[k] == "" && strings.HasPrefix(v, day+" ") {
			next[k] = v
		}
	}
	if old != nil {
		for k, v := range next {
			if !strings.Contains(k, "/daily/") && old[k] == "" {
				messages = append(messages, v)
			}
		}
		if b.Rules.Recovery {
			for k, v := range old {
				if !strings.Contains(k, "/daily/") && next[k] == "" {
					messages = append(messages, "已解除 · "+v)
				}
			}
		}
	}
	if b.Rules.Summary && now.In(china).Hour() == b.Rules.Hour && b.LastDay != day && len(summary) > 0 {
		messages = append(messages, "家庭日报\n"+strings.Join(summary, "\n"))
		b.LastDay = day
	}
	b.Previous = next
	return messages
}
func containsWarning(list []string, w string) bool {
	for _, v := range list {
		if v == w {
			return true
		}
	}
	return false
}
func (a *app) notify() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Serialize the decision, delivery and checkpoint across processes.
	tx, e := a.db.Begin(ctx)
	if e != nil {
		a.problem = "通知数据库不可用"
		return
	}
	// Release the notification row before opening the recovery transaction.
	pending := false
	defer func() {
		tx.Rollback(context.Background())
		if pending {
			a.checkSyncNotice(true, a.snapshot.At, push)
		}
	}()
	b, e := a.loadBark(ctx, tx)
	if e != nil {
		a.problem = e.Error()
		return
	}
	if !b.Rules.Enabled || b.Key == "" || a.snapshot == nil {
		return
	}
	pending = !b.Outage.First.IsZero()
	if !a.snapshot.At.After(b.Observed) {
		return
	}
	before := b.Previous
	last := b.LastDay
	now := time.Now()
	priorCare := b.CareSent
	priorFeed := b.FeedCheckpoint
	priorOutlets := b.Outlets
	issues, err := b.feedMessages(ctx, tx, a.snapshot, now)
	if err != nil {
		a.problem = "出粮提醒记录读取失败"
		return
	}
	issues = append(issues, b.careMessages(a.snapshot, now)...)
	issues = append(issues, b.outletMessages(a.snapshot)...)
	if messages := append(issues, b.changes(a.snapshot, now)...); len(messages) > 0 {
		body := strings.Join(messages, "\n")
		if e = push(ctx, b.base(), b.Key, "HomerunDing · 家庭动态", body); e != nil {
			b.Previous = before
			b.LastDay = last
			b.CareSent = priorCare
			b.FeedCheckpoint = priorFeed
			b.retryOutlets(priorOutlets)
			b.record(e.Error())
		} else {
			b.record(body)
		}
	}
	b.Observed = a.snapshot.At
	if e = a.saveBark(ctx, tx, b); e != nil {
		a.problem = e.Error()
		return
	}
	if tx.Commit(ctx) != nil {
		a.problem = "通知状态未能保存"
	}
}
