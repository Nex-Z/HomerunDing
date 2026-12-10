package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Probe the configured listener with its own certificate and credentials.
// A signed-out household is a healthy installation. Never print response data.
func checkHTTPS(dir, addr string) error {
	return checkPanel(dir, addr, true)
}
func checkPanel(dir, addr string, httpsOnly bool) error {
	ip := net.ParseIP(addr)
	if ip == nil || ip.To4() == nil {
		return errors.New("检查地址必须是 IPv4")
	}
	host := net.JoinHostPort(ip.String(), "8788")
	var cfg remote
	raw, err := os.ReadFile(filepath.Join(dir, "remote.json"))
	if err != nil || json.Unmarshal(raw, &cfg) != nil || !slices.Contains(cfg.Addresses, host) {
		return errors.New("检查地址或远程配置无效")
	}
	if cfg.LANHTTP {
		if httpsOnly {
			return errors.New("当前面板使用局域网 HTTP")
		}
		return probeState("http://"+host, "", &http.Transport{})
	}
	if len(cfg.Password) < 16 {
		return errors.New("远程配置无效")
	}
	return probeHTTPS(dir, host, cfg.Password)
}

func probeHTTPS(dir, host, password string) error {
	cert, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(cert) {
		return errors.New("无法读取面板证书")
	}
	return probeState("https://"+host, password, &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}})
}
func probeState(base, password string, transport *http.Transport) error {
	client := http.Client{Timeout: 4 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodGet, base+"/api/state", nil)
	if err != nil {
		return errors.New("检查地址无效")
	}
	if password != "" {
		req.SetBasicAuth("admin", password)
	}
	req.Header.Set("X-HomerunDing", "1")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("面板连接失败，请检查监听地址和协议配置")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("面板状态检查失败，HTTP " + res.Status)
	}
	var state struct{ Connected *bool }
	if json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&state) != nil || state.Connected == nil {
		return errors.New("面板状态响应无效")
	}
	return nil
}
