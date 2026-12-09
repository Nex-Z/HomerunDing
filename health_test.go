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
