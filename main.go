package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"github.com/jackc/pgx/v5/pgxpool"
	"homerunding/internal/cloud"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed web/dist
var assets embed.FS

type app struct {
	checkExpiry                   bool
	maxAge                        time.Duration
	pendingPhone, scene           string
	expires                       time.Time
	updates                       updates
	cursor                        int
	regularCursor, backfillCursor int
	mu                            sync.Mutex
	db                            *pgxpool.Pool
	c                             *cloud.Client
	box                           cipher.AEAD
	token                         string
	snapshot                      *cloud.Snapshot
	problem                       string
	nextSMS                       time.Time
}

func read(path string, v any) {
	b, e := os.ReadFile(path)
	if e != nil || json.Unmarshal(b, v) != nil {
		log.Fatal("无法读取配置 ", path)
	}
}
func main() {
	dir := flag.String("config", ".local", "配置目录")
	addr := flag.String("listen", "127.0.0.1:8787", "本地地址")
	interval := flag.Duration("interval", time.Minute, "同步间隔")
	initAddr := flag.String("init-https", "", "生成指定 IPv4 地址的 HTTPS 配置后退出")
	automation := flag.Bool("init-automation", false, "生成家庭自动化只读密钥后退出")
	verify := flag.Bool("verify-store", false, "只读检查数据库、会话和通知密钥后退出")
	stderr := flag.Bool("stderr", os.Getenv("HOMERUNDING_LOG_STDERR") == "1", "将服务日志写入标准错误，交给容器或系统管理")
	check := flag.String("check-https", "", "校验本机面板 HTTPS 和状态接口后退出，指定配置中的 IPv4")
	panelCheck := flag.String("check-panel", "", "按配置检查本机面板状态接口，指定监听 IPv4")
	flag.Parse()
	if *panelCheck != "" {
		if err := checkPanel(*dir, *panelCheck, false); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *check != "" {
		if err := checkHTTPS(*dir, *check); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *automation {
		if e := initAutomation(*dir); e != nil {
			log.Fatal(e)
		}
		log.Print("已生成 automation.key，重启后生效")
		return
	}
	if *initAddr != "" {
		if e := initHTTPS(*dir, *initAddr); e != nil {
			log.Fatal(e)
		}
		return
	}
	if !*stderr && !*verify {
		logfile, err := os.OpenFile(filepath.Join(*dir, "service.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			log.Fatal("无法打开本地日志")
		}
		defer logfile.Close()
		log.SetOutput(logfile)
	}
	if *interval < 30*time.Second || !validAddr(*addr) {
		log.Fatal("请使用 127.0.0.1:端口，间隔至少 30 秒")
	}
	var cfg struct{ Database, Key, DeviceID string }
	var profile cloud.Profile
	read(filepath.Join(*dir, "server.json"), &cfg)
	read(filepath.Join(*dir, "android.json"), &profile)
	key, e := hex.DecodeString(cfg.Key)
	if e != nil || len(key) != 32 {
		log.Fatal("密钥格式错误")
	}
	block, _ := aes.NewCipher(key)
	box, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		log.Fatal(e)
	}
	c, e := cloud.New(profile, cfg.DeviceID)
	if e != nil {
		log.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, e := pgxpool.New(ctx, cfg.Database)
	if e != nil {
		log.Fatal("数据库配置错误")
	}
	defer db.Close()
	a := &app{db: db, c: c, box: box, maxAge: 2**interval + time.Minute}
	if *verify {
		if err := a.verifyStore(ctx); err != nil {
			log.Fatal(err)
		}
		return
	}
	var sealed []byte
	if db.QueryRow(ctx, "select session,snapshot from ding.state where singleton").Scan(&sealed, &a.snapshot) != nil {
		log.Fatal("无法读取数据库，请检查网络、权限和 schema.sql")
	}
	if len(sealed) > 0 {
		plain, e := box.Open(nil, nil, sealed, nil)
		if e != nil {
			log.Fatal("会话解密失败，请核对本地密钥")
		}
		a.token = string(plain)
	}
	a.checkExpiry = a.token == ""
	a.publish()
	go func() {
		for {
			a.mu.Lock()
			if a.token != "" {
				a.refresh()
				a.publish()
				a.archive()
			}
			if a.token == "" && a.checkExpiry {
				a.checkSessionNotice(push)
				a.publish()
			}
			a.mu.Unlock()
			time.Sleep(*interval)
		}
	}()
	a.serveRemote(*dir)
	log.Print("HomerunDing http://", *addr)
	server := http.Server{Addr: *addr, Handler: a.handler(*addr), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
func (a *app) session(ctx context.Context, t string) error {
	var sealed []byte
	if t != "" {
		sealed = a.box.Seal(nil, nil, []byte(t), nil)
	}
	if _, e := a.db.Exec(ctx, "update ding.state set session=$1,snapshot=null,revision=revision+1 where singleton", sealed); e != nil {
		return errors.New("会话保存失败")
	}
	a.checkExpiry = false
	a.token = t
	a.snapshot = nil
	a.problem = ""
	return nil
}
func (a *app) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	s, e := a.c.Sync(ctx, a.token)
	if e != nil {
		if errors.Is(e, cloud.ErrSession) {
			if err := a.expireSession(); err != nil {
				a.problem = err.Error()
				return
			}
			return
		}
		a.checkSyncNotice(false, time.Now(), push)
		log.Print("sync failed: ", e)
		a.problem = e.Error()
		return
	}
	_, e = a.db.Exec(ctx, saveSnapshot, s.At, s.Families, s)
	if e != nil {
		a.problem = "同步结果写入数据库失败"
		return
	}
	a.snapshot = &s
	defer a.notify()
	a.problem = ""
}
func validAddr(addr string) bool                { return len(addr) > 10 && addr[:10] == "127.0.0.1:" }
func (a *app) handler(addr string) http.Handler { return a.handlerScheme(addr, "http") }
func (a *app) handlerScheme(addr, scheme string) http.Handler {
	mux := http.NewServeMux()
	root, _ := fs.Sub(assets, "web/dist")
	mux.Handle("/", http.FileServerFS(root))
	mux.HandleFunc("/api/", a.api)
	mux.HandleFunc("/api/stream", a.stream)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != scheme+"://"+addr {
			http.Error(w, "禁止跨站访问", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.URL.Path == "/challenge.html" {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'sha256-OFMZCLgBYyT//h4QxRyyJtlU55GPa5QTWOHkv8QmgRA=' https://*.alicdn.com https://*.aliyuncs.com 'unsafe-eval'; style-src 'unsafe-inline' https://*.alicdn.com; font-src data: https://*.alicdn.com; connect-src data: https://*.aliyuncs.com https://*.alicdn.com; img-src data: blob: https://*.aliyuncs.com https://*.alicdn.com; frame-ancestors 'self'; sandbox allow-scripts")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/" {
			log.Print("panel page opened")
		}
		mux.ServeHTTP(w, r)
	})
}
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
	if r.URL.Path != "/api/state" || r.Method != "GET" {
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
		a.mu.Lock()
		defer a.mu.Unlock()
		defer a.publish()
		if ctx.Err() != nil && r.URL.Path == "/api/report" {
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
			a.refresh()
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
			a.refresh()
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
			a.refresh()
		default:
			fail(404, "未知接口")
			return
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"connected": a.token != "", "snapshot": a.snapshot, "problem": a.problem, "nextSMS": a.nextSMS})
}

const saveSnapshot = `with changed as (
 insert into ding.history(observed_at,families)
 select $1,coalesce($2::jsonb,'[]'::jsonb) from ding.state where singleton and
 (snapshot is null or snapshot->'Families' is distinct from ($3::jsonb)->'Families'
 or ((snapshot->>'At')::timestamptz at time zone 'Asia/Shanghai')::date
 is distinct from ($1::timestamptz at time zone 'Asia/Shanghai')::date))
 update ding.state set snapshot=$3,revision=revision+1 where singleton`
