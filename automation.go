package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"homerunding/internal/cloud"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const automationPath = "/api/v1/automation"

func initAutomation(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, "automation.key"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(file, base64.RawURLEncoding.EncodeToString(key))
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func countValue(s string) any {
	n, e := strconv.Atoi(s)
	if e != nil || n < 0 {
		return nil
	}
	return n
}

// Settings are decoded from an immutable JSON snapshot. Reject unexpected
// objects instead of forwarding arbitrary cloud fields through the read API.
func metricBool(v any) any {
	if b, ok := v.(bool); ok {
		return b
	}
	return nil
}

func metricCount(v any) any {
	switch n := v.(type) {
	case float64:
		if n >= 0 && n <= 2147483647 && n == float64(int(n)) {
			return int(n)
		}
	case string:
		return countValue(n)
	}
	return nil
}

// Only expose explicitly selected metrics. Never export the account snapshot,
// credentials, household identifiers, pet profiles or raw device serials here.
func automationState(data []byte, now time.Time, maxAge time.Duration) map[string]any {
	var state struct {
		Connected bool
		Problem   string
		Snapshot  *cloud.Snapshot
	}
	err := json.Unmarshal(data, &state)
	devices := map[string]any{}
	result := map[string]any{"available": false, "status": "starting", "updated_at": nil, "devices": devices}
	if err != nil {
		return result
	}
	if !state.Connected {
		result["status"] = "disconnected"
		return result
	}
	s := state.Snapshot
	if s == nil {
		if state.Problem != "" {
			result["status"] = "sync_error"
		}
		return result
	}
	result["updated_at"] = s.At
	status := "ok"
	switch {
	case state.Problem != "":
		status = "sync_error"
	case s.At.IsZero() || s.At.After(now):
		status = "invalid_time"
	case now.Sub(s.At) > maxAge:
		status = "stale"
	}
	result["status"] = status
	result["available"] = status == "ok"
	for _, f := range s.Families {
		for _, d := range f.Devices {
			if d.Serial == "" {
				continue
			}
			id := fmt.Sprintf("d_%x", sha256.Sum256([]byte(d.Serial)))[:18]
			var online any
			if d.Status == "1" || d.Status == "0" {
				online = d.Status == "1"
			}
			item := map[string]any{"name": d.Name, "online": online, "alerts": len(d.Alerts), "warnings": len(d.Warnings), "kind": "other"}
			item["available"] = status == "ok" && online == true
			if d.IsBox() {
				item["kind"] = "litter_box"
				today, _ := d.Settings["Today"].(map[string]any)
				item["visits"] = metricCount(today["num"])
				item["kitten_protection"] = metricBool(d.Settings["KittenProtection"])
				clean, _ := d.Settings["AutoShovel"].(map[string]any)
				item["auto_clean"] = metricBool(clean["Switch"])
				item["litter_ok"] = d.Margin["Drum"]
				item["refill_ok"] = d.Margin["SandBucket"]
				item["bin_space_ok"] = d.Margin["Dustbin"]
			} else if d.IsFeeder() {
				item["kind"] = "feeder"
				item["scheduled_portions"] = countValue(d.Feed["timer"])
				item["planned_portions"] = countValue(d.Feed["total"])
				item["manual_portions"] = countValue(d.Feed["manual"])
				item["food_low"] = metricBool(d.Settings["LackFood"])
				item["jammed"] = metricBool(d.Settings["DeviceJamStatus"])
				item["power_connected"] = metricBool(d.Settings["PowerConnected"])
				item["battery_present"] = metricBool(d.Settings["BatteryPresent"])
				dry, _ := d.Settings["Desiccant"].(map[string]any)
				item["desiccant_days"] = metricCount(dry["RemainingDays"])
				item["outlet_blocked"] = nil
				if d.Product == "8" && d.ModelID == "3" {
					switch d.Settings["OutPutSensorStatus"] {
					case "Normal":
						item["outlet_blocked"] = false
					case "Block":
						item["outlet_blocked"] = true
					}
				}
			}
			item["maintenance"] = automationCare(d.Care)
			devices[id] = item
		}
	}
	return result
}
func (a *app) withAutomation(host, key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if r.URL.Path != automationPath {
			if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
				http.Error(w, "Forbidden", 403)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if key == "" {
			http.NotFound(w, r)
			return
		}
		if r.Host != host || r.Header.Get("Origin") != "" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+key)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "Unauthorized", 401)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "GET only", 405)
			return
		}
		data, _ := a.updates.current()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(automationState(data, time.Now(), a.maxAge))
	})
}

// Stable public identifiers avoid exposing arbitrary vendor keys.
func automationCare(items []cloud.Care) map[string]any {
	keys := map[string]string{"message_grainBucketCleaning": "hopper", "message_InfraredWipingOfGrainOutlet": "outlet_lens", "message_sandSiloCleaning": "litter_drum", "message_toiletCleaning": "waste_bin", "message_infraredWiping": "sensor_lens"}
	out := map[string]any{}
	for _, v := range items {
		key := keys[v.Key]
		if key == "" {
			continue
		}
		if _, duplicate := out[key]; duplicate {
			out[key] = nil
			continue
		}
		used, ok := countValue(v.Days).(int)
		interval, valid := countValue(v.Interval).(int)
		if !ok || !valid || interval == 0 {
			out[key] = nil
			continue
		}
		out[key] = map[string]any{"elapsed_days": used, "interval_days": interval, "remaining_days": interval - used, "due": used >= interval}
	}
	return out
}
