package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

func (a *app) api(w http.ResponseWriter, r *http.Request) {
	received := time.Now()
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, msg string) {
		log.Printf("local request rejected status=%d reason=%s", status, msg)
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	if r.Header.Get("X-HomerunDing") != "1" {
		fail(403, "缺少本地请求标识")
		return
	}
	if r.URL.Path == "/api/state" && r.Method == "GET" {
		data, _ := a.updates.current()
		w.Write(data)
		return
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
		fail(405, "请求方式错误")
		return
	}
	var b input
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&b) != nil {
		fail(400, "请求格式错误")
		return
	}
	ctx := r.Context()
	if r.URL.Path == "/api/commands" {
		if e := a.commands(ctx, b, w); e != nil {
			fail(400, e.Error())
		}
		return
	}
	if r.URL.Path == "/api/report-cache" || (r.URL.Path == "/api/report" && b.Metric == "history") {
		result, e := a.localReport(ctx, b)
		if e != nil {
			fail(400, e.Error())
			return
		}
		json.NewEncoder(w).Encode(result)
		return
	}
	readsReport := r.URL.Path == "/api/report" || r.URL.Path == "/api/command-evidence"
	if readsReport {
		// Order report merges without queuing commands behind a report.
		a.reportMu.Lock()
		defer a.reportMu.Unlock()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.publish()
	if readsReport && ctx.Err() != nil {
		return
	}
	switch r.URL.Path {
	case "/api/bark":
		if a.token == "" {
			fail(401, "请先登录")
			return
		}
		if e := a.barkAPI(ctx, b, w); e != nil {
			fail(400, e.Error())
		}
		return
	case "/api/report":
		result, e := a.report(ctx, b)
		if e != nil {
			fail(400, e.Error())
			return
		}
		a.enrichTimeline(ctx, b, &result)
		a.markRecordedDays(ctx, b, &result)
		json.NewEncoder(w).Encode(result)
		return
	case "/api/command-evidence":
		result, e := a.evidence(ctx, b)
		if e != nil {
			fail(400, e.Error())
			return
		}
		json.NewEncoder(w).Encode(result)
		return
	case "/api/command-review":
		result, e := a.saveReview(ctx, b)
		if e != nil {
			fail(409, e.Error())
			return
		}
		json.NewEncoder(w).Encode(result)
		return
	case "/api/litter-options":
		d, ok := a.lookup(b)
		if !ok || b.Metric != "" {
			fail(400, "请重新选择设备")
			return
		}
		options, e := a.c.LitterOptions(ctx, a.token, d)
		if e != nil {
			fail(400, e.Error())
			return
		}
		// Existing open tabs expect only the preset names.
		if b.Action == "catalog" {
			json.NewEncoder(w).Encode(options)
		} else {
			json.NewEncoder(w).Encode(options.Names)
		}
		return
	case "/api/check-action":
		d, e := a.checkAction(ctx, b)
		if e == nil && b.Action == "once" {
			e = a.c.CheckOnce(ctx, a.token, d, b.Once)
		}
		if e == nil && b.Action == "litter" {
			e = a.c.CheckLitter(ctx, a.token, d, b.Litter)
		}
		if e != nil {
			fail(409, e.Error())
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ready": true})
		return
	case "/api/action":
		if e := a.act(ctx, b, received); e != nil {
			fail(409, e.Error())
			return
		}
		a.refreshLocked()
	case "/api/sms":
		log.Printf("SMS requested challenge_response=%t", b.Value != "")
		if a.token != "" {
			fail(409, "请先退出")
			return
		}
		scene := ""
		if b.Value != "" {
			if a.scene == "" || b.Phone != a.pendingPhone || time.Now().After(a.expires) {
				fail(400, "验证已过期，请重新获取")
				return
			}
			scene = a.scene
		} else if time.Now().Before(a.nextSMS) {
			fail(429, "请稍后再试")
			return
		}
		a.scene = ""
		a.pendingPhone = ""
		a.nextSMS = time.Now().Add(time.Minute)
		ch, e := a.c.SendSMS(ctx, b.Phone, scene, b.Value)
		if e != nil {
			fail(400, e.Error())
			return
		}
		if ch != nil {
			log.Print("SMS requires human verification")
			a.scene = ch.SceneID
			a.pendingPhone = b.Phone
			a.expires = time.Now().Add(5 * time.Minute)
			json.NewEncoder(w).Encode(map[string]any{"challenge": ch})
			return
		}
	case "/api/login":
		log.Printf("cloud login requested password_mode=%t", b.Mode == "password" || b.Mode == "email")
		if a.token != "" {
			fail(409, "请先退出当前账号")
			return
		}
		account := b.Phone
		if b.Mode == "email" {
			account = b.Email
		}
		token, e := a.c.Login(ctx, account, b.Mode, b.Value)
		if e != nil {
			fail(400, e.Error())
			return
		}
		if e = a.session(ctx, token); e != nil {
			fail(500, e.Error())
			return
		}
		log.Print("session persisted")
		a.refreshLocked()
	case "/api/logout":
		if e := a.session(ctx, ""); e != nil {
			fail(500, e.Error())
			return
		}
	case "/api/sync":
		if a.token == "" {
			fail(401, "请先登录")
			return
		}
		if !a.syncSnapshot() {
			fail(409, "同步期间面板状态已变化，请重新同步")
			return
		}
	default:
		fail(404, "未知接口")
		return
	}
	json.NewEncoder(w).Encode(a.panelState())
}
