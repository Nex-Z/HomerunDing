package cloud

import (
	"context"
	"strings"
	"testing"
)

func TestLoginHintsDoNotEchoVendorText(t *testing.T) {
	for _, tc := range []struct{ mode, msg, want string }{
		{"password", "密码错误次数过多，账号锁定", "锁定"},
		{"password", "密码错误", "短信验证码"},
		{"sms", "验证码已过期", "重新发起"},
		{"sms", "发送验证码过于频繁", "稍后再试"},
		{"sms", "unknown", "手机号"},
	} {
		c := fixture(t, func(_ string, _ params) string {
			return `{"code":411,"msg":"` + tc.msg + ` private-marker 13800000000"}`
		})
		_, err := c.Login(context.Background(), "13800000000", tc.mode, "test")
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "411") || strings.Contains(err.Error(), "private-marker") || strings.Contains(err.Error(), "13800000000") {
			t.Fatal(tc.mode, err)
		}
	}
}

func TestDomesticEmailPassword(t *testing.T) {
	calls := 0
	c := fixture(t, func(path string, p params) string {
		calls++
		if path != "/login/emailPassword" || p["email"] != "Demo+cat@example.org" || p["password"] != "f4f338ec62ccdadcdc07" || p["phone"] != nil || p["areaCode"] != nil || p["countryCode"] != "CN" || p["region"] != "Asia" {
			t.Error("incorrect domestic email envelope")
		}
		return `{"code":200,"data":{"token":"fixture-session"}}`
	})
	ctx := context.Background()
	for _, v := range []struct{ email, password string }{{"invalid", "pass"}, {"a@@b", "pass"}, {"a b@example.org", "pass"}, {"a@example.org", " \t "}} {
		if _, err := c.Login(ctx, v.email, "email", v.password); err == nil {
			t.Fatal("invalid email login accepted")
		}
	}
	token, err := c.Login(ctx, " Demo+cat@example.org ", "email", " \tpass\r\n")
	if err != nil || token != "fixture-session" || calls != 1 {
		t.Fatal("email login failed", err)
	}
}
