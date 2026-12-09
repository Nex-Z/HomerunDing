package cloud

import "strings"

// Vendor messages may echo a phone number or credential. Only return fixed text.
func authHint(path, msg string) string {
	for _, rule := range []struct {
		words []string
		hint  string
	}{
		{[]string{"锁定", "冻结"}, "账号可能已锁定，请先在霍曼 App 中确认账号状态"},
		{[]string{"频繁", "次数过多", "稍后再试"}, "请求次数过多，请稍后再试，避免连续提交"},
		{[]string{"签名", "时间戳"}, "请检查服务器时间和国内版协议配置"},
		{[]string{"版本"}, "请核对霍曼 App 版本和本地协议配置"},
		{[]string{"未注册", "不存在"}, "请核对账号，并确认已在国内版霍曼 App 注册"},
		{[]string{"图形", "滑块", "人机"}, "请重新获取验证码并完成图形验证"},
		{[]string{"过期", "失效"}, "验证已过期，请重新发起登录"},
		{[]string{"验证码"}, "请核对最新收到的验证码，过期后重新获取"},
		{[]string{"密码"}, "请核对账号和霍曼密码，也可改用手机短信验证码登录"},
		{[]string{"手机号", "地区"}, "请确认账号属于国内服务区"},
	} {
		for _, word := range rule.words {
			if strings.Contains(msg, word) {
				return rule.hint
			}
		}
	}
	if path == "verificationCode/sms" {
		return "短信请求未获确认，请核对手机号并稍后重试"
	}
	if path == "login/emailPassword" {
		return "请核对邮箱和霍曼密码，并确认账号属于国内服务区"
	}
	if path == "login/phonePassword" {
		return "请核对手机号和密码，或改用短信验证码登录"
	}
	return "请核对手机号及验证码，或在霍曼 App 中确认账号状态"
}
