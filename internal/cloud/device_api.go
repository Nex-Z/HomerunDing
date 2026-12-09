package cloud

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The domestic device API signs the escaped path and selected headers in insertion order.
// Never log its errors: the service can echo identifiers and signing inputs.
func (c *Client) deviceRead(ctx context.Context, token, serial, resource string, out any) bool {
	if c.deviceBase == "" || token == "" || serial == "" || strings.ContainsAny(serial, "/?#%") || serial == "." || serial == ".." {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.deviceBase+"/v1/devices/"+serial+"/"+resource, nil)
	if err != nil {
		return false
	}
	nonce := rand.Text()
	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	empty := sha256.Sum256(nil)
	hash := hex.EncodeToString(empty[:])
	canonical := strings.Join([]string{"GET", url.QueryEscape(req.URL.EscapedPath()), "", "x-sign-nonce:" + nonce, "x-sign-timestamp:" + stamp, "x-content-sha256:" + hash, "content-type:application/json", hash}, "\n")
	mac := hmac.New(sha256.New, []byte(c.p.Secret))
	mac.Write([]byte(canonical))
	for k, v := range map[string]string{
		"Authorization": token, "Content-Type": "application/json", "Accept-Language": "zh_CN",
		"X-Application-Id": c.p.Header, "X-Client-Platform": "Android", "X-Client-OS-Version": "15",
		"X-Client-App-Version": "3.6.14", "X-Client-Device-Brand": "HomerunDing", "X-Client-Device-Model": "HomerunDing",
		"X-Client-Device-Id": c.id, "X-Client-Time-Zone": "Asia/Shanghai",
		"X-Sign-Nonce": nonce, "X-Sign-Timestamp": stamp, "X-Signature": hex.EncodeToString(mac.Sum(nil)),
	} {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	var envelope struct {
		Data  json.RawMessage
		Error string `json:"error_code"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&envelope) != nil || envelope.Error != "" || string(envelope.Data) == "null" {
		return false
	}
	return json.Unmarshal(envelope.Data, out) == nil
}

func (c *Client) deviceExtras(ctx context.Context, t string, d *Device) {
	if !d.IsBox() && !d.IsFeeder() {
		return
	}
	var modules []struct {
		Module  json.Number
		Version string
	}
	if c.deviceRead(ctx, t, d.Serial, "firmwares", &modules) {
		for _, m := range modules {
			if m.Module == "1" && m.Version != "" {
				d.Settings["Firmware"] = m.Version
			}
		}
	}
	var p struct {
		Power   *bool `json:"power_connected"`
		Battery *bool `json:"battery_present"`
		Percent *int  `json:"battery_percentage"`
		Cover   *bool `json:"auto_cover_switch"`
		Nearby  *int  `json:"cat_nearby_sensitivity"`
		Litter  *int  `json:"litter_detect_sensitivity"`
		Waste   *int  `json:"waste_bin_full_sensitivity"`
	}
	if !c.deviceRead(ctx, t, d.Serial, "properties", &p) {
		return
	}
	if d.IsFeeder() {
		if p.Power != nil {
			d.Settings["PowerConnected"] = *p.Power
		}
		if p.Battery != nil {
			d.Settings["BatteryPresent"] = *p.Battery
			if *p.Battery && p.Percent != nil && *p.Percent >= 0 && *p.Percent <= 100 {
				d.Settings["BatteryPercent"] = *p.Percent
			}
		}
	}
	if d.IsBox() {
		if p.Cover != nil {
			d.Settings["AutoCover"] = *p.Cover
		}
		for k, v := range map[string]*int{"NearbySensitivity": p.Nearby, "LitterSensitivity": p.Litter, "WasteSensitivity": p.Waste} {
			if v != nil {
				d.Settings[k] = *v
			}
		}
	}
}
