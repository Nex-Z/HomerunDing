package main

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestHTTPSProbe(t *testing.T) {
	dir := t.TempDir()
	const password = "temporary-test-credential"
	var mode atomic.Value
	mode.Store("state")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		protect(r.Host, password, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/state" || r.Header.Get("X-HomerunDing") != "1" {
				w.WriteHeader(400)
				return
			}
			switch mode.Load() {
			case "redirect":
				http.Redirect(w, r, "/login", 302)
			case "invalid":
				w.Write([]byte(`{"connected":null}`))
			default:
				w.Write([]byte(`{"connected":false,"snapshot":null}`))
			}
		})).ServeHTTP(w, r)
	}))
	defer srv.Close()
	host := srv.Listener.Addr().String()
	if err := initHTTPS(dir, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if checkHTTPS(dir, "192.0.2.1") == nil {
		t.Fatal("unconfigured address accepted")
	}
	if probeHTTPS(dir, host, password) == nil {
		t.Fatal("untrusted certificate accepted")
	}
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(dir, "cert.pem"), cert, 0600); err != nil {
		t.Fatal(err)
	}
	if err := probeHTTPS(dir, host, password); err != nil {
		t.Fatal(err)
	}
	if probeHTTPS(dir, host, "wrong") == nil {
		t.Fatal("bad password accepted")
	}
	for _, m := range []string{"redirect", "invalid"} {
		mode.Store(m)
		if probeHTTPS(dir, host, password) == nil {
			t.Fatal(m)
		}
	}
}

func TestLANHTTP(t *testing.T) {
	const host = "192.168.10.5:8788"
	a := &app{}
	a.publish()
	for _, cidr := range []string{"", "0.0.0.0/0", "192.0.0.0/8", "192.168.11.0/24", "192.168.10.1/24"} {
		if _, err := a.lanHTTP(host, cidr); err == nil {
			t.Fatal(cidr)
		}
	}
	h, err := a.lanHTTP(host, "192.168.10.0/24")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		peer, origin, host string
		want               int
	}{
		{"192.168.10.9:1234", "http://" + host, host, 200},
		{"192.168.11.9:1234", "", host, 403},
		{"192.168.10.9:1234", "https://" + host, host, 403},
		{"192.168.10.9:1234", "", "other.invalid", 403},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+"/api/state", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Forwarded-For", "192.168.10.9")
		req.Header.Set("X-HomerunDing", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
}
