package cloud

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
)

func TestLitterChange(t *testing.T) {
	for _, tc := range []string{"ok", "stale", "other", "unknown", "model", "mismatch", "ambiguous", "missing"} {
		t.Run(tc, func(t *testing.T) {
			d := Device{Serial: "box", Product: "10", ModelID: "18", Settings: params{"LitterType": "旧砂"}}
			e := LitterEdit{Previous: "旧砂", Name: "新砂"}
			switch tc {
			case "model":
				d.ModelID = "0"
			case "other":
				e.Name = "其他"
			case "unknown":
				e.Name = "未知"
			case "missing":
				e.Previous = ""
			}
			var writes atomic.Int32
			c := fixture(t, func(path string, p params) string {
				if p["deviceSerial"] != "box" {
					t.Error("wrong target")
				}
				switch path {
				case "/catDeviceGoods/catLitterTypeList":
					return `{"code":200,"data":{"list":[{"name":"新砂","nameKey":"catLitterType_title2"},{"name":"其他","nameKey":"catLitterType_other"}]}}`
				case "/devices/catLitterInfo":
					name := "旧砂"
					if tc == "stale" || writes.Load() > 0 && tc != "mismatch" {
						name = "新砂"
					}
					return fmt.Sprintf(`{"code":200,"data":{"name":%q}}`, name)
				case "/devices/catLitter":
					writes.Add(1)
					if p["name"] != "新砂" {
						t.Error("wrong name")
					}
					if tc == "ambiguous" {
						return "{}"
					}
					return `{"code":200}`
				}
				t.Error(path)
				return "{}"
			})
			err := c.ChangeLitter(context.Background(), "test", d, e)
			uncertain := tc == "mismatch" || tc == "ambiguous"
			var want int32
			if tc == "ok" || uncertain {
				want = 1
			}
			if (err == nil) != (tc == "ok") || (err == ErrUncertain) != uncertain || writes.Load() != want {
				t.Fatalf("%v writes=%d", err, writes.Load())
			}
		})
	}
}

func TestCustomLitter(t *testing.T) {
	d := Device{Serial: "box", Product: "10", ModelID: "18", Settings: params{"LitterType": "旧砂"}}
	const limit = "🐾🐾🐾🐾🐾🐾🐾🐾🐾🐾"
	var writes atomic.Int32
	c := fixture(t, func(path string, p params) string {
		switch path {
		case "/catDeviceGoods/catLitterTypeList":
			return `{"code":200,"data":{"list":[{"name":"预设","nameKey":"catLitterType_title1"},{"name":"其他","nameKey":"catLitterType_other"}]}}`
		case "/devices/catLitterInfo":
			name := "旧砂"
			if writes.Load() > 0 {
				name = limit
			}
			return fmt.Sprintf(`{"code":200,"data":{"name":%q}}`, name)
		case "/devices/catLitter":
			writes.Add(1)
			if p["name"] != limit {
				t.Error("wrong custom name")
			}
			return `{"code":200}`
		}
		t.Error(path)
		return "{}"
	})
	for _, name := range []string{"", " ", "其他", "预设", limit + "a", "换\n行", limit} {
		err := c.ChangeLitter(context.Background(), "test", d, LitterEdit{Previous: "旧砂", Name: name, Custom: true})
		if (err == nil) != (name == limit) {
			t.Fatalf("%q: %v", name, err)
		}
	}
	if writes.Load() != 1 {
		t.Fatal("unexpected writes")
	}
}
