package cloud

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Profile struct {
	AppID  string `json:"appId"`
	Key    string `json:"appkey"`
	Salt   string `json:"md5Key"`
	Secret string `json:"APP_SECRET"`
	Header string `json:"X_Application_Id"`
}
type Client struct {
	p          Profile
	id, base   string
	deviceBase string
	http       *http.Client
}

func New(p Profile, id string) (*Client, error) {
	if p.AppID == "" || p.Key == "" || p.Salt == "" || p.Secret == "" || p.Header == "" || id == "" {
		return nil, errors.New("缺少 Android 协议配置")
	}
	return &Client{p: p, id: id, base: "https://api.homerunsmart.com/app/v1/", deviceBase: "https://app.homerunsmartapi.com", http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

type params map[string]any

func sign(p params, t, key string) string {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%v&", k, p[k])
	}
	fmt.Fprintf(&b, "appKey=%s&timestamp=%s", key, t)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(b.String())))
}

var ErrSession = errors.New("霍曼会话无效，请重新登录")
var codePattern = regexp.MustCompile("^[0-9]{1,8}$")

func (c *Client) post(ctx context.Context, path, token string, p params, out any) error {
	t := strconv.FormatInt(time.Now().Unix(), 10)
	body, err := json.Marshal(params{"data": p, "timestamp": t, "sign": sign(p, t, c.p.Secret)})
	if err != nil {
		return err
	}
	base := c.base
	if path == "devicesDynamic/list" || path == "petDynamic/list" {
		base = strings.TrimSuffix(base, "v1/") + "v2/"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for k, v := range map[string]string{"Content-Type": "application/json; charset=UTF-8", "X-Application-Id": c.p.Header, "X-Client-Platform": "Android", "X-Client-OS-Version": "15", "X-Client-App-Version": "3.6.14", "X-Client-Device-Brand": "HomerunDing", "X-Client-Device-Model": "HomerunDing", "X-Client-Device-Id": c.id, "X-Client-Time-Zone": "Asia/Shanghai", "X-Sign-Timestamp": t, "Accept-Language": "zh_CN", "x-lang": "zh_CN", "x-token": token} {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return errors.New("无法连接霍曼云端，请检查网络和系统时间")
	}
	defer res.Body.Close()
	if res.StatusCode == 401 && token != "" {
		return ErrSession
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("霍曼 HTTP %d", res.StatusCode)
	}
	var result struct {
		Code json.RawMessage
		Msg  string
		Data json.RawMessage
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&result) != nil {
		return errors.New("霍曼响应格式异常")
	}
	code := strings.Trim(string(result.Code), "\"")
	if strings.HasPrefix(path, "login/") || strings.HasPrefix(path, "verificationCode/") {
		safe := "unknown"
		if codePattern.MatchString(code) {
			safe = code
		}
		log.Printf("cloud endpoint=%s http=%d code=%s", path, res.StatusCode, safe)
	}
	if code == "4001" && token != "" {
		return ErrSession
	}
	if code != "200" {
		if !codePattern.MatchString(code) {
			code = "未知"
		}
		if strings.HasPrefix(path, "login/") || strings.HasPrefix(path, "verificationCode/") {
			return fmt.Errorf("%s（霍曼业务码 %s）", authHint(path, result.Msg), code)
		}
		hint := "请检查登录信息或验证要求"
		for _, word := range []string{"签名", "密码", "验证码", "频繁", "过期", "地区", "手机号", "锁定", "账号", "参数", "版本", "设备", "时间戳", "未注册"} {
			if strings.Contains(result.Msg, word) {
				hint = "请检查" + word + "相关问题"
				break
			}
		}
		return fmt.Errorf("霍曼拒绝请求（%s，业务码 %s），%s", path, code, hint)
	}
	if out == nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(result.Data))
	dec.UseNumber()
	if dec.Decode(out) != nil {
		return errors.New("无法解析 " + path + " 返回的数据")
	}
	return nil
}

var emailRE = regexp.MustCompile(`^[^@[:space:][:cntrl:]]+@[^@[:space:][:cntrl:]]+$`)
var phoneRE = regexp.MustCompile("^1[0-9]{10}$")

func (c *Client) Login(ctx context.Context, account, mode, value string) (string, error) {
	p := params{"countryCode": "CN", "region": "Asia", "langType": "zh_CN", "appId": c.p.AppID, "model": "HomerunDing", "deviceId": c.id}
	path := "login/phoneCode"
	if mode == "email" {
		account = strings.TrimSpace(account)
		if len(account) > 254 || !emailRE.MatchString(account) {
			return "", errors.New("请输入霍曼账号绑定的邮箱")
		}
		p["email"] = account
	} else {
		if !phoneRE.MatchString(account) {
			return "", errors.New("请输入大陆手机号")
		}
		p["phone"] = account
		p["areaCode"] = "+86"
	}
	switch mode {
	case "sms":
		if value == "" {
			return "", errors.New("请输入短信验证码")
		}
		p["smsCode"] = value
	case "password", "email":
		path = "login/phonePassword"
		if mode == "email" {
			path = "login/emailPassword"
		}
		// Android LoginByPwdActivity uses Java String.trim before MD5Pwd.
		value = strings.TrimFunc(value, func(r rune) bool { return r <= 0x20 })
		if value == "" {
			return "", errors.New("请输入霍曼密码")
		}
		p["password"] = fmt.Sprintf("%x", md5.Sum([]byte(c.p.Key+value+c.p.Salt)))[7:27]
	default:
		return "", errors.New("未知登录方式")
	}
	var r struct{ Token string }
	if err := c.post(ctx, path, "", p, &r); err != nil {
		return "", err
	}
	if r.Token == "" {
		return "", errors.New("登录响应缺少会话令牌")
	}
	return r.Token, nil
}
