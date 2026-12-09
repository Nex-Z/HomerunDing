package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fixture(t *testing.T, fn func(string, params) string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Data            params
			Timestamp, Sign string
		}
		if json.NewDecoder(r.Body).Decode(&b) != nil || r.Method != "POST" || b.Sign != sign(b.Data, b.Timestamp, "test") || b.Timestamp != r.Header.Get("X-Sign-Timestamp") {
			t.Error("invalid envelope")
		}
		fmt.Fprint(w, fn(r.URL.Path, b.Data))
	}))
	t.Cleanup(srv.Close)
	c, _ := New(Profile{"app", "key", "salt", "test", "header"}, "id")
	c.base = srv.URL + "/"
	c.deviceBase = ""
	return c
}
func TestSignature(t *testing.T) {
	if sign(params{"a": "abc", "z": 2}, "123", "test") != "adeff777d3aa3dfd84fc7c12f8284eedc8239014435bc588a3970d03a0a10e45" {
		t.Fatal("signature mismatch")
	}
}
func TestAuth(t *testing.T) {
	c := fixture(t, func(path string, p params) string {
		if p["areaCode"] != "+86" {
			t.Error("area")
		}
		switch path {
		case "/verificationCode/sms":
			if p["topic"] != "app-login" {
				t.Error("topic")
			}
		case "/login/phoneCode":
			if p["smsCode"] != "012345" {
				t.Error("leading zero")
			}
		case "/login/phonePassword":
			if p["password"] != "f4f338ec62ccdadcdc07" {
				t.Error("password transform")
			}
		default:
			t.Error(path)
		}
		return `{"code":"200","data":{"token":"session"}}`
	})
	ctx := context.Background()
	if _, err := c.SendSMS(ctx, "13800000000", "", ""); err != nil {
		t.Fatal("sms")
	}
	for mode, v := range map[string]string{"sms": "012345", "password": "pass"} {
		tok, e := c.Login(ctx, "13800000000", mode, v)
		if e != nil || tok != "session" {
			t.Fatal(e)
		}
	}
}
func TestExpired(t *testing.T) {
	c := fixture(t, func(string, params) string { return `{"code":4001}` })
	_, e := c.Sync(context.Background(), "old")
	if !errors.Is(e, ErrSession) {
		t.Fatal(e)
	}
}
func TestDiscovery(t *testing.T) {
	c := fixture(t, func(path string, p params) string {
		switch path {
		case "/family/list":
			return `{"code":200,"data":{"list":[{"id":1,"name":"Home"}]}}`
		case "/devices/list":
			return `{"code":200,"data":{"list":[{"deviceSerial":"s","devicesProductId":10,"devicesModelId":36,"deviceName":"Box"}]}}`
		case "/devicesExceptionStatus/list":
			return `{"code":200,"data":{"list":[]}}`
		case "/devices/control":
			if p["method"] != "GET" {
				t.Error("unexpected write")
			}
			return `{"code":200,"data":{"meta":{"code":200},"data":{"Drum":false}}}`
		case "/petInfo/list":
			return `{"code":200,"data":{"list":[{"nikename":"Momo"}]}}`
		default:
			return `{"code":404}`
		}
	})
	s, e := c.Sync(context.Background(), "token")
	if e != nil {
		t.Fatal(e)
	}
	d := s.Families[0].Devices[0]
	if d.Name != "Box" || d.Margin["Drum"] == nil || *d.Margin["Drum"] || d.Margin["Dustbin"] != nil {
		t.Fatal(d)
	}
}
func TestCommands(t *testing.T) {
	box := Device{Model: "CS106"}
	feeder := Device{Product: "8", ModelID: "3", Category: "feeder", Plan: json.RawMessage(`[{}]`)}
	for _, tc := range []struct {
		d      Device
		action string
		n      int
		ok     bool
	}{{box, "clean", 0, true}, {box, "fill", 3, true}, {box, "fill", 4, false}, {box, "feed", 1, false}, {feeder, "feed", 0, false}, {feeder, "feed", 2, true}, {Device{Name: "喂食器"}, "feed", 1, false}, {box, "reset", 0, false}} {
		p, e := command(tc.d, tc.action, tc.n)
		if (e == nil) != tc.ok {
			t.Fatal(tc, e)
		}
		if tc.ok && p["method"] != "PUT" {
			t.Fatal(p)
		}
	}
}
func TestReports(t *testing.T) {
	c := fixture(t, func(path string, p params) string {
		switch path {
		case "/petWeight/dateList":
			return `{"code":200,"data":{"list":[{"doDate":"2026-07-15","weight":4321},{"weight":null},{"weight":0,"avgTimes":"NaN"}]}}`
		case "/v2/devicesDynamic/list":
			return `{"code":200,"data":{"list":[{"id":7,"body":{"title":"visit"},"petList":[{"nikename":"Momo"}]}]}}`
		default:
			t.Error(path)
			return "{}"
		}
	})
	points, e := c.Trend(context.Background(), "t", "1", "weight", "day")
	if e != nil || *points[0].Value != 4.321 || points[1].Value != nil || points[2].Value != nil || points[2].Seconds != nil {
		t.Fatal(points, e)
	}
	events, e := c.Events(context.Background(), "t", "s", "2026-07-15")
	if e != nil || events[0].Title != "visit" || events[0].Pets[0] != "Momo" {
		t.Fatal(events, e)
	}
	var meals []Meal
	decodeMeals([]any{"17F0000_8", "invalid", "17F2560_4"}, &meals)
	if len(meals) != 1 || meals[0].Time != "00:00" || meals[0].Portions != 8 {
		t.Fatal(meals)
	}
}
