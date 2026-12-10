package main

import (
	"crypto/subtle"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type remote struct {
	LANHTTP    bool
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
	if cfg.LANHTTP {
		if len(cfg.Addresses) == 0 {
			log.Fatal("缺少局域网监听地址")
		}
		for _, host := range cfg.Addresses {
			h, err := a.lanHTTP(host, cfg.TrustedLAN)
			if err != nil {
				log.Fatal(err)
			}
			ln, err := net.Listen("tcp", host)
			if err != nil {
				log.Fatal(err)
			}
			srv := http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second}
			go func() { log.Print("局域网 HTTP http://", host); log.Fatal(srv.Serve(ln)) }()
		}
		return
	}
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

// Plain HTTP is opt-in and has no password fallback outside the configured LAN.
func (a *app) lanHTTP(host, cidr string) (http.Handler, error) {
	invalid := errors.New("LANHTTP 需要包含监听地址的私有 IPv4 网段 TrustedLAN")
	addr, err := netip.ParseAddrPort(host)
	if err != nil || !addr.Addr().Is4() || addr.Port() == 0 {
		return nil, invalid
	}
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil || !prefix.Contains(addr.Addr()) || prefix != prefix.Masked() {
		return nil, invalid
	}
	allowed := false
	for _, block := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		private := netip.MustParsePrefix(block)
		if private.Contains(prefix.Addr()) && prefix.Bits() >= private.Bits() {
			allowed = true
		}
	}
	if !allowed {
		return nil, invalid
	}
	_, subnet, _ := net.ParseCIDR(cidr)
	deny := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "Forbidden", http.StatusForbidden) })
	return localAccess(subnet, a.handlerScheme(host, "http"), deny), nil
}
