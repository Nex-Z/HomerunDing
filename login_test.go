package main

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"testing"
)

// The sandboxed verification page runs a hash-authorized inline bootstrap.
// Check the actual embedded document and response headers after the web build.
func TestEmbeddedChallenge(t *testing.T) {
	h := (&app{}).handler("panel")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://panel/challenge.html", nil))
	policy := w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || !strings.Contains(policy, "sandbox allow-scripts") || strings.Contains(policy, "allow-same-origin") {
		t.Fatal("challenge sandbox missing")
	}
	_, body, ok := strings.Cut(strings.ReplaceAll(w.Body.String(), "\r\n", "\n"), "<script>")
	script, _, closed := strings.Cut(body, "</script>")
	if !ok || !closed {
		t.Fatal("missing verification bootstrap")
	}
	digest := sha256.Sum256([]byte(script))
	if !strings.Contains(policy, "'sha256-"+base64.StdEncoding.EncodeToString(digest[:])+"'") {
		t.Fatal("embedded verification script blocked by its own policy")
	}
}
