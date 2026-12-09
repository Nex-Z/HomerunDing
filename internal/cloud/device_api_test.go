package cloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeviceRead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "session" || r.Header.Get("X-Application-Id") != "header" {
			t.Error("incorrect credentials or verb")
		}
		h := r.Header
		hash := fmt.Sprintf("%x", sha256.Sum256(nil))
		canonical := "GET\n%2Fv1%2Fdevices%2Fexample%3Aunit%2F" + strings.TrimPrefix(r.URL.Path, "/v1/devices/example:unit/") + "\n\nx-sign-nonce:" + h.Get("X-Sign-Nonce") + "\nx-sign-timestamp:" + h.Get("X-Sign-Timestamp") + "\nx-content-sha256:" + hash + "\ncontent-type:application/json\n" + hash
		mac := hmac.New(sha256.New, []byte("test"))
		mac.Write([]byte(canonical))
		if hex.EncodeToString(mac.Sum(nil)) != h.Get("X-Signature") {
			t.Error("signature mismatch")
		}
		switch r.URL.Path {
		case "/v1/devices/example:unit/firmwares":
			fmt.Fprint(w, `{"data":[{"module":2,"version":"secondary"},{"module":"1","version":"main","target_version":"future"}]}`)
		case "/v1/devices/example:unit/properties":
			fmt.Fprint(w, `{"data":{"cat_nearby_sensitivity":0,"auto_cover_switch":false,"battery_present":false,"battery_percentage":0}}`)
		default:
			w.WriteHeader(401)
		}
	}))
	defer srv.Close()
	c, _ := New(Profile{"app", "key", "salt", "test", "header"}, "id")
	c.deviceBase = srv.URL
	d := Device{Serial: "example:unit", Model: "CS106", Settings: map[string]any{}}
	c.deviceExtras(context.Background(), "session", &d)
	if d.Settings["Firmware"] != "main" || d.Settings["NearbySensitivity"] != 0 || d.Settings["AutoCover"] != false || len(d.Settings) != 3 {
		t.Fatal(d.Settings)
	}
	d.Model = ""
	d.Category = "feeder"
	d.Settings = map[string]any{}
	c.deviceExtras(context.Background(), "session", &d)
	if d.Settings["BatteryPresent"] != false || len(d.Settings) != 2 {
		t.Fatal(d.Settings)
	}
	if c.deviceRead(context.Background(), "session", d.Serial, "unknown", &params{}) {
		t.Fatal("accepted unauthorized response")
	}
}
func TestFeedResult(t *testing.T) {
	for raw, want := range map[string]string{"5": "计划出粮成功 · 5 份", "0-6": "计划出粮失败 · 6 份未出", "2-5": "部分出粮 · 已出 2 份，剩余 3 份未出", "8-1": "计划出粮 · 结果待核对", "": "计划出粮 · 结果待核对"} {
		if got, issue := parseFeed(raw); got != want || issue != (raw == "0-6" || raw == "2-5") {
			t.Errorf("%q: %s", raw, got)
		}
	}
}
