package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"homerunding/internal/cloud"
)

type isolatedTransport func(*http.Request) (*http.Response, error)

func (f isolatedTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Runs only in the disposable database suite. Intercept every outbound request.
// Keep this serial because the cloud client uses the process default transport.
func testCommandFlow(t *testing.T, a *app) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	c, err := cloud.New(cloud.Profile{AppID: "test", Key: "test", Salt: "test", Secret: "test", Header: "test"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	a.c = c
	a.token = "test"
	call := func(path string, b input) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(b)
		r := httptest.NewRequest("POST", "/api/"+path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-HomerunDing", "1")
		w := httptest.NewRecorder()
		a.api(w, r)
		return w
	}
	for _, tc := range []struct {
		device, id, outcome string
		status              int
	}{
		{"lost", "55555555-5555-4555-8555-555555555555", "unknown", 409},
		{"ack", "66666666-6666-4666-8666-666666666666", "accepted", 200},
	} {
		a.problem = ""
		a.snapshot = &cloud.Snapshot{At: time.Now(), Families: []cloud.Family{{ID: "flow", Devices: []cloud.Device{{Serial: tc.device, Product: "8", ModelID: "3", Status: "1"}}}}}
		a.publish()
		b := input{Family: "flow", Subject: tc.device, Action: "feed", Portions: 2, Confirm: true, RequestID: tc.id}
		read := func() string {
			w := call("commands", b)
			var rows []struct{ ID, Outcome string }
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].ID != tc.id {
				return "missing"
			}
			return rows[0].Outcome
		}
		writes := 0
		http.DefaultTransport = isolatedTransport(func(r *http.Request) (*http.Response, error) {
			defer r.Body.Close()
			reply := func(data string) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"code":200,"data":` + data + "}"))}, nil
			}
			switch strings.TrimPrefix(r.URL.Path, "/app/v1/") {
			case "devices/status":
				return reply(`{"status":"1"}`)
			case "devicesExceptionStatus/list":
				return reply(`{"list":[]}`)
			case "family/list":
				return nil, errors.New("post-action sync offline")
			case "devices/control":
				var body struct {
					Data struct{ Method, Headers, Body string }
				}
				if json.NewDecoder(r.Body).Decode(&body) != nil {
					return nil, errors.New("bad request")
				}
				var h struct{ PropIdentifier, ActionIdentifier, DeviceSerial string }
				if json.Unmarshal([]byte(body.Data.Headers), &h) != nil || h.DeviceSerial != tc.device {
					return nil, errors.New("wrong device")
				}
				if body.Data.Method == "GET" {
					v := map[string]string{"BlockSensorSwitch": "true", "DeviceJamStatus": "false", "OutPutSensorStatus": `"Normal"`, "LackFood": "false"}[h.PropIdentifier]
					return reply(`{"meta":{"code":200},"data":` + v + "}")
				}
				if body.Data.Method != "PUT" || body.Data.Body != "2" || h.ActionIdentifier != "ManualFeed" {
					t.Error("unexpected write")
				}
				writes++
				pending := make(chan string, 1)
				go func() { pending <- read() }()
				select {
				case got := <-pending:
					if got != "unknown" {
						t.Error("premature outcome", got)
					}
				case <-time.After(2 * time.Second):
					t.Error("log blocked behind command")
				}
				if tc.outcome == "unknown" {
					return nil, io.ErrUnexpectedEOF
				}
				return reply(`{"meta":{"code":200}}`)
			}
			return nil, errors.New("unexpected request")
		})
		if w := call("action", b); w.Code != tc.status {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		if got := read(); got != tc.outcome {
			t.Fatal("wrong final outcome", got)
		}
		if w := call("action", b); w.Code != 409 || writes != 1 {
			t.Fatal("duplicate was not rejected", writes)
		}
	}
}
