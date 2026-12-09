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
	ip := net.ParseIP(addr)
	if ip == nil || ip.To4() == nil {
		return errors.New("检查地址必须是 IPv4")
	}
	host := net.JoinHostPort(ip.String(), "8788")
	var cfg remote
	raw, err := os.ReadFile(filepath.Join(dir, "remote.json"))
	if err != nil || json.Unmarshal(raw, &cfg) != nil || !slices.Contains(cfg.Addresses, host) || len(cfg.Password) < 16 {
		return errors.New("检查地址或远程配置无效")
	}
	return probeHTTPS(dir, host, cfg.Password)
}

func probeHTTPS(dir, host, password string) error {
	cert, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(cert) {
		return errors.New("无法读取面板证书")
	}
	client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodGet, "https://"+host+"/api/state", nil)
	if err != nil {
		return errors.New("检查地址无效")
	}
	req.SetBasicAuth("admin", password)
	req.Header.Set("X-HomerunDing", "1")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("面板 HTTPS 连接失败，请检查监听地址和证书有效期")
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
