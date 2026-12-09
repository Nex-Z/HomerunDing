package main

import (
	"crypto/subtle"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type remote struct {
	TrustedLAN string
	Addresses  []string
	Password   string
}

func protect(host, password string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "https://"+host) {
			http.Error(w, "Forbidden", 403)
			return
		}
		u, p, ok := r.BasicAuth()
		if !ok || u != "admin" || subtle.ConstantTimeCompare([]byte(p), []byte(password)) != 1 {
			log.Printf("panel authentication required credentials_supplied=%t", ok)
			w.Header().Set("WWW-Authenticate", `Basic realm="HomerunDing", charset="UTF-8"`)
			http.Error(w, "Authentication required", 401)
			return
		}
		r.Header.Del("Authorization")
		next.ServeHTTP(w, r)
	})
}
func (a *app) serveRemote(dir string) {
	path := filepath.Join(dir, "remote.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return
	}
	var cfg remote
	read(path, &cfg)
	if len(cfg.Password) < 16 {
		log.Fatal("远程访问密码过短")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "automation.key"))
	if err != nil && !os.IsNotExist(err) {
		log.Fatal("无法读取自动化密钥")
	}
	key := strings.TrimSpace(string(raw))
	if raw != nil && len(key) < 32 {
		log.Fatal("自动化密钥太短")
	}
	for _, host := range cfg.Addresses {
		ln, err := net.Listen("tcp", host)
		if err != nil {
			log.Print("HTTPS 地址不可用 ", host, ": ", err)
			continue
		}
		handler := a.handlerScheme(host, "https")
		secured := protect(host, cfg.Password, handler)
		if cfg.TrustedLAN != "" {
			_, subnet, e := net.ParseCIDR(cfg.TrustedLAN)
			if e != nil || !subnet.IP.IsPrivate() {
				log.Fatal("Invalid TrustedLAN")
			}
			ip, _, _ := net.SplitHostPort(host)
			if subnet.Contains(net.ParseIP(ip)) {
				secured = localAccess(subnet, handler, secured)
			}
		}
		srv := http.Server{Handler: a.withAutomation(host, key, secured), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second}
		go func() {
			log.Print("HTTPS https://", host)
			log.Fatal(srv.ServeTLS(ln, filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")))
		}()
	}
}

func localAccess(subnet *net.IPNet, local, secured http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil && subnet.Contains(net.ParseIP(host)) {
			r.Header.Del("Authorization")
			local.ServeHTTP(w, r)
			return
		}
		secured.ServeHTTP(w, r)
	})
}
