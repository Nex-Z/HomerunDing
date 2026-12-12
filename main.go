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
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"homerunding/internal/cloud"
)

//go:embed web/dist
var assets embed.FS

type app struct {
	db      *pgxpool.Pool
	c       *cloud.Client
	box     cipher.AEAD
	maxAge  time.Duration
	updates updates

	// Acquire reportMu before mu. The scheduler only tries it without waiting.
	reportMu sync.Mutex
	mu       sync.Mutex

	// Mutable session and sync state below is protected by mu.
	generation  uint64
	pendingSync chan struct{}
	token       string
	snapshot    *cloud.Snapshot
	problem     string
	checkExpiry bool

	pendingPhone, scene                   string
	expires, nextSMS                      time.Time
	cursor, regularCursor, backfillCursor int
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
	go a.poll(*interval)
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
	a.invalidateReads()
	a.token = t
	a.snapshot = nil
	a.problem = ""
	return nil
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
