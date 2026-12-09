package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

type Challenge struct {
	SceneID string `json:"sceneId"`
	Prefix  string `json:"prefix"`
	Region  string `json:"region"`
}

func (c *Client) challenge(ctx context.Context) (*Challenge, error) {
	var ch Challenge
	if e := c.post(ctx, "verificationCode/captchaConf", "", params{}, &ch); e != nil {
		return nil, e
	}
	if ch.SceneID == "" || ch.Prefix == "" || ch.Region == "" {
		return nil, errors.New("人机验证配置不完整")
	}
	return &ch, nil
}
func (c *Client) SendSMS(ctx context.Context, phone, scene, proof string) (*Challenge, error) {
	if !phoneRE.MatchString(phone) {
		return nil, errors.New("请输入大陆手机号")
	}
	p := params{"phone": phone, "areaCode": "+86", "topic": "app-login", "appId": c.p.AppID}
	if proof != "" {
		p["sceneId"] = scene
		p["CaptchaVerifyParam"] = proof
	}
	var r struct{ Captcha json.RawMessage }
	if e := c.post(ctx, "verificationCode/sms", "", p, &r); e != nil {
		return nil, e
	}
	if strings.Trim(string(r.Captcha), "\"") == "1" {
		return c.challenge(ctx)
	}
	return nil, nil
}
